# Tasks

- [x] Task 1: 数据库迁移：新增 `sys_api_access_logs`
  - [x] SubTask 1.1: 新增 `migrations/000012_api_access_log.up.sql`（字段/索引按任务书 DDL + 中文 COMMENT + `utf8mb4_unicode_ci`）
  - [x] SubTask 1.2: 新增 `migrations/000012_api_access_log.down.sql`（`DROP TABLE IF EXISTS`）
  - [ ] SubTask 1.3: 用 `go run ./cmd/service migrate up` 验证（需连 MySQL，本次未执行，留待部署时验证）

- [x] Task 2: 配置接入
  - [x] SubTask 2.1: `internal/config/config.go` 新增 `AccessLogOptions` 与 `Config.AccessLog`（mapstructure `access_log`）
  - [x] SubTask 2.2: `setDefaults` 补默认值（enabled/queue_size/batch_size/flush_interval/max_*_body_size/shutdown_timeout）
  - [x] SubTask 2.3: `Validate` 补校验（启用时各数值必须为正）
  - [x] SubTask 2.4: `configs/config.yaml` 补 `access_log` 示例段
  - [x] SubTask 2.5: `internal/config/config_test.go` 覆盖默认值与校验分支

- [x] Task 3: accesslog 核心：Model + Repository
  - [x] SubTask 3.1: `internal/accesslog/model.go`：`AccessLog` GORM Model（`TableName() = sys_api_access_logs`）+ audience/actor_type 常量
  - [x] SubTask 3.2: `internal/accesslog/repository.go`：`NewRepository(*gorm.DB)` + `Insert(ctx, []*AccessLog)` 一次多行 INSERT
  - [x] SubTask 3.3: `internal/accesslog/repository_test.go`：sqlite 内存库验证批量插入与字段落库

- [x] Task 4: accesslog 异步写入
  - [x] SubTask 4.1: `internal/accesslog/writer.go`：有界 channel、`Enqueue` 非阻塞（满则 dropped++）、worker 按 batch/interval 刷盘、插入失败只记日志
  - [x] SubTask 4.2: `Close(ctx)`：置停止位 → 关 channel → 排空 → 按 `shutdown_timeout` 返回；RWMutex 防向已关闭 channel 发送
  - [x] SubTask 4.3: `internal/accesslog/writer_test.go`：批量写入、队列满不阻塞、插入失败不影响、关闭排空

- [x] Task 5: 脱敏
  - [x] SubTask 5.1: `internal/accesslog/mask.go`：敏感字段集合（大小写不敏感）、JSON 递归、form/query、纯文本兜底、不可解析保守处理
  - [x] SubTask 5.2: `mask_test.go`：password / token / 嵌套 JSON / query / 无法解析内容

- [x] Task 6: 采集与中间件
  - [x] SubTask 6.1: `internal/accesslog/middleware.go`：`Writer.Middleware(audience)`；GET 跳过；request_id（复用 `internal/http.RequestID`）、client_ip、UA、url（query 脱敏）、route（`c.FullPath()`）
  - [x] SubTask 6.2: 请求体采集：`io.LimitReader(max+1)` + 还原 `Request.Body`，仅文本 Content-Type（缺失时 `DetectContentType` 嗅探），UTF-8 安全截断
  - [x] SubTask 6.3: 响应包装器：嵌入 `gin.ResponseWriter`，`Write/WriteString` 采集，`Flush` 停采，`Pusher`、`io.ReaderFrom` 转发，仅文本 Content-Type
  - [x] SubTask 6.4: 身份采集：`c.Next()` 后按 audience 从 `auth.GetXClaims` 取 actor_type/actor_id/merchant_id
  - [x] SubTask 6.5: `error_message`：状态码 ≥400 时从响应 JSON `message` 提取（截 512）
  - [x] SubTask 6.6: `middleware_test.go` + 包装器测试：方法过滤、状态码、url/route、body 可重复读、响应不变、空响应、非 200、Flusher、流式不缓冲、二进制不采集

- [x] Task 7: 四端注册与生命周期
  - [x] SubTask 7.1: `api/{platform,merchant,device}/v1/routes.go` 与 `api/openapi/v1/routes.go`、`api/openapi/v1/oauth/routes.go` 增加 `accessMW gin.HandlerFunc` 参数并 `Use`（nil 表示不启用）
  - [x] SubTask 7.2: `internal/bootstrap/dependencies.go`：`Dependencies.AccessLog *accesslog.Writer`；`NewDependencies` 在 DB 就绪后初始化并 `Start()`；`CloseAll` 在关 DB 前排空
  - [x] SubTask 7.3: `internal/bootstrap/routes.go`：按端生成 middleware（platform/merchant/device/open）传入各 `RegisterRoutes`
  - [x] SubTask 7.4: 同步测试调用点（`api/*/v1/routes_test.go`、`routes_regression_test.go`、`cmd/api-index/collect.go`）传 `nil`
  - [x] SubTask 7.5: 中间件层 httptest 冒烟覆盖四端 audience 与 GET 跳过（`internal/accesslog/middleware_test.go`）

- [x] Task 8: 全量验证
  - [x] SubTask 8.1: `gofmt`（无输出）/ `go vet ./...` 通过
  - [x] SubTask 8.2: `go build ./...` 通过
  - [x] SubTask 8.3: `go test ./...` 全部通过，无新增失败

# Task Dependencies

- Task 3 依赖 Task 1、Task 2
- Task 4、Task 5 依赖 Task 3
- Task 6 依赖 Task 3、Task 4、Task 5
- Task 7 依赖 Task 6
- Task 8 依赖 Task 7
