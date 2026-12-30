# worker 模式启动链路

> 预览方式：右键本文件 → **Open with Preview Enhanced**（需安装 Markdown Preview Enhanced 扩展）

链路范围：`make -f Makefile worker`（即 `dms-server-api worker --config=configs/config.yaml`）从进程入口到 handler 周期执行、再到优雅关闭的完整路径。**worker 与 serve 共享 Config / Logger / DB / Redis / Tracing，但不初始化 HTTP Server、不注册路由。**

---

## 主链路

- [main](../../cmd/service/main.go#L37) — 进程唯一入口，Cobra 装配后 Execute
  - [command.NewRootCmd](../../internal/command/root.go#L15) — 构造 root，`--config` 持久化 flag 落 [configPath](../../internal/command/root.go#L25)
    - [root.AddCommand(newWorkerCmd())](../../internal/command/root.go#L30) — 注册 `worker` 子命令
  - [root.Execute()](../../cmd/service/main.go#L39) — 解析到 `worker` 后进入 RunE；失败由 main 打印到 stderr 并 `os.Exit(1)`
- [newWorkerCmd.RunE](../../internal/command/worker.go#L45) — 9 步串行启动：[详情](#entry-cobra)
  - [config.Load(configPath)](../../internal/config/config.go#L211) — viper 读 YAML + `APP_*` 环境变量覆盖 + 默认值 + Validate：[详情](#config-load)
  - [logger.New(cfg.Log)](../../internal/logger/logger.go#L24) — zap Logger，`defer logger.Sync` 兜底
  - [db.New(cfg.Database, log)](../../internal/db/db.go#L36) — 仅 `database.enabled=true` 时；GORM MySQL + 连接池 + Ping
  - [goredis.New(cfg.Redis)](../../internal/redis/redis.go#L33) — 仅 `redis.enabled=true` 时；Ping 失败会先关 DB 再返回错误
  - [observability.NewTracerProvider(cfg.Observability.Tracing)](../../internal/observability/tracing.go#L24) — 仅 tracing 开启时；失败只 Warn 降级，不阻塞启动
  - [worker.New(log)](../../internal/worker/worker.go#L28) — 后台任务框架（不依赖 Gin）
  - [integrationsvc.New(...)](../../modules/integration/service/service.go#L67) — 组装第三方设备接入服务（repo / identity / redis / secretKey / baseURL / timeout / syncEnabled）：[详情](#handler-register)
  - [w.AddHandler(TaskPeriodic "integration-sync", 30s)](../../internal/command/worker.go#L139) + [w.AddHandler(TaskPeriodic "integration-command-timeout", 30s)](../../internal/command/worker.go#L143) — 两个周期任务
  - [signal.Notify(SIGINT, SIGTERM)](../../internal/command/worker.go#L156) → goroutine 收到信号即 `cancel()`
  - [w.Run(ctx)](../../internal/worker/worker.go#L43) — 阻塞至 ctx 取消，最多等 10 秒：[详情](#worker-run)
    - [TaskPeriodic](../../internal/worker/handler.go#L16) — 每个 handler 一个 goroutine，ticker 循环：[详情](#task-tick)
- [优雅关闭（反向）](../../internal/command/worker.go#L171) — Tracing → Redis → DB → Logger：[详情](#shutdown)

总体时序：

```
make worker
   ↓ 同步（进程内）
main → NewRootCmd → Execute → worker.RunE
   ↓ 同步，任一失败即 return error
config.Load → logger.New → db.New → redis.New → tracing
   ↓ 同步
worker.New → integrationsvc.New → AddHandler ×2
   ↓
signal.Notify(SIGINT/SIGTERM) ──goroutine 监听──> cancel()
   ↓ 同步阻塞
Worker.Run  ──goroutine × N──> TaskPeriodic(30s) ──tick──> SyncDue / TimeoutCommands
   ↓ ctx.Done() + wg.Wait()（≤10s）
Shutdown tracing → redis.Close → db.Close → logger.Sync
```

---

## 入口装配 {#entry-cobra}

- [main](../../cmd/service/main.go#L37) — `Version / Commit / BuildTime` 由 ldflags 注入（[Makefile LDFLAGS](../../Makefile#L42)），此处只做命令分发
  - [NewRootCmd](../../internal/command/root.go#L15) — `SilenceUsage / SilenceErrors` 均为 true，所以错误只能由 main 打印
  - [PersistentFlags().StringVarP(&configPath, "config", ...)](../../internal/command/root.go#L25) — serve / worker / consumer 共享同一份 flag 值
  - [AddCommand 列表](../../internal/command/root.go#L27) — version / serve / migrate / worker / consumer
- [Makefile worker 目标](../../Makefile#L57) — 只做两件事：二进制路径 + `--config=configs/config.yaml`；构建目标在 [build](../../Makefile#L50)

---

## 配置加载 {#config-load}

- [config.Load](../../internal/config/config.go#L211) — 空 path 兜底为 `config.yaml`
  - viper `SetEnvPrefix("APP")` + 点/横线转下划线 — 环境变量可完全覆盖文件
  - 文件不存在不报错（`os.IsNotExist` 放行），交给 [setDefaults](../../internal/config/config.go#L251) + [Validate](../../internal/config/config.go#L311) 决定是否合法
  - [v.Unmarshal(&cfg)](../../internal/config/config.go#L239) — 解析为值对象，之后全部靠构造注入，无全局配置单例

---

## 基础设施初始化 {#infra}

- [logger.New](../../internal/logger/logger.go#L24) — 最先初始化，后续所有子系统的错误都用它记录
- [db.New](../../internal/db/db.go#L36) — `gorm.Open` → 取底层 `*sql.DB` → 连接池参数 → 5 秒超时 Ping；失败返回 error 中断启动
- [goredis.New](../../internal/redis/redis.go#L33) — `Enabled=false` 返回 `(nil, nil)`；Ping 失败返回 error，[RunE 会先 Close DB 再退出](../../internal/command/worker.go#L88)
- [observability.NewTracerProvider](../../internal/observability/tracing.go#L24) — worker 只装 Tracing（无 Prometheus / Swagger）；成功后 [SetGlobalTracerProvider](../../internal/observability/tracing.go#L46)，失败仅 Warn

跳过条件（全部是「配置关掉就整体跳过」，不是运行时降级）：

| 子系统 | 跳过条件 | 后果 |
|---|---|---|
| DB | `database.enabled=false` | 不初始化 GORM；后续 [handler 注册整段跳过](../../internal/command/worker.go#L122) |
| Redis | `redis.enabled=false` | `redisClient=nil`，集成服务拿到 nil rdb |
| Tracing | `observability.tracing.enabled=false` | 不建 provider，关闭阶段跳过 |
| Worker handlers | `database==nil` | `handlerCount=0`，[Run 只 Warn 并等 ctx](../../internal/worker/worker.go#L44) |

---

## Handler 注册 {#handler-register}

- [integrationsvc.New](../../modules/integration/service/service.go#L67) — 依赖全部显式传入，nil logger 兜底为 `zap.NewNop()`，`Timeout<=0` 兜底 10s
  - [integrationrepo.New(database.DB)](../../modules/integration/repository/repository.go#L29)
  - [identityrepo.New(database.DB)](../../modules/deviceidentity/repository/repository.go#L57) — 同步设备时补建本地设备身份
  - `Redis: redisClient.Client` — 可为 nil，服务内部需容忍
- [AddHandler("integration-sync")](../../internal/command/worker.go#L139) — 每 30 秒 -> [Service.SyncDue](../../modules/integration/service/sync.go#L23)
  - 内部一轮调度（DueSyncs 取 5 条 → ClaimSync 抢占 → [runSync 按 sync_type 分发](../../modules/integration/service/sync.go#L57) → CompleteSync 回写下次时间）详见 [flow-彩云卷数据同步](../彩云卷/flow-彩云卷数据同步.md#sync-due)
- [AddHandler("integration-command-timeout")](../../internal/command/worker.go#L143) — 每 30 秒 -> [Service.TimeoutCommands](../../modules/integration/service/callback.go#L98)：把超时未回调的 `output` 命令置为 timeout，最多 200 条

两个 handler 都是「fn 返回 error 只记日志、不中断循环」的语义，注册数写入 [worker handlers registered 日志](../../internal/command/worker.go#L149)。

---

## 信号监听与 Worker.Run {#worker-run}

- [ctx, cancel := context.WithCancel(background)](../../internal/command/worker.go#L152) — 全进程唯一生命周期根
- [signal.Notify(sigCh, SIGINT, SIGTERM)](../../internal/command/worker.go#L156) — 独立 goroutine 收到信号后 `cancel()`，不直接 os.Exit，保证清理流程跑完
- [Worker.Run](../../internal/worker/worker.go#L43)
  - 空 handler 分支：[Warn + `<-ctx.Done()`](../../internal/worker/worker.go#L44)，进程不退，等信号
  - [for + wg.Add + go goroutine](../../internal/worker/worker.go#L51) — 每个 handler 一个 goroutine，返回 error 只记 Error 日志
  - [主 goroutine `<-ctx.Done()`](../../internal/worker/worker.go#L68) → [wg.Wait 外包一层 done chan](../../internal/worker/worker.go#L72)
  - [select: done → nil / 10s 超时 → context.DeadlineExceeded](../../internal/worker/worker.go#L75) — 超时不是 panic，RunE 记 Error 后仍继续关闭资源

---

## TaskPeriodic 内部 {#task-tick}

- [TaskPeriodic](../../internal/worker/handler.go#L16) — `time.NewTicker(interval)` + `select { ctx.Done | ticker.C }`
  - 每 tick 同步调用 fn；fn 的 error 走 [Warn 日志](../../internal/worker/handler.go#L30)，循环继续
  - 首个 tick 前不执行 fn —— 启动后需等满一个 interval 才跑第一轮
- [TaskEcho](../../internal/worker/handler.go#L40) — 示例 handler，worker 子命令未注册，仅供新任务参考写法

---

## 优雅关闭 {#shutdown}

- [observability.Shutdown(ctx, tp)](../../internal/observability/tracing.go#L64) — 先 flush span
- [redisClient.Close()](../../internal/redis/redis.go#L69) — nil 安全
- [database.Close()](../../internal/db/db.go#L81) — 关闭底层 `sql.DB` 连接池
- [logger.Sync](../../internal/logger/logger.go#L56) — 在 [defer](../../internal/command/worker.go#L57) 中最后执行

顺序与原因：

| 顺序 | 资源 | 位置 | 为什么在这个位置 |
|---|---|---|---|
| 1 | Tracing | [wg 之后](../../internal/command/worker.go#L171) | handler 内部可能还有 span，必须等 goroutine 全停 |
| 2 | Redis | [worker.go#L178](../../internal/command/worker.go#L178) | 服务层可能用 Redis 做 token 共享，先于 DB 释放 |
| 3 | DB | [worker.go#L185](../../internal/command/worker.go#L185) | 最后关数据源，前面步骤失败时仍能记日志 |
| 4 | Logger | [defer logger.Sync](../../internal/command/worker.go#L57) | 决定所有日志是否落盘，必须最晚 |

注意：传给 `observability.Shutdown` 的 `ctx` 此时已被 `cancel()`，仅用作形参；若后续接入 OTLP 需要真实 flush 超时，应换用 `context.WithTimeout(context.Background(), ...)`。

---

## 关键跳转索引 {#quick-index}

| 目的 | 点击（直接跳行） |
|---|---|
| 改启动步骤顺序 / 加初始化 | [newWorkerCmd.RunE 开头](../../internal/command/worker.go#L45) |
| 加新的后台任务 | [AddHandler 区块](../../internal/command/worker.go#L139) / [TaskPeriodic](../../internal/worker/handler.go#L16) |
| 调整任务间隔 | [integration-sync 30s](../../internal/command/worker.go#L139) |
| 改优雅关闭 | [关闭区块](../../internal/command/worker.go#L171) |
| 改 worker 等待超时 | [Worker.Run 10s select](../../internal/worker/worker.go#L75) |
| 改配置读取 / 默认值 | [config.Load](../../internal/config/config.go#L211) / [setDefaults](../../internal/config/config.go#L251) |
| 接入 DB 池参数 | [db.New 连接池段](../../internal/db/db.go#L50) |
| 接入 Redis 参数 | [goredis.New options](../../internal/redis/redis.go#L43) |
| 改子命令 / flag | [NewRootCmd](../../internal/command/root.go#L15) |
| 改启动命令行 | [Makefile worker](../../Makefile#L57) |
