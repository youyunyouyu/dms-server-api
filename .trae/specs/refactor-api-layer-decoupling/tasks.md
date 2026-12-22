# Tasks

- [x] Task 1: 迁移平台管理端 HTTP 接入层到 `api/platform/v1`
  - [x] SubTask 1.1: 新建 `api/platform/v1/identity/{handler.go,routes.go}`，从 `modules/identity/handler` 与 `modules/identity/routes.go` 等价迁移 Login/Refresh/Logout/Me，audience 固定为 `auth.AudiencePlatform`
  - [x] SubTask 1.2: 新建 `api/platform/v1/user/{handler.go,routes.go}`，迁移自 `modules/user/handler` 与 `modules/user/routes.go`；同时把 `modules/user/handler/handler_test.go` 迁为 `api/platform/v1/user/handler_test.go`
  - [x] SubTask 1.3: 新建 `api/platform/v1/device/{handler.go,routes.go}`，迁移自 `modules/device/handler` 与 `modules/device/routes.go`
  - [x] SubTask 1.4: 新建 `api/platform/v1/system/{handler.go,routes.go}`，迁移自 `modules/system/handler` 与 `modules/system/routes.go`；同时把 `handler_test.go` 迁到 `api/platform/v1/system/`
  - [x] SubTask 1.5: 新建 `api/platform/v1/deviceidentity/{activation_code.go,credential.go,errors.go,routes.go}`，迁移自 `modules/deviceidentity/handler/{activation_code_handler,credential_handler,errors}.go` 与 `modules/deviceidentity/routes.go` 中的 `RegisterPlatformRoutes`（含 `createdByFromContext`）
  - [x] SubTask 1.6: 更新 `api/platform/v1/routes.go`，改为调用本端各模块 `RegisterRoutes`，保持 URL 前缀、中间件挂载点、`system` 传入 `*db.DB`、平台端 Authenticate 仍为注释状态等现状不变
  - [x] SubTask 1.7: 删除 `modules/{user,device,system}/handler` 与对应 `routes.go`、`modules/deviceidentity/handler/{activation_code_handler,credential_handler}.go`，并从 `modules/deviceidentity/routes.go` 移除 `RegisterPlatformRoutes`（`modules/identity` 的旧 Handler/Routes 因商家端仍在引用，推迟到 Task 2 删除）；执行 `gofmt` + `go build ./...` + `go vet ./...` + `go test ./...` 验证

- [x] Task 2: 迁移商家管理端 HTTP 接入层到 `api/merchant/v1`
  - [x] SubTask 2.1: 新建 `api/merchant/v1/identity/{handler.go,routes.go}`，迁移商家端 auth 变体，保留 `MerchantResolver`（`merchantrepo` + `merchantsvc`）组装，audience 固定为 `auth.AudienceMerchant`
  - [x] SubTask 2.2: 新建 `api/merchant/v1/merchant/{handler.go,routes.go}`，迁移自 `modules/merchant/handler` 与 `modules/merchant/routes.go`
  - [x] SubTask 2.3: 新建 `api/merchant/v1/shop/{handler.go,routes.go}`，迁移自 `modules/shop/handler` 与 `modules/shop/routes.go`
  - [x] SubTask 2.4: 更新 `api/merchant/v1/routes.go`，保持 `/api/merchant/v1` 前缀与 `Authenticate(merchant-api)` + `MerchantContext()` 中间件顺序不变
  - [x] SubTask 2.5: 删除 `modules/{identity,merchant,shop}/handler` 与对应 `routes.go`；执行 `gofmt` + `go build ./...` + `go vet ./...` + `go test ./...` 验证

- [x] Task 3: 迁移设备端 HTTP 接入层到 `api/device/v1`
  - [x] SubTask 3.1: 新建 `api/device/v1/deviceidentity/{enrollment.go,auth.go,errors.go,routes.go}`，迁移自 `modules/deviceidentity/handler/{enrollment_handler,auth_handler,errors}.go` 与 `modules/deviceidentity/routes.go` 中的 `RegisterDeviceRoutes`（保留 Redis ChallengeStore、JWT、TTL 参数）
  - [x] SubTask 3.2: 新建 `api/device/v1/deviceauth/{handler.go,routes.go}`，迁移自 `modules/deviceauth/handler` 与 `modules/deviceauth/routes.go`，保持 login/refresh 免认证、logout 需 device-api 认证
  - [x] SubTask 3.3: 新建 `api/device/v1/devicecomm/{handler.go,routes.go}`，迁移自 `modules/devicecomm/handler` 与 `modules/devicecomm/routes.go`
  - [x] SubTask 3.4: 更新 `api/device/v1/routes.go`，保持 `/api/device/v1` 前缀与 `Authenticate(device-api)` 挂载位置不变
  - [x] SubTask 3.5: 删除 `modules/deviceidentity/{handler,routes.go}`、`modules/{deviceauth,devicecomm}/{handler,routes.go}`；执行 `gofmt` + `go build ./...` + `go vet ./...` + `go test ./...` 验证

- [x] Task 4: 整理开放 API 接入层到 `api/openapi/v1`
  - [x] SubTask 4.1: 新建 `api/openapi/v1/openauth/{handler.go,routes.go}`，迁移自 `modules/openauth/handler` 与 `modules/openauth/routes.go`，保持 `POST /open/oauth/token` 路径与响应不变
  - [x] SubTask 4.2: 新建 `api/openapi/v1/device/handler.go` 与 `api/openapi/v1/order/handler.go`，把 `api/openapi/v1/routes.go` 内联的 6 个 stub handler 等价迁出（保留全部 swagger 注解）
  - [x] SubTask 4.3: 更新 `api/openapi/v1/routes.go` 调用 `openauth`/`device`/`order` 的注册函数，保持 `/open/v1` 与 scope 中间件链不变
  - [x] SubTask 4.4: 更新 `internal/bootstrap/routes.go`，删除 `modules/openauth` 直接依赖与重复的 `openauth.RegisterRoutes` 调用；删除 `modules/openauth/handler` 与 `modules/openauth/routes.go`；执行 `gofmt` + `go build ./...` + `go vet ./...` + `go test ./...` 验证

- [x] Task 5: Modules 层清理与边界校验
  - [x] SubTask 5.1: 确认 `modules/` 下已无任何 `handler` 目录（含空目录已清除）、`routes.go`、`github.com/gin-gonic/gin` 引用
  - [x] SubTask 5.2: 确认 `modules/` 下无任何 `api/` 包导入与 `net/http` / `http.Status` 代码，`go.mod` / `go.sum` 未被修改
  - [x] SubTask 5.3: 重构涉及文件 `gofmt -l` 无输出（仓库既有 49 个未格式化文件不在本次范围，已记入报告）；`go vet ./...`、`go build ./...`、`go test ./...` 全部通过

- [x] Task 6: 全量路由回归与重构报告
  - [x] SubTask 6.1: 新增/扩充四端路由回归测试（对照现状盘点清单断言全部既有路由仍注册，含 method + path）：`api/{platform,merchant,device,openapi}/v1/routes_regression_test.go`，共 58 条，期望集合由 `git show HEAD:modules/*/routes.go` 逐条枚举
  - [x] SubTask 6.2: 执行 `go test ./...` 确认路由断言（58/58 一致，无缺失/无多余）与既有测试全部通过；另用 `swag init` 输出到临时目录比对，生成的 `swagger.json` 与仓库既有产物**逐字节一致**
  - [x] SubTask 6.3: 输出重构报告 `docs/API层解耦重构报告.md`，包含规范 §11 要求的 9 项内容（目录对比、Handler 迁移清单、原/新位置、归属不明清单、Modules 清理结果、路由注册变更、依赖注入变更、编译与测试结果、尚未解决问题）

# Task Dependencies

- Task 2、Task 3、Task 4 依赖 Task 1 建立的目录与迁移范式（可并行，但建议按 1 → 2 → 3 → 4 顺序执行以减少冲突）
- Task 5 依赖 Task 1-4 全部完成
- Task 6 依赖 Task 5
