# dms-server-api：API 访问日志系统开发任务书

## 一、开发目标

为 `dms-server-api` 增加统一的 API 访问日志系统，记录四端 HTTP API 的请求与响应信息，便于后续进行接口调用追踪、问题排查、访问统计和安全审计。

四端包括：

- platform：管理平台端
- merchant：商家端
- device：设备端
- open：第三方开放 API

本次只实现普通 HTTP API 访问日志，不实现业务操作日志，也不处理 WebSocket 通信日志。

## 二、总体设计

采用以下架构：

1. 四端共用一张日志表：`sys_api_access_logs`。
2. 使用统一 Middleware 自动采集 HTTP 请求和响应信息。
3. Middleware 根据 API 路由组设置 `audience`，区分四端来源。
4. 从现有认证上下文中获取调用者信息。
5. 日志通过有界异步队列批量写入 MySQL。
6. 日志写入失败不得影响正常 API 请求。
7. 不在各业务 Handler 中手动添加日志代码。

建议调用链：

HTTP Request
→ AccessLog Middleware
→ 原有认证与业务处理
→ 捕获 HTTP Response
→ 提交日志队列
→ Worker 批量写入 MySQL

具体 Middleware 注册顺序应结合项目现有中间件和认证流程确定，确保既能获取认证信息，也能完整捕获响应状态和耗时。

## 三、数据库设计

新增迁移文件，创建以下数据表。

表名：`sys_api_access_logs`

```sql
CREATE TABLE sys_api_access_logs (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,

    request_id VARCHAR(64) NOT NULL,

    audience VARCHAR(32) NOT NULL,
    actor_type VARCHAR(32) DEFAULT NULL,
    actor_id VARCHAR(64) DEFAULT NULL,
    merchant_id BIGINT UNSIGNED DEFAULT NULL,

    method VARCHAR(10) NOT NULL,
    url VARCHAR(2048) NOT NULL,
    route VARCHAR(255) DEFAULT NULL,

    request_body MEDIUMTEXT DEFAULT NULL,
    response MEDIUMTEXT DEFAULT NULL,

    request_body_truncated TINYINT(1) NOT NULL DEFAULT 0,
    response_truncated TINYINT(1) NOT NULL DEFAULT 0,

    status_code SMALLINT UNSIGNED NOT NULL,
    duration_ms INT UNSIGNED NOT NULL DEFAULT 0,

    client_ip VARCHAR(45) DEFAULT NULL,
    user_agent VARCHAR(512) DEFAULT NULL,
    error_message VARCHAR(512) DEFAULT NULL,

    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),

    PRIMARY KEY (id),
    KEY idx_request_id (request_id),
    KEY idx_audience_created (audience, created_at),
    KEY idx_actor_created (actor_type, actor_id, created_at),
    KEY idx_merchant_created (merchant_id, created_at),
    KEY idx_route_created (route, created_at),
    KEY idx_status_created (status_code, created_at)

) ENGINE=InnoDB
  DEFAULT CHARSET=utf8mb4
  COMMENT='API访问日志';
```

### 字段说明

| 字段 | 说明 |
|---|---|
| request_id | 请求追踪 ID |
| audience | API 所属端：platform / merchant / device / open |
| actor_type | 调用者类型 |
| actor_id | 调用者 ID |
| merchant_id | 所属商家 ID |
| method | HTTP 请求方法 |
| url | 完整请求 URL |
| route | 路由模板，不包含具体参数值 |
| request_body | 请求内容 |
| response | 响应内容 |
| request_body_truncated | 请求体是否被截断 |
| response_truncated | 响应体是否被截断 |
| status_code | HTTP 响应状态码 |
| duration_ms | 请求耗时，毫秒 |
| client_ip | 客户端 IP |
| user_agent | 客户端 User-Agent |
| error_message | 错误摘要 |
| created_at | 请求发生时间 |

注意：

- `url` 和 `route` 必须同时保留，两者用途不同。
- `url` 用于查看实际请求地址。
- `route` 用于接口维度统计，例如 `/api/v1/merchant/devices/:id`。
- 未认证请求允许 `actor_type`、`actor_id`、`merchant_id` 为空。
- 不增加 `request_size`、`response_size` 字段。
- 本次表名按明确要求使用 `sys_api_access_logs`，不修改其他业务表命名。

## 四、日志记录规则

### 4.1 HTTP 方法

严格按照以下规则：

- GET：不记录。
- POST：记录。
- PUT：记录。
- PATCH：记录。
- DELETE：记录。
- OPTIONS：记录。
- 其他 HTTP 方法：记录。

不要擅自把 OPTIONS 或其他非 GET 请求排除。

### 4.2 四端区分

在四端路由组注册统一 Middleware，并传入对应的 `audience`：

| API 端 | audience |
|---|---|
| 管理平台端 | platform |
| 商家端 | merchant |
| 设备端 | device |
| 第三方开放 API | open |

不要通过 URL 字符串猜测 API 所属端，应在路由组注册时明确指定。

### 4.3 调用者信息

从项目现有认证上下文中获取：

- actor_type
- actor_id
- merchant_id

必须先检查现有 JWT、Principal、认证 Middleware 的实际字段和上下文使用方式。

不要为了日志系统重新实现认证逻辑，也不要修改现有认证数据结构来迁就日志系统。

如果某些端暂时没有对应字段，则允许为空。

## 五、请求与响应采集

### 5.1 请求体

采集 HTTP Request Body：

- 读取请求体后必须恢复 Request.Body，不能影响后续 Handler 正常读取。
- 默认最多记录 64KB。
- 超出限制时截断，`request_body_truncated = 1`。
- 未超出时 `request_body_truncated = 0`。
- JSON、XML、纯文本等可读内容可以记录。
- 文件上传、二进制内容不记录原始数据。
- 空请求体允许为空。

### 5.2 响应体

通过 ResponseWriter 包装器捕获响应：

- 记录实际 HTTP 状态码。
- 记录响应内容。
- 默认最多记录 64KB。
- 超出限制时截断，`response_truncated = 1`。
- 未超出时 `response_truncated = 0`。
- JSON、XML、纯文本等可读响应可以记录。
- 图片、文件下载、二进制响应不保存原始数据。
- 流式响应不应为了日志采集而缓冲整个响应。

特别注意：

ResponseWriter 包装器不得改变原有 HTTP 响应行为。

根据项目实际使用情况，兼容或正确转发以下接口能力：

- http.Flusher
- http.Hijacker
- http.Pusher
- io.ReaderFrom

对于不适合采集的响应类型，应跳过响应体采集，但仍然记录状态码、耗时和其他请求信息。

## 六、敏感信息脱敏

必须实现统一脱敏机制。

请求体和响应体中的以下字段需要脱敏：

- password
- token
- access_token
- refresh_token
- secret
- client_secret
- authorization
- api_key
- private_key

大小写不敏感。

URL 查询参数中包含敏感信息时，也必须脱敏。

注意：

1. 不得将密码、JWT、密钥等敏感数据原样写入日志。
2. JSON 对象中的敏感字段应递归脱敏。
3. 对无法安全解析的内容，应采取保守策略，避免原样保存可能包含敏感数据的内容。
4. 不要为了脱敏改变实际发送给业务 Handler 的请求内容或返回给客户端的响应内容。

## 七、异步写入设计

新增独立日志写入模块。

建议目录：

```text
internal/
└── accesslog/
    ├── middleware.go
    ├── service.go
    ├── worker.go
    ├── repository.go
    ├── model.go
    └── config.go
```

具体文件组织可以根据项目已有架构调整，优先复用现有 Repository、数据库实例、配置管理和启动生命周期模式。

### 7.1 队列

使用有界内存队列。

建议初始配置：

- 队列容量：10000 条。
- 批量写入：100 条。
- 批量等待时间：1 秒。
- 单条日志请求体最大采集量：64KB。
- 单条日志响应体最大采集量：64KB。

以上参数应配置化，不要散落在代码中。

### 7.2 Worker

Worker 从队列读取日志，批量写入 MySQL。

要求：

- 使用批量 INSERT。
- 不要每个请求单独执行一次 INSERT。
- 数据库写入失败应有错误日志。
- 写入失败不能影响业务请求。
- 队列满时不得阻塞业务请求，应丢弃当前日志并增加 dropped counter。
- 正常关闭服务时，应尝试排空队列。
- 排空应设置超时，避免服务退出被无限阻塞。

### 7.3 数据库连接

复用项目现有 MySQL 实例，不要额外创建一套数据库连接管理机制。

## 八、Middleware 实现要求

实现统一 HTTP Middleware。

主要职责：

1. 判断 HTTP Method。
2. GET 请求直接跳过日志采集。
3. 获取 request_id。
4. 获取 audience。
5. 获取调用者身份信息。
6. 获取客户端 IP。
7. 获取 User-Agent。
8. 获取 URL 和路由模板。
9. 采集请求体。
10. 包装 ResponseWriter，采集响应状态码和响应体。
11. 计算请求耗时。
12. 生成日志记录。
13. 投递异步队列。

注意：

- 不能在 Handler 中增加手动日志代码。
- 不得改变现有 API 的请求、响应格式。
- 不得因为日志队列满、MySQL 故障或日志采集异常而导致 API 请求失败。
- 采集过程自身发生异常时，应保证原业务请求继续执行。

## 九、启动与关闭

在项目统一启动流程中初始化 AccessLog：

1. 加载配置。
2. 初始化 Repository。
3. 启动 Worker。
4. 将 Middleware 注册到四端路由组。
5. 服务关闭时停止接收新日志。
6. 尝试排空队列。
7. 关闭 Worker。

必须使用项目现有的应用生命周期管理方式，不要额外引入复杂的全局单例机制。

## 十、配置设计

配置项建议：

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

如果项目已有配置命名风格，应优先保持一致。

## 十一、测试要求

必须补充测试，至少覆盖：

### Middleware

- GET 请求不产生日志。
- POST 请求产生日志。
- PUT、PATCH、DELETE、OPTIONS 请求产生日志。
- 四端正确写入 audience。
- 未认证请求允许身份字段为空。
- 正确获取 HTTP 状态码。
- 正确计算请求耗时。
- 正确获取 URL 和 route。
- 请求体读取后仍然可以被 Handler 正常读取。
- 响应内容不因日志采集而发生变化。

### 脱敏

- password 脱敏。
- token 脱敏。
- 嵌套 JSON 字段脱敏。
- URL Query 敏感参数脱敏。
- 无法解析的敏感内容采用安全策略。

### 截断

- 请求体超过限制时正确截断。
- 响应体超过限制时正确截断。
- 截断标记正确。
- 二进制和文件响应不记录原始内容。

### 异步写入

- 正常批量写入。
- 队列满时不阻塞请求。
- MySQL 写入失败不影响 API。
- 服务关闭时尝试排空队列。

### ResponseWriter

- 正常响应。
- 空响应。
- 非 200 响应。
- Flusher 等接口能力的兼容性。
- 流式响应不被意外缓冲。

## 十二、验收标准

完成后必须满足：

1. 四端 HTTP API 共用一套访问日志 Middleware。
2. 四端数据写入同一张 `sys_api_access_logs` 表。
3. GET 请求默认不记录，其他 HTTP 方法均记录。
4. 请求体、响应体能够正确采集。
5. 敏感数据能够脱敏。
6. 请求体和响应体超过限制时能够截断。
7. 日志通过异步队列批量写入 MySQL。
8. 日志写入异常不影响业务 API。
9. 不改变原有 API 请求与响应行为。
10. 不增加任何 WebSocket 日志功能。
11. 不在各业务 Handler 中增加手动记录逻辑。
12. 新增数据库 Migration。
13. 新增必要的自动化测试。

## 十三、开发约束

请遵守项目 `AGENTS.md`：

- 优先复用现有代码和依赖。
- 不做与本任务无关的重构。
- 不为简单功能引入不必要的抽象。
- 不重复实现项目已有能力。
- 先检查项目现有 Middleware、路由注册、认证上下文、MySQL Repository、配置和启动流程，再确定具体实现。
- 保持四端 API 目录结构不变。
- 不修改无关业务表。
- 不批量修改数据库表命名。
- 不引入 WebSocket 相关改动。

## 十四、完成后的交付说明

开发完成后，请输出：

1. 新增和修改的文件清单。
2. 数据库 Migration 文件及执行方式。
3. 四端 Middleware 注册位置。
4. 日志异步写入流程。
5. 敏感信息脱敏规则。
6. 配置项说明。
7. 测试执行结果。
8. `go test ./...` 和 `go build ./...` 执行结果。
9. 未实现、未检查事项及潜在风险。

如果项目原有代码存在编译错误或测试失败，必须明确说明，不要将原有问题归因于本次改动。