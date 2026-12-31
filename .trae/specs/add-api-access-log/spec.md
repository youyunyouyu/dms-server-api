# API 访问日志系统 Spec

## Why

四端（platform / merchant / device / open）HTTP API 目前只有 `internal/http/server.go` 里的 zap 控制台日志，进程重启即丢失，无法按接口、商家、调用者检索，无法统计访问量，也无法做安全审计。需要一套统一、非侵入、异步落库的访问日志能力：不写业务 Handler，不改变任何现有请求/响应行为。

## What Changes

- 新增迁移 `000012_api_access_log`，建表 `sys_api_access_logs`（四端共用一张表）。
- 新增包 `internal/accesslog`：
  - `model.go`：GORM Model + `audience` / `actor_type` 常量。
  - `repository.go`：批量 INSERT（一次多行，非逐条）。
  - `writer.go`：有界 channel 队列 + 后台 worker + 按 batch/interval 刷盘 + dropped 计数 + 关闭时按超时排空。
  - `middleware.go`：统一中间件 + ResponseWriter 包装 + 请求体/响应体采集。
  - `mask.go`：敏感字段脱敏（JSON 递归 / form / query / 纯文本兜底）。
- `internal/config/config.go` 新增 `access_log` 配置段（Options + 默认值 + 校验），`configs/config.yaml` 补示例。
- `internal/bootstrap`：`Dependencies` 增加 `AccessLog`；`NewDependencies` 初始化并启动 worker；`CloseAll` 在关 DB 前排空；`RegisterRoutes` 按端传入 middleware。
- 四端 `RegisterRoutes` 增加一个 `accessMW gin.HandlerFunc` 参数并在顶层路由组 `Use` 上；`/open/oauth/token` 同属 open 端，一并挂载。
- **不改变**：任何现有 API 的请求/响应格式、状态码、流式行为；不新增 Handler 内日志代码；不引入 WebSocket 相关改动；不改动其它表。

不新增依赖：队列用 channel，脱敏用 `encoding/json` + `net/url`，批量写用 GORM `Create(&slice)`。

## Impact

- Affected specs：四端 API 路由注册、配置加载、启动/关闭生命周期、MySQL 访问层。
- Affected code：
  - 新增：`migrations/000012_api_access_log.{up,down}.sql`、`internal/accesslog/*.go`
  - 修改：`internal/config/config.go`、`configs/config.yaml`、`internal/bootstrap/dependencies.go`、`internal/bootstrap/routes.go`
  - 修改签名：`api/platform/v1/routes.go`、`api/merchant/v1/routes.go`、`api/device/v1/routes.go`、`api/openapi/v1/routes.go`、`api/openapi/v1/oauth/routes.go`
  - 同步测试调用点：`api/*/v1/routes_test.go`、`api/*/v1/routes_regression_test.go`（6 处）

## ADDED Requirements

### Requirement: 数据库表

系统 SHALL 新增 `sys_api_access_logs` 表，字段严格按任务书 DDL，并遵守项目表设计规范（utf8mb4 / utf8mb4_unicode_ci、字段中文 COMMENT）。

- 字段：`request_id, audience, actor_type, actor_id, merchant_id, method, url, route, request_body, response, request_body_truncated, response_truncated, status_code, duration_ms, client_ip, user_agent, error_message, created_at`
- 索引：`idx_request_id`、`idx_audience_created`、`idx_actor_created`、`idx_merchant_created`、`idx_route_created`、`idx_status_created`
- 不新增 `request_size` / `response_size`；日志表不引入 `updated_at` / `deleted_at`（append-only）。

#### Scenario: 迁移可正反执行
- **WHEN** 执行 `migrate up`
- **THEN** 建表成功且 `schema_migrations` 记录 12；执行 `migrate down 1` 后表被删除

### Requirement: 方法过滤

系统 SHALL 只跳过 `GET`；`POST` / `PUT` / `PATCH` / `DELETE` / `OPTIONS` / 其它方法都必须记录。

#### Scenario: GET 不落库
- **WHEN** 请求方法为 GET 命中已注册路由
- **THEN** 队列不接收任何记录，数据库无新增行

#### Scenario: 非 GET 落库
- **WHEN** 请求方法为 POST/PUT/PATCH/DELETE/OPTIONS
- **THEN** 产生一条日志，`method` 与请求一致

### Requirement: 四端 audience 显式指定

系统 SHALL 在四端路由组注册时显式传入 `audience`（`platform` / `merchant` / `device` / `open`），不得通过 URL 猜测。

#### Scenario: 各端写入正确 audience
- **WHEN** 分别向 `/api/platform/v1`、`/api/merchant/v1`、`/api/device/v1`、`/open/v1`、`/open/oauth` 发起非 GET 请求
- **THEN** 落库 `audience` 分别为 `platform`、`merchant`、`device`、`open`、`open`

#### Scenario: 路由模板与真实 URL 同时保留
- **WHEN** 请求 `/api/device/v1/status` 且命中注册路由
- **THEN** `route` 为路由模板（`c.FullPath()`），`url` 为含 query 的实际请求地址（query 已脱敏）；未匹配路由时 `route` 为空、`url` 仍记录

### Requirement: 调用者身份

系统 SHALL 从现有认证上下文读取身份，认证失败或该端未启用认证时允许为空；不修改认证结构与逻辑。

- platform → `auth.GetPlatformClaims`，`actor_type=platform_user`，`actor_id=sub`
- merchant → `auth.GetMerchantClaims`，`actor_type=merchant_user`，`actor_id=sub`，`merchant_id=claims.MerchantID`
- device → `auth.GetDeviceClaims`，`actor_type=device`，`actor_id=sub`
- open → `auth.GetOpenAPIClaims`，`actor_type=application`，`actor_id=sub`
- 身份在 `c.Next()` 之后读取（认证中间件在子组，晚于本中间件执行）

#### Scenario: 未认证请求
- **WHEN** 无 Token 的 POST 请求被 401 拒绝
- **THEN** 仍写一条日志，`actor_type/actor_id/merchant_id` 为空，`status_code=401`

#### Scenario: 商家端身份
- **WHEN** 携带 merchant-api Token 的 POST 请求
- **THEN** `actor_type=merchant_user`、`actor_id=sub`、`merchant_id` 为该 Token 的 merchant_id

### Requirement: 请求体采集

系统 SHALL 读取请求体后完整还原 `Request.Body`，业务 Handler 读取内容不受影响；上限默认 64KB，超出截断并置 `request_body_truncated=1`；仅对文本类 Content-Type 采集，`multipart/form-data`、二进制/文件上传不记录原始数据。

#### Scenario: Handler 仍可读取
- **WHEN** POST 请求带 JSON body 且中间件已采集
- **THEN** Handler 读到的 body 与客户端发送的完全一致，响应不变

#### Scenario: 超限截断
- **WHEN** 请求体超过上限
- **THEN** 落库内容长度 ≤ 上限、截断边界落在合法 UTF-8 字符上、`request_body_truncated=1`

### Requirement: 响应采集与 ResponseWriter 兼容

系统 SHALL 通过包装 `gin.ResponseWriter` 采集状态码与响应体，包装器不得改变响应行为：

- 转发 `http.Flusher` / `http.Hijacker` / `http.CloseNotifier`（嵌入 gin.ResponseWriter 天然满足）与 `Pusher()`。
- 实现 `io.ReaderFrom`：采集关闭时委托底层 `ReaderFrom`，采集开启时经 `Write` 透传（行为等价于未包装）。
- 响应体上限 64KB，超出截断并置 `response_truncated=1`。
- 仅采集文本类响应；二进制/文件下载不保存原文。
- 首次 `Flush()` 或 `Content-Type` 非文本时不缓冲正文（流式响应不被整段缓冲），仍记录状态码/耗时等其它字段。

#### Scenario: 非 200 响应
- **WHEN** Handler 返回 401 JSON
- **THEN** `status_code=401`，响应原文被抓取，`error_message` 取自响应 `message`（截断至 512）

#### Scenario: 空响应
- **WHEN** Handler 只设置状态码不写 body
- **THEN** 日志 `response` 为空，`status_code` 正确，业务侧响应不受影响

#### Scenario: 流式响应
- **WHEN** Handler 调用 `Flush()` 分块输出
- **THEN** 客户端按原节奏收到数据（未被整段缓冲），日志 `response` 只含已缓冲前缀或为空

### Requirement: 敏感信息脱敏

系统 SHALL 对 `password, token, access_token, refresh_token, secret, client_secret, authorization, api_key, private_key`（大小写不敏感）脱敏后落库：

- JSON：递归脱敏，值为 `***`
- `application/x-www-form-urlencoded` 与 URL query：按 key 脱敏
- 其它文本：正则兜底 `key[:=]value` 形式
- 无法解析且含敏感关键字的内容：整段替换为固定占位符（保守策略）
- 脱敏只作用于日志，不影响 Handler 入参和返回给客户端的内容

#### Scenario: 登录接口
- **WHEN** POST `/api/merchant/v1/auth/login`，body 含 `password`
- **THEN** 落库 `request_body` 中该字段为 `***`，业务响应正常返回 Token（响应中 `access_token` 同样被脱敏）

#### Scenario: Query 脱敏
- **WHEN** URL 含 `?access_token=xxx`
- **THEN** 落库 `url` 中该参数值为 `***`

### Requirement: 异步批量写入与降级

系统 SHALL 使用有界内存队列 + 后台 worker 批量写入：

- 队列满：非阻塞丢弃当前记录并累加 dropped 计数（打日志），**不得阻塞请求**
- 批量：达到 `batch_size` 或 `flush_interval` 到期即一次多行 INSERT
- DB 写入失败：记录 error 日志，丢弃该批，不影响 API
- 关闭：停止接收 → 排空队列 → 在 `shutdown_timeout` 内结束，超时强制退出
- 队列/worker 内部异常不得让请求失败；`enqueue` 与 `close` 用 RWMutex 保护，避免向已关闭 channel 发送

#### Scenario: 队列满
- **WHEN** worker 停止消费且队列写满
- **THEN** 请求在正常时延内返回，dropped 计数增加，无 panic

#### Scenario: DB 不可用
- **WHEN** worker 插入返回错误
- **THEN** API 响应不受影响，日志记录 error 一次

#### Scenario: 关闭排空
- **WHEN** 队列里还有 N 条时调用 `Close(ctx)`
- **THEN** N 条全部写入后返回；插入阻塞时按 `shutdown_timeout` 返回

### Requirement: 配置

系统 SHALL 通过 `access_log` 配置段控制，默认值与任务书一致：

```yaml
access_log:
  enabled: true
  queue_size: 10000
  batch_size: 100
  flush_interval: 1s
  max_request_body_size: 65536
  max_response_body_size: 65536
  shutdown_timeout: 10s
```

- 复用 `internal/config` 现有 `setDefaults` + `Validate` 风格，不散落常量。
- `enabled=false` 或 `database.enabled=false` 时不启动 worker、不注册采集（middleware 为 no-op）。

#### Scenario: 关闭开关
- **WHEN** `access_log.enabled=false`
- **THEN** 服务正常启动，无日志写入，请求行为不变

### Requirement: 生命周期集成

系统 SHALL 复用现有 `bootstrap.Dependencies` 生命周期：初始化顺序为 配置 → DB → AccessLog(Repository + Worker)；关闭顺序为 HTTP Server → AccessLog 排空 → Redis → DB → Logger。不引入全局单例。

#### Scenario: 启动
- **WHEN** `serve` 启动且 DB 与 access_log 均启用
- **THEN** 日志中出现 accesslog worker 启动记录，四端路由注册成功

#### Scenario: 关闭
- **WHEN** 收到 SIGTERM
- **THEN** 队列在 `shutdown_timeout` 内排空后 DB 才关闭

## 边界与已知偏差

1. **表名**：项目规范要求表名不加 `s`，但任务书明确要求 `sys_api_access_logs`，按任务书执行。
2. **CORS 预检的 OPTIONS 不落库**：`internal/http` 的 CORS 中间件在 engine 层对 `OPTIONS` 直接 `AbortWithStatus(204)`，请求不会进入四端路由组。中间件本身不排除 OPTIONS；要覆盖预检需在 engine 层按 URL 判断 audience，与「不得通过 URL 猜测」冲突，故不实现，也不改动现有 CORS 行为。
3. **platform 端认证当前未启用**（`api/platform/v1/routes.go` 中已注释），platform 日志的身份字段将为空，属预期。
4. `duration_ms` 为中间件内测量值（含认证与业务处理），不含网络传输时间。

## MODIFIED Requirements

### Requirement: 四端路由注册

四端 `RegisterRoutes` 增加 `accessMW gin.HandlerFunc` 参数（`nil` 表示不启用），在创建顶层路由组后 `Use`；其余参数与注册顺序不变，路由清单不变。

## REMOVED Requirements

无。
