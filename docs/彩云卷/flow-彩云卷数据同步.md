# 彩云卷（caiyunjuan）数据同步链路

> 预览方式：右键本文件 → **Open with Preview Enhanced**（需安装 Markdown Preview Enhanced 扩展）

链路范围：商家绑定彩云卷账号后，`worker` 模式按周期把厂商侧的设备 / 货道 / 参数 / 商品 / 订单 / 收益 / 故障拉取落库。**同步完全由后台 worker 驱动，HTTP 侧只读本地表**，没有任何「手动触发同步」接口。

---

## 主链路

- [newWorkerCmd](../../internal/command/worker.go#L36) — `dms-server-api worker` 子命令，同步调度的唯一宿主进程
  - [worker.New](../../internal/worker/worker.go#L28) — 构造后台任务框架（不依赖 Gin / HTTP）
  - [integrationsvc.New](../../internal/command/worker.go#L128) — 组装同步服务：repo / identity / redis / 密钥 / baseURL / timeout / syncEnabled
  - [w.AddHandler(TaskPeriodic "integration-sync", 30s)](../../internal/command/worker.go#L139) — 每 30 秒触发一轮 `SyncDue`
    - [TaskPeriodic](../../internal/worker/handler.go#L16) — ticker 循环，fn 的 error 只记日志不中断
      - [Service.SyncDue](../../modules/integration/service/sync.go#L23) — 一轮调度：[详情](#sync-due)
  - [w.AddHandler(TaskPeriodic "integration-command-timeout", 30s)](../../internal/command/worker.go#L143) — 命令超时补偿（命令链路，非数据同步）
  - [w.Run](../../internal/worker/worker.go#L43) — 阻塞至 ctx 取消，最多等 10 秒优雅退出
- [SyncDue](../../modules/integration/service/sync.go#L23) — 取到期任务 → 抢占 → 执行 → 回写下次时间
  - [repo.DueSyncs(ctx, now, 5)](../../modules/integration/repository/repository.go#L164) — 非 paused、`next_run_at <= now`、锁已释放，按 `next_run_at` 升序取 5 条
  - [repo.ClaimSync](../../modules/integration/repository/repository.go#L178) — CAS 抢占：`status=running` + `locked_until=now+2min`
  - [s.runSync](../../modules/integration/service/sync.go#L57) — 按 `sync_type` 分发：[详情](#run-sync)
    - [syncDevices](../../modules/integration/service/sync.go#L90) — 设备 + 本地设备补建：[详情](#sync-devices)
    - [syncBoxes](../../modules/integration/service/sync.go#L162) / [syncArgs](../../modules/integration/service/sync.go#L196) / [syncProducts](../../modules/integration/service/sync.go#L226) — 全量覆盖类：[详情](#sync-catalog)
    - [syncOrders](../../modules/integration/service/sync.go#L252) / [syncIncomes](../../modules/integration/service/sync.go#L289) / [syncFaults](../../modules/integration/service/sync.go#L319) — 增量窗口类：[详情](#sync-window)
  - [repo.CompleteSync(success, next=now+interval)](../../modules/integration/repository/repository.go#L197) — 成功：写 `last_success_at`、失败计数清零
  - [repo.CompleteSync(failed, next=now+1min)](../../modules/integration/service/sync.go#L42) — 失败：`consecutive_failures+1`，1 分钟后重试
- [s.clientFor(account)](../../modules/integration/service/service.go#L95) — 按账号解密 appSecret 并构造厂商客户端：[详情](#provider-client)
  - [caiyunjuan.New](../../integrations/device/caiyunjuan/client.go#L55) — 每次同步都新建客户端（token 走 Redis 共享，不重复换 token）

ASCII 总览：

```
cobra: worker
   ↓ goroutine/任务
TaskPeriodic(30s) ──tick──> SyncDue(limit 5)
                                ↓ 同步
                        DueSyncs → ClaimSync(CAS, 2min)
                                ↓ 同步
                         runSync ──switch──> 7 个 syncXxx
                                ↓ 同步（HTTP + Redis token）
                         repo.Upsert*/Replace*  → 本地表
                                ↓ 同步
                         CompleteSync（下次执行时间）
```

---

## 账号绑定 → 初始化调度行 {#bind-init}

同步任务不是配置出来的，而是**绑定成功时按 `SyncTypes` 一次性建 7 行**。

- [Handler.Bind](../../api/merchant/v1/integration-accounts/handler.go#L42) — `POST /integration-accounts`（[RegisterRoutes](../../api/merchant/v1/integration-accounts/routes.go#L12)）
  - [Service.BindAccount](../../modules/integration/service/account.go#L17) — 先用凭证换 token 打 `Profile` 验证，成功才落库
  - [repo.CreateAccount](../../modules/integration/repository/repository.go#L105) — 写 `wm_integration_accounts`，appSecret 经 [secret.Seal](../../modules/integration/secret/secret.go#L22) 加密
  - [repo.CreateSyncs](../../modules/integration/repository/repository.go#L145) — 遍历 [model.SyncTypes](../../modules/integration/model/model.go#L89)，`OnConflict DoNothing` 建 7 行，`next_run_at = now`
    - 周期来自 [model.SyncInterval](../../modules/integration/model/model.go#L106)（表见 [同步类型表](#sync-types)）
  - 首次同步不在这里触发，等 worker 下一 tick（注释见 [account.go#L96](../../modules/integration/service/account.go#L96)）
- [Service.UnbindAccount](../../modules/integration/service/account.go#L110) — 解绑只软删账号（`deleted_at` / `status=unbound`），**不删 sync 行**；`runSync` 里 [AccountByID](../../modules/integration/repository/repository.go#L71) 过滤 `deleted_at=0` 后返回 nil，任务随之失败并每分钟重试

---

## worker 启动与周期 tick {#worker-tick}

- [newWorkerCmd](../../internal/command/worker.go#L36) — 与 `serve` 共享 Config / Logger / DB / Redis 初始化，只有 [database != nil 时](../../internal/command/worker.go#L122)才注册同步 handler
- [integrationsvc.Options](../../modules/integration/service/service.go#L39) — `SyncEnabled` 来自 [integration.caiyunjuan.sync_enabled](../../internal/config/config.go#L165)，默认 true（[defaults](../../internal/config/config.go#L296)）
  - 配置校验：`sync_enabled=true` 时 `base_url` 必填（[Validate](../../internal/config/config.go#L343)）
- [TaskPeriodic](../../internal/worker/handler.go#L16) — 30 秒 ticker；`SyncDue` 无返回值错误，handler 恒返回 nil
- [Worker.Run](../../internal/worker/worker.go#L43) — 每个 handler 一个 goroutine；ctx 取消后最多等 10 秒

注意：`SyncDue` 内部还有一层开关 [if !s.syncEnabled || s.repo == nil](../../modules/integration/service/sync.go#L24)，配置关闭时 worker 照跑但直接返回 0。

---

## 调度轮次 SyncDue {#sync-due}

- [SyncDue](../../modules/integration/service/sync.go#L23) — 单轮最多处理 5 个任务，多账号靠 tick 轮转
  - [DueSyncs](../../modules/integration/repository/repository.go#L164) — 过滤条件：`status <> paused AND next_run_at <= now AND (locked_until IS NULL OR locked_until < now)`
  - [ClaimSync](../../modules/integration/repository/repository.go#L178) — 单条 CAS：`WHERE id = ? AND (locked_until IS NULL OR locked_until < ?)`，`RowsAffected=0` 视为抢锁失败直接跳过
    - 锁 owner 由 [syncOwner](../../modules/integration/service/sync.go#L52) 生成：`worker-<UnixNano>`
    - 锁有效期 2 分钟（[SyncDue#L35](../../modules/integration/service/sync.go#L35)）
  - 失败分支 [complete(failed)](../../modules/integration/service/sync.go#L42)：`last_error` 由 [truncate](../../modules/integration/service/sync.go#L379) 截到 1000 字符，`next_run_at = now+1min`
  - 成功分支 [complete(success)](../../modules/integration/service/sync.go#L46)：`next_run_at = now + interval_seconds`

抢占语义（多实例安全）：

```
实例 A / 实例 B 同时 DueSyncs 到同一行
        ↓
ClaimSync UPDATE ... WHERE locked_until IS NULL OR locked_until < now
        ↓
A: RowsAffected=1 → 执行；B: RowsAffected=0 → continue
        ↓
A 崩溃未 CompleteSync → 锁 2 分钟后自然过期，B 下一轮接管
```

---

## 任务执行 runSync {#run-sync}

- [runSync](../../modules/integration/service/sync.go#L57) — 取账号 → 建客户端 → 按类型分发
  - [repo.AccountByID](../../modules/integration/repository/repository.go#L71) — 账号被删则返回错误，任务进入失败重试
  - [clientFor](../../modules/integration/service/service.go#L95) — `baseURL` 为空返回 `ErrProviderNotConfigured`；解密失败直接抛错
  - [switch sync_type](../../modules/integration/service/sync.go#L69) — 7 个分支，未知类型返回 error
  - 增量类任务会把 [sync.LastSuccessAt](../../modules/integration/service/sync.go#L79) 透传给订单 / 收益 / 故障

公共游标工具：

- [allMappings](../../modules/integration/service/sync.go#L341) — 按账号取全量设备映射（`ListMappings` page=1, size=1000）
- [deviceIndex](../../modules/integration/service/sync.go#L354) — `machine_num -> device_id` 内存索引，取映射失败时退化为空 map（不阻断同步）
- [syncWindow](../../modules/integration/service/sync.go#L367) — 增量窗口：`last_success_at - 10min ~ now`，跨度超过 fallback 时按 fallback 截断；首次无 `last_success_at` 时取 `now - fallback`
- 分页常量 [syncPageSize=200 / syncMaxPages=50 / syncPageLimit=1000](../../modules/integration/service/sync.go#L16) — 单任务最多 50 页，即 1 万条

---

## 设备同步 syncDevices {#sync-devices}

- [syncDevices](../../modules/integration/service/sync.go#L90) — 厂商设备列表 → 映射表 → 回写本地设备在线状态
  - [client.Machines](../../integrations/device/caiyunjuan/client.go#L328) — `GET /api/v1/machines`，厂商不分页，一次全量
  - [repo.MappingByMachine](../../modules/integration/repository/repository.go#L225) — 按 `account_id + machine_num` 查映射
  - 映射不存在时 [createDevice](../../modules/integration/service/sync.go#L131) — 在事务内建本地设备
    - [identity.Transaction](../../modules/deviceidentity/repository/repository.go#L63)
    - [NextMIDSequence](../../modules/deviceidentity/repository/repository.go#L103) — 行锁取全局序号，上限 `MaxMIDSequence`
    - MID 格式 `CYJ6%05d`（[sync.go#L144](../../modules/integration/service/sync.go#L144)），`device_type = caiyunjuan`，`shop_id = 0`
    - [tx.CreateDevice](../../modules/deviceidentity/repository/repository.go#L372)
  - `machine.status == 1 → online`，否则 `offline`（[sync.go#L97](../../modules/integration/service/sync.go#L97)）
  - [repo.SaveMapping](../../modules/integration/repository/repository.go#L287) — 唯一键 `account_id + machine_num` 幂等 upsert
  - [repo.UpdateDeviceOnlineStatus](../../modules/integration/repository/repository.go#L382) — 回写 `wm_device.online_status`

注意：设备同步失败会中断整轮遍历（第一条错误就 return），已处理的设备不回滚。

---

## 货道 / 参数 / 商品（全量覆盖类） {#sync-catalog}

- [syncBoxes](../../modules/integration/service/sync.go#L162) — 对每个映射分页拉货道
  - [client.Boxes](../../integrations/device/caiyunjuan/client.go#L344) — `POST /api/v1/machines/boxes`，pageSize=200
  - 翻页终止条件：`len(items) < syncPageSize` 或达到 50 页
  - [repo.UpsertBoxes](../../modules/integration/repository/repository.go#L395) — 唯一键 `device_id + box_id`，复用 `wm_device_box` 承载第三方货道
- [syncArgs](../../modules/integration/service/sync.go#L196) — 每台设备一次 `Args`，展平为「类型 × 参数」行
  - [client.Args](../../integrations/device/caiyunjuan/client.go#L364) — `POST /api/v1/machines/args`
  - [repo.ReplaceArgs](../../modules/integration/repository/repository.go#L426) — **先删后插**（事务内按 `device_id` 全删再 `Create`），非 upsert
- [syncProducts](../../modules/integration/service/sync.go#L226) — 商品是账号级（不区分设备），分页拉取
  - [client.Products](../../integrations/device/caiyunjuan/client.go#L386) — `POST /api/v1/products`
  - [repo.UpsertProducts](../../modules/integration/repository/repository.go#L456) — 唯一键 `account_id + product_id`

---

## 订单 / 收益 / 故障（增量窗口类） {#sync-window}

三类任务都走 [syncWindow](../../modules/integration/service/sync.go#L367)，区别只在 fallback 与写入策略：

- [syncOrders](../../modules/integration/service/sync.go#L252) — fallback 24h
  - [client.Orders](../../integrations/device/caiyunjuan/client.go#L405) — `POST /api/v1/orders`，时间按账号 timezone 格式化为厂商本地时间串
  - `machine_num` 经 [deviceIndex](../../modules/integration/service/sync.go#L354) 换成本地 `device_id`；查不到映射时 `device_id = 0`
  - [repo.UpsertOrder](../../modules/integration/repository/repository.go#L488) — 事务内 upsert 订单（唯一键 `account_id + order_id`）后**删旧行、插新行**覆盖 `wm_integration_order_items`
- [syncIncomes](../../modules/integration/service/sync.go#L289) — fallback 24h
  - [client.Incomes](../../integrations/device/caiyunjuan/client.go#L436) — `POST /api/v1/incomes/list`；`groupTime` 解析失败的行由适配器跳过并告警
  - [repo.UpsertIncome](../../modules/integration/repository/repository.go#L552) — 唯一键 `account_id + machine_num + group_time`
- [syncFaults](../../modules/integration/service/sync.go#L319) — fallback 7 天（厂商上限），**按设备逐个请求**而非分页
  - [client.Faults](../../integrations/device/caiyunjuan/client.go#L468) — `POST /api/v1/machines/faults`；`contentTime` 解析失败跳过
  - [repo.UpsertFaults](../../modules/integration/repository/repository.go#L584) — 唯一键 `account_id + machine_num + box_num + fault_type + content_time`

---

## 厂商客户端与 token 缓存 {#provider-client}

- [clientFor](../../modules/integration/service/service.go#L95) — 每次同步按账号重建客户端；`AppSecretCipher` 经 [secret.Open](../../modules/integration/secret/secret.go#L36) 解密
- [caiyunjuan.New](../../integrations/device/caiyunjuan/client.go#L55) — `baseURL` 为空返回 `device.ErrNotConfigured`；超时默认 10s
- [tokenManager.Token](../../integrations/device/caiyunjuan/token.go#L44) — 三级缓存：进程内 → Redis → 调厂商
  - 缓存 key [cacheKey](../../integrations/device/caiyunjuan/token.go#L40)：`dms:integration:caiyunjuan:token:<appID>`
  - 提前 2 分钟过期（[tokenSkew](../../integrations/device/caiyunjuan/token.go#L13)）
  - 多实例用 Redis `SET NX` 15s 锁抑制并发刷新，抢锁失败方 [waitCache](../../integrations/device/caiyunjuan/token.go#L150) 轮询 10×100ms
  - Redis 未启用时退化为单进程 `sync.Mutex`
- [client.call](../../integrations/device/caiyunjuan/client.go#L102) — 统一信封解析；业务码 2003/2004 视为 token 失效 → [Invalidate](../../integrations/device/caiyunjuan/token.go#L85) 后重试一次
- [client.do](../../integrations/device/caiyunjuan/client.go#L112) — `code != 0` 即业务失败（不只看 HTTP 状态）；响应体限读 4MB
- [fetchToken](../../integrations/device/caiyunjuan/client.go#L166) — `POST /api/v1/auth/token`，`appId` 必须是数字、`expiresIn<=0` 按 1800s

---

## 落库幂等策略 {#persist}

| 本地表 | 写入函数 | 冲突键 | 策略 |
|---|---|---|---|
| `wm_integration_device_mappings` | [SaveMapping](../../modules/integration/repository/repository.go#L287) | `account_id + machine_num` | upsert |
| `wm_device` | [CreateDevice](../../modules/deviceidentity/repository/repository.go#L372) | 自增主键 + 全局 MID 序号 | 仅新建 |
| `wm_device_box` | [UpsertBoxes](../../modules/integration/repository/repository.go#L395) | `device_id + box_id` | upsert |
| `wm_integration_device_args` | [ReplaceArgs](../../modules/integration/repository/repository.go#L426) | — | 按 `device_id` 全删再插 |
| `wm_integration_products` | [UpsertProducts](../../modules/integration/repository/repository.go#L456) | `account_id + product_id` | upsert |
| `wm_integration_orders` | [UpsertOrder](../../modules/integration/repository/repository.go#L488) | `account_id + order_id` | upsert |
| `wm_integration_order_items` | [UpsertOrder](../../modules/integration/repository/repository.go#L488) | — | 按订单全删再插 |
| `wm_integration_incomes` | [UpsertIncome](../../modules/integration/repository/repository.go#L552) | `account_id + machine_num + group_time` | upsert |
| `wm_integration_faults` | [UpsertFaults](../../modules/integration/repository/repository.go#L584) | `account_id + machine_num + box_num + fault_type + content_time` | upsert |

所有 upsert 都会刷新 `last_synced_at`；`provider_raw_data` 仅订单有值（[client.go#L427](../../integrations/device/caiyunjuan/client.go#L427)），其余表该字段当前留空。

---

## 同步类型与默认周期 {#sync-types}

| sync_type | 默认周期 | 厂商接口 | 推进方式 |
|---|---|---|---|
| `devices` | 300s | `GET /api/v1/machines` | 全量 |
| `boxes` | 600s | `POST /api/v1/machines/boxes` | 全量（按设备分页） |
| `args` | 1800s | `POST /api/v1/machines/args` | 全量（按设备） |
| `products` | 3600s | `POST /api/v1/products` | 全量分页 |
| `orders` | 300s | `POST /api/v1/orders` | 增量 24h / 上次成功前 10min |
| `incomes` | 1800s | `POST /api/v1/incomes/list` | 增量 24h |
| `faults` | 600s | `POST /api/v1/machines/faults` | 增量 7 天 |

周期取自 [model.SyncInterval](../../modules/integration/model/model.go#L106)，入库时写入 `interval_seconds`，之后 `SyncDue` 只读数据库字段（改周期要改表或改 map 后重建行）。

---

## 同步状态机 {#sync-state}

| 状态 | 进入条件 | 可被调度的条件 |
|---|---|---|
| `pending` | [CreateSyncs](../../modules/integration/repository/repository.go#L145) 建行 | 是（`status <> paused`） |
| `running` | [ClaimSync](../../modules/integration/repository/repository.go#L178) | 锁过期（`locked_until < now`）后才可再抢 |
| `success` | [CompleteSync(success)](../../modules/integration/service/sync.go#L46) | 是（`next_run_at = now + interval`） |
| `failed` | [CompleteSync(failed)](../../modules/integration/service/sync.go#L42) | 是（`next_run_at = now + 1min`） |
| `paused` | 外部手工改库（代码中无写入点） | 否，[DueSyncs](../../modules/integration/repository/repository.go#L164) 直接排除 |

---

## 失败与重试 {#retry}

| 场景 | 系统行为 | 位置 |
|---|---|---|
| 配置关闭 / repo 未初始化 | 静默返回 0，不报错 | [SyncDue](../../modules/integration/service/sync.go#L24) |
| 抢锁失败 | `continue`，不写任何状态 | [SyncDue](../../modules/integration/service/sync.go#L36) |
| 单任务执行出错 | `last_error` + `consecutive_failures+1`，1 分钟后重试 | [CompleteSync failed](../../modules/integration/service/sync.go#L42) |
| 账号已解绑 | `account not found`，任务持续每分钟重试（无自动暂停） | [runSync](../../modules/integration/service/sync.go#L62) |
| token 失效（2003/2004） | 作废缓存后同请求重试一次 | [call](../../integrations/device/caiyunjuan/client.go#L102) |
| 厂商业务码非 0 | 整轮任务失败，不部分重试 | [do](../../integrations/device/caiyunjuan/client.go#L151) |
| 时间解析失败（收益 / 故障行） | 跳过该行并打 warn，任务继续 | [Incomes](../../integrations/device/caiyunjuan/client.go#L450) |
| 映射缺失（订单 / 收益） | `device_id = 0` 落库，不报错 | [syncOrders](../../modules/integration/service/sync.go#L268) |
| 同步总开关 | [integration.caiyunjuan.sync_enabled](../../internal/config/config.go#L165) | 默认 true |

`due` 列表里没有回写 `cursor_json` 的地方：游标字段建了但未使用，增量完全依赖 `last_success_at`。

---

## 关键跳转索引 {#quick-index}

| 目的 | 点击（直接跳行） |
|---|---|
| 改同步触发频率（ticker） | [TaskPeriodic 注册](../../internal/command/worker.go#L139) |
| 改某类同步周期 | [syncIntervals](../../modules/integration/model/model.go#L95) |
| 加一种同步类型 | [SyncTypes](../../modules/integration/model/model.go#L89) + [runSync switch](../../modules/integration/service/sync.go#L69) |
| 改调度批量 / 抢占上限 | [SyncDue](../../modules/integration/service/sync.go#L23) |
| 改抢占锁时长 | [ClaimSync 调用](../../modules/integration/service/sync.go#L35) |
| 改重试间隔 | [失败分支](../../modules/integration/service/sync.go#L42) |
| 改增量时间窗口 | [syncWindow](../../modules/integration/service/sync.go#L367) |
| 改分页上限 | [分页常量](../../modules/integration/service/sync.go#L16) |
| 改厂商地址 / 超时 | [clientFor](../../modules/integration/service/service.go#L95) / [caiyunjuan.New](../../integrations/device/caiyunjuan/client.go#L55) |
| 改 token 缓存 / 刷新 | [tokenManager.Token](../../integrations/device/caiyunjuan/token.go#L44) |
| 改落库幂等键 | [UpsertBoxes](../../modules/integration/repository/repository.go#L395) 等各 Upsert |
| 改设备补建逻辑（MID） | [createDevice](../../modules/integration/service/sync.go#L131) |
| 初始化调度行 | [CreateSyncs](../../modules/integration/repository/repository.go#L145)（调用点 [BindAccount](../../modules/integration/service/account.go#L93)） |
| 关闭同步 | [同步总开关](../../modules/integration/service/sync.go#L24) / [配置项](../../internal/config/config.go#L165) |
