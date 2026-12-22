# Checklist

- [x] `api/platform/v1/identity`、`user`、`device`、`system`、`deviceidentity` 五个目录存在，且每个目录内只有 Handler（含随迁的 `handler_test.go`）与 `routes.go`
- [x] `api/merchant/v1/identity`、`merchant`、`shop` 三个目录存在，且 Handler 从 `gin.Context` 取 `merchant_id` 的方式与改造前一致（`merchantIDFromContext` 原样保留）
- [x] `api/device/v1/deviceidentity`、`deviceauth`、`devicecomm` 三个目录存在，且设备端 enroll/challenge/verify 与平台端激活码/凭证治理已分别落在两端目录中
- [x] `api/openapi/v1/openauth`、`device`、`order` 目录存在，`/open/oauth/token` 仍可注册，6 个 stub 接口行为不变
- [x] `modules/` 下不存在任何 `handler` 目录（含空目录已清除）或 `routes.go` 文件
- [x] 在 `modules/` 下搜索 `github.com/gin-gonic/gin` 无匹配
- [x] 在 `modules/` 下搜索 `dms-server-api/api` 无匹配（Modules 不依赖 API）
- [x] 所有既有 URL 路径、HTTP Method、请求字段、响应 JSON 结构、HTTP 状态码与改造前一致（四端路由回归测试 58/58 全等；`swag init` 重新生成的 `swagger.json` 与仓库既有产物逐字节一致）
- [x] 四端中间件挂载顺序与改造前一致（device 端 `Authenticate(device-api)`、merchant 端 `Authenticate(merchant-api)` + `MerchantContext`、openapi 端 scope 校验不变；platform 端 Authenticate 仍与改造前一致，保持原 `//TODO 临时注释` 状态）
- [x] swagger 注解（`@Summary/@Param/@Success/@Router`）随 Handler 一起迁移且内容未改，`swag init` 仍能解析（退出码 0，产物与既有 `docs/swagger/swagger.json` 完全一致）
- [x] 重构涉及的所有文件 `gofmt -l` 无输出（仓库既有 49 个从未格式化的文件不在本次范围，已记入重构报告 §9 第 2 条，建议独立提交处理）
- [x] `go build ./...` 通过
- [x] `go vet ./...` 通过
- [x] `go test ./...` 通过（含迁移后的 `api/platform/v1/user`、`api/platform/v1/system` 测试与四端 58 条路由回归测试）
- [x] `go.mod` 与 `go.sum` 未被修改
- [x] 已输出 `docs/API层解耦重构报告.md` 且覆盖规范 §11 的 9 项交付内容
