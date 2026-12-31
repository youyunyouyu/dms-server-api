# Checklist

- [x] `migrations/000012_api_access_log.up.sql` 与 `.down.sql` 存在，字段/索引与任务书 DDL 一致，含中文 COMMENT 与 `utf8mb4` 字符集（未在真实 MySQL 执行，见交付说明）
- [x] `internal/config` 提供 `access_log` 配置段（Options + 默认值 + 校验），`configs/config.yaml` 有对应示例，无硬编码常量散落
- [x] `internal/accesslog` 提供 Model（`TableName()` 为 `sys_api_access_logs`）、Repository 批量 INSERT（一次多行，非逐条）
- [x] 有界队列 + worker：达 batch 或 interval 刷盘；队列满丢弃 + dropped 计数且不阻塞请求；插入失败仅记 error
- [x] `Close(ctx)` 停止接收并排空，超过 `shutdown_timeout` 强制返回；并发 enqueue 不会向已关闭 channel 发送（RWMutex，无 panic）
- [x] 中间件只跳过 GET，POST/PUT/PATCH/DELETE/OPTIONS 及其它方法均产生记录
- [x] 四端 `audience` 在路由组注册时显式指定，未使用 URL 字符串判断
- [x] 身份从 `internal/auth` 现有 Claims 读取（`c.Next()` 之后），未认证时字段为空，未改动认证结构
- [x] 请求体采集后 `Request.Body` 可被 Handler 完整读取；请求/响应体上限可配置，超限截断且截断标记正确、边界为合法 UTF-8
- [x] ResponseWriter 包装器不改变响应行为：状态码、body、空响应、非 200、`Flusher`、`Hijacker`、`Pusher`、`io.ReaderFrom` 均正常
- [x] 流式响应不因采集被整段缓冲（首次 Flush 后停止采集正文）
- [x] 二进制/文件下载响应不记录原始内容（响应侧有测试；请求侧 multipart 直接跳过采集）
- [x] 脱敏覆盖 password/token/access_token/refresh_token/secret/client_secret/authorization/api_key/private_key（大小写不敏感），JSON 递归、query 脱敏、不可解析内容保守处理
- [x] 脱敏只作用于日志，不影响 Handler 入参与客户端响应
- [x] `internal/bootstrap` 初始化并启动 worker，`CloseAll` 在关闭 DB 前排空；未引入全局单例
- [x] 四端路由组（含 `/open/oauth`）均挂载访问日志中间件；`access_log.enabled=false` 或 DB 关闭时为 no-op
- [x] 无业务 Handler 被添加手动日志代码；无 WebSocket 相关改动；无其它表结构改动
- [x] 新增测试覆盖：方法过滤、四端 audience、截断、脱敏、异步队列/失败/排空、ResponseWriter 兼容
- [x] `go build ./...` 通过；`go test ./...` 无新增失败（与改动前基线一致）

## 已知偏差（与任务书的差异，均已确认）

- [x] 表名带 `s`（`sys_api_access_logs`），与项目「表名不加 s」规范冲突，按任务书执行
- [x] CORS 预检 OPTIONS 在 engine 层被 `AbortWithStatus(204)` 短路，进不到四端路由组，故不落库；中间件本身不排除 OPTIONS
