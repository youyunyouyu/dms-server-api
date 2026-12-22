# API 层与业务模块解耦重构报告

> 依据：`docs/API 层与业务模块解耦重构规范.md`
> 范围：仅目录与分层重构，不改业务逻辑、URL、请求/响应结构、认证授权规则。
> 规格与任务：`.trae/specs/refactor-api-layer-decoupling/{spec.md,tasks.md,checklist.md}`

---

## 1. 原目录结构与新目录结构对比

### 1.1 重构前

```text
dms-server-api/
├── api/
│   ├── platform/v1/routes.go      # 仅 URL 前缀分组 + 中间件，直接调用 modules/*.RegisterRoutes
│   ├── merchant/v1/routes.go
│   ├── device/v1/routes.go
│   └── openapi/v1/routes.go       # 含 6 个内联 stub handler
├── modules/
│   ├── device/{handler,routes.go,model,repository,service}
│   ├── deviceauth/{handler,routes.go,model,service}
│   ├── devicecomm/{handler,routes.go,model,service}
│   ├── deviceidentity/{handler,routes.go,crypto,model,repository,service}
│   ├── identity/{handler,routes.go,model,service}
│   ├── merchant/{handler,routes.go,model,repository,service}
│   ├── openauth/{handler,routes.go,model,service}
│   ├── shop/{handler,routes.go,model,repository,service}
│   ├── system/{handler,routes.go,service}
│   └── user/{handler,routes.go,model,repository,service}
└── internal/bootstrap/routes.go   # 额外直接调用 modules/openauth.RegisterRoutes
```

问题：Handler、Gin 依赖、HTTP 状态码、路由注册全部落在 `modules`，`api` 只是空壳；一个 `deviceidentity/handler` 包内混了设备端与平台端两套接口。

### 1.2 重构后

```text
dms-server-api/
├── api/
│   ├── platform/v1/
│   │   ├── routes.go
│   │   ├── identity/{handler.go,routes.go}
│   │   ├── user/{handler.go,handler_test.go,routes.go}
│   │   ├── device/{handler.go,routes.go}
│   │   ├── system/{handler.go,handler_test.go,routes.go}
│   │   ├── deviceidentity/{activation_code.go,credential.go,errors.go,routes.go}
│   │   └── routes_regression_test.go
│   ├── merchant/v1/
│   │   ├── routes.go
│   │   ├── identity/{handler.go,routes.go}
│   │   ├── merchant/{handler.go,routes.go}
│   │   ├── shop/{handler.go,routes.go}
│   │   └── routes_regression_test.go
│   ├── device/v1/
│   │   ├── routes.go
│   │   ├── deviceidentity/{enrollment.go,auth.go,errors.go,routes.go}
│   │   ├── deviceauth/{handler.go,routes.go}
│   │   ├── devicecomm/{handler.go,routes.go}
│   │   └── routes_regression_test.go
│   └── openapi/v1/
│       ├── routes.go
│       ├── openauth/{handler.go,routes.go}
│       ├── device/handler.go
│       ├── order/handler.go
│       └── routes_regression_test.go
├── modules/                      # 只剩业务层
│   ├── device/{model,repository,service}
│   ├── deviceauth/{model,service}
│   ├── devicecomm/{model,service}
│   ├── deviceidentity/{crypto,model,repository,service}
│   ├── identity/{model,service}
│   ├── merchant/{model,repository,service}
│   ├── openauth/{model,service}
│   ├── shop/{model,repository,service}
│   ├── system/service
│   └── user/{model,repository,service}
└── internal/bootstrap/routes.go   # 只依赖 api/{端}/v1
```

---

## 2. 所有 Handler 迁移清单

共迁移 10 个 `handler` 目录、16 个文件、约 40 个 Handler 方法，全部保持逐行等价。

| # | 原位置 | 迁移到 |
|---|---|---|
| 1 | `modules/identity/handler/handler.go`（平台端） | `api/platform/v1/identity/handler.go` |
| 2 | `modules/identity/handler/handler.go`（商家端） | `api/merchant/v1/identity/handler.go` |
| 3 | `modules/user/handler/handler.go` | `api/platform/v1/user/handler.go` |
| 4 | `modules/device/handler/handler.go` | `api/platform/v1/device/handler.go` |
| 5 | `modules/system/handler/handler.go` | `api/platform/v1/system/handler.go` |
| 6 | `modules/deviceidentity/handler/activation_code_handler.go` | `api/platform/v1/deviceidentity/activation_code.go` |
| 7 | `modules/deviceidentity/handler/credential_handler.go` | `api/platform/v1/deviceidentity/credential.go` |
| 8 | `modules/deviceidentity/handler/errors.go` | `api/platform/v1/deviceidentity/errors.go`（`mapError`） |
| 9 | `modules/deviceidentity/handler/enrollment_handler.go` | `api/device/v1/deviceidentity/enrollment.go` |
| 10 | `modules/deviceidentity/handler/auth_handler.go` | `api/device/v1/deviceidentity/auth.go` |
| 11 | `modules/deviceidentity/handler/errors.go` | `api/device/v1/deviceidentity/errors.go`（同 8，按端各留一份） |
| 12 | `modules/deviceauth/handler/handler.go` | `api/device/v1/deviceauth/handler.go` |
| 13 | `modules/devicecomm/handler/handler.go` | `api/device/v1/devicecomm/handler.go` |
| 14 | `modules/openauth/handler/handler.go` | `api/openapi/v1/openauth/handler.go` |
| 15 | `api/openapi/v1/routes.go`（内联 stub ×4，设备） | `api/openapi/v1/device/handler.go` |
| 16 | `api/openapi/v1/routes.go`（内联 stub ×2，订单） | `api/openapi/v1/order/handler.go` |

随 Handler 一并迁移的测试：`modules/user/handler/handler_test.go` → `api/platform/v1/user/handler_test.go`；`modules/system/handler/handler_test.go` → `api/platform/v1/system/handler_test.go`。

---

## 3. 每个 Handler 的原位置与新位置

### 3.1 平台管理端 `/api/platform/v1`（24 条路由）

| Handler 方法 | 原位置 | 新位置 |
|---|---|---|
| `Login/Refresh/Logout/Me` | `modules/identity/handler/handler.go` | `api/platform/v1/identity/handler.go` |
| `Create/Get/List/Update/Delete` | `modules/user/handler/handler.go` | `api/platform/v1/user/handler.go` |
| `Create/Get/List/Update/Delete` | `modules/device/handler/handler.go` | `api/platform/v1/device/handler.go` |
| `Info` | `modules/system/handler/handler.go` | `api/platform/v1/system/handler.go` |
| `Generate/List/Get/Revoke` | `modules/deviceidentity/handler/activation_code_handler.go` | `api/platform/v1/deviceidentity/activation_code.go` |
| `ListCredentials/RevokeCredential/ListFingerprints/DisableDevice/EnableDevice` | `modules/deviceidentity/handler/credential_handler.go` | `api/platform/v1/deviceidentity/credential.go` |
| `mapError` / `createdByFromContext` | `modules/deviceidentity/handler/{errors,auth_handler}.go` | `api/platform/v1/deviceidentity/{errors,activation_code}.go` |

### 3.2 商家管理端 `/api/merchant/v1`（15 条路由）

| Handler 方法 | 原位置 | 新位置 |
|---|---|---|
| `Login/Refresh/Logout/Me`（merchant 变体） | `modules/identity/handler/handler.go` | `api/merchant/v1/identity/handler.go` |
| `GetProfile/UpdateProfile/ListMembers/AddMember/UpdateMember/RemoveMember` | `modules/merchant/handler/handler.go` | `api/merchant/v1/merchant/handler.go` |
| `CreateShop/GetShop/ListShops/UpdateShop/DeleteShop` | `modules/shop/handler/handler.go` | `api/merchant/v1/shop/handler.go` |

### 3.3 设备端 `/api/device/v1`（12 条路由）

| Handler 方法 | 原位置 | 新位置 |
|---|---|---|
| `Enroll` | `modules/deviceidentity/handler/enrollment_handler.go` | `api/device/v1/deviceidentity/enrollment.go` |
| `Challenge/Verify` | `modules/deviceidentity/handler/auth_handler.go` | `api/device/v1/deviceidentity/auth.go` |
| `Login/Refresh/Logout` | `modules/deviceauth/handler/handler.go` | `api/device/v1/deviceauth/handler.go` |
| `Heartbeat/GetConfig/AckConfig/ReportStatus/ReportEvent/ReportLog` | `modules/devicecomm/handler/handler.go` | `api/device/v1/devicecomm/handler.go` |

### 3.4 开放 API（7 条路由）

| Handler 方法 | 原位置 | 新位置 |
|---|---|---|
| `Token`（`POST /open/oauth/token`） | `modules/openauth/handler/handler.go` | `api/openapi/v1/openauth/handler.go` |
| 设备 stub ×4 | `api/openapi/v1/routes.go`（内联） | `api/openapi/v1/device/handler.go` |
| 订单 stub ×2 | `api/openapi/v1/routes.go`（内联） | `api/openapi/v1/order/handler.go` |

---

## 4. 无法确定 API 归属的代码清单

盘点阶段标记的 4 处，均已在迁移中明确处理，**没有遗留归属不明的 Handler**：

| 代码 | 处理结论 |
|---|---|
| `modules/identity/handler`（同包服务四端中的两端） | 业务逻辑保留在 `modules/identity/service`；Handler 在 platform / merchant 两端各留一份薄封装，audience 由各端在构造时固定（`AudiencePlatform` / `AudienceMerchant`），移除 `_target_audience` context 传参。 |
| `modules/deviceidentity/handler`（一包混两端） | 按语义拆分：`enroll`、`auth/challenge`、`auth/verify` → 设备端；`device-activation-codes/*`、`devices/:id/{credentials,fingerprints,disable,enable}` → 平台端。 |
| `createdByFromContext`（定义在设备端文件、被平台端使用） | 仅平台端激活码生成使用，随平台端 Handler 迁到 `api/platform/v1/deviceidentity/activation_code.go`，未复制到设备端。 |
| `modules/device/handler` | 仅平台端注册；该模块 `repository` 被 `deviceauth` 复用属正常业务复用，不随 Handler 迁移。 |

---

## 5. Modules 清理结果

- 删除 10 个 `modules/*/handler` 目录（含迁移后残留的空目录）与 9 个 `modules/*/routes.go`。
- 删除 `modules/deviceidentity/routes.go` 中的 `RegisterPlatformRoutes`（设备端部分后续整体迁出后删除整个文件）。
- `modules/` 下 `github.com/gin-gonic/gin` 引用数：**0**。
- `modules/` 下 `dms-server-api/api/` 导入数：**0**（Modules 不依赖 API）。
- `modules/` 下 `http.Status` / `net/http` / `gin.Context`：仅存 9 处**注释**，用于声明「Service/Repository 不接收 `*gin.Context`」的架构约定，无实际 HTTP 代码。
- 保留：`service`、`repository`、`model`、`crypto`，以及跨模块共享的业务 DTO。

### 5.1 DTO 未迁移的决策与依据

`modules/*/model` 中的请求/响应结构全部作为 Service 方法签名使用（如 `CreateDevice(ctx, model.CreateDeviceRequest)`、`Generate(ctx, model.GenerateActivationCodesRequest)`、`IssueToken(ctx, openmodel.TokenRequest)`），属规范 §4 允许保留的「业务 DTO」，因此**整体保留在 `modules`**，未复制到 `api`。理由：

1. 迁移会迫使改写 Service 签名与全部调用点，触发规范 §10.10 禁止的大规模无关重写；
2. `modules` 不允许依赖 `api`，把 Service 使用的结构迁到 `api` 会形成反向依赖；
3. 这些结构被 swagger 注解引用，迁移会改变生成文档中的定义名，与 §10.4「不修改响应结构」冲突。

---

## 6. 路由注册变更情况

### 6.1 注册入口变更

| 位置 | 变更前 | 变更后 |
|---|---|---|
| `api/platform/v1/routes.go` | 调 `modules/{identity,user,device,system,deviceidentity}.Register*Routes` | 调 `api/platform/v1/{identity,user,device,system,deviceidentity}.RegisterRoutes` |
| `api/merchant/v1/routes.go` | 调 `modules/{identity,merchant,shop}` | 调 `api/merchant/v1/{identity,merchant,shop}`；`MerchantResolver` 构造移入 `api/merchant/v1/identity` |
| `api/device/v1/routes.go` | 调 `modules/{deviceidentity,deviceauth,devicecomm}` | 调 `api/device/v1/{deviceidentity,deviceauth,devicecomm}` |
| `api/openapi/v1/routes.go` | 自身含 6 个内联 stub，OAuth 由 bootstrap 单独注册 | 调 `api/openapi/v1/{openauth,device,order}`；OAuth 端点在内部注册一次 |
| `internal/bootstrap/routes.go` | `openapi` 与 `all` 分支各自额外调用 `modules/openauth.RegisterRoutes` | 删除该调用与 import，两分支行为等价（仍各注册一次） |

URL 前缀、分组层级、中间件挂载点与顺序均保持不变：

- Platform：`/api/platform/v1`；`protected` 组的 `Authenticate(platform-api)` **仍为注释状态**（原 `//TODO 临时注释`，本次不擅自开启）。
- Merchant：`/api/merchant/v1`；`Authenticate(merchant-api)` → `MerchantContext()`，identity 子组自带 `/auth` 的免认证与认证拆分。
- Device：`/api/device/v1`；`deviceidentity`（免认证）、`deviceauth`（内部拆分）在前，`devicecomm` 挂 `Authenticate(device-api)`。
- OpenAPI：`/open/oauth/token` 与 `/open/v1`；`Authenticate(open-api)` + `RequireScope(...)` 链不变。

### 6.2 全量路由回归（58 条，方法 + 完整路径与重构前完全一致）

回归测试文件：`api/platform/v1/routes_regression_test.go`（24 条）、`api/merchant/v1/routes_regression_test.go`（15 条）、`api/device/v1/routes_regression_test.go`（12 条）、`api/openapi/v1/routes_regression_test.go`（7 条）。期望集合由 `git show HEAD:modules/*/routes.go` 与旧 `api/*/v1/routes.go` 逐条枚举得出，断言 `engine.Routes()` 集合与期望集合完全相等。

| Method | Path |
|---|---|
| POST | /api/platform/v1/auth/login |
| POST | /api/platform/v1/auth/refresh |
| POST | /api/platform/v1/auth/logout |
| GET | /api/platform/v1/auth/me |
| GET/POST | /api/platform/v1/users |
| GET/PUT/DELETE | /api/platform/v1/users/:id |
| GET/POST | /api/platform/v1/devices |
| GET/PUT/DELETE | /api/platform/v1/devices/:id |
| GET | /api/platform/v1/devices/:id/credentials |
| POST | /api/platform/v1/devices/:id/credentials/:key_id/revoke |
| GET | /api/platform/v1/devices/:id/fingerprints |
| POST | /api/platform/v1/devices/:id/disable |
| POST | /api/platform/v1/devices/:id/enable |
| GET/POST | /api/platform/v1/device-activation-codes |
| GET | /api/platform/v1/device-activation-codes/:id |
| POST | /api/platform/v1/device-activation-codes/:id/revoke |
| GET | /api/platform/v1/system/info |
| POST | /api/merchant/v1/auth/login |
| POST | /api/merchant/v1/auth/refresh |
| POST | /api/merchant/v1/auth/logout |
| GET | /api/merchant/v1/auth/me |
| GET/PUT | /api/merchant/v1/profile |
| GET/POST | /api/merchant/v1/members |
| PUT/DELETE | /api/merchant/v1/members/:id |
| GET/POST | /api/merchant/v1/shops |
| GET/PUT/DELETE | /api/merchant/v1/shops/:id |
| POST | /api/device/v1/enroll |
| POST | /api/device/v1/auth/login |
| POST | /api/device/v1/auth/refresh |
| POST | /api/device/v1/auth/challenge |
| POST | /api/device/v1/auth/verify |
| POST | /api/device/v1/auth/logout |
| POST | /api/device/v1/heartbeat |
| GET | /api/device/v1/config |
| POST | /api/device/v1/config/ack |
| POST | /api/device/v1/status |
| POST | /api/device/v1/events |
| POST | /api/device/v1/logs |
| POST | /open/oauth/token |
| GET | /open/v1/devices |
| GET | /open/v1/devices/:id |
| GET | /open/v1/devices/:id/status |
| POST | /open/v1/devices/:id/commands |
| GET | /open/v1/orders |
| GET | /open/v1/orders/:id |

---

## 7. 依赖注入变更情况

- 保持既有方式，未引入 DI 框架（§10.9）：由各端 `api/{端}/v1/{模块}/routes.go` 内部完成 `repository.New → service.New → handler.New` 组装并注册路由，逻辑逐行迁移自原 `modules/{模块}/routes.go`。
- `db == nil` 的 nil 安全语义保留（repo 为 nil → Service 返回 `ErrServiceUnavailable` → Handler 映射 503，不 panic）。
- Service 实例可被多个 API 端共享：`modules/identity/service` 由 platform 与 merchant 各自构造实例，业务逻辑只有一份；`modules/merchant/service` 同时作为 identity 的 `MerchantResolver` 与 `/profile` 的 Service 使用。
- 依赖参数收敛：`api/platform/v1/deviceidentity.Options` 由原 6 字段（DB/JWT/Redis/Logger/ChallengeTTL/TokenTTL）收敛为平台端实际使用的 `DB + Logger`；设备端 `api/device/v1/deviceidentity.Options` 保持全量 6 字段（需要 Redis ChallengeStore 与 TTL）。
- `internal/bootstrap/routes.go` 不再依赖任何 `modules/*` 路由注册函数（仅保留 `modules/openauth` 的 import 已删除），四端入口函数签名全部保持不变，bootstrap 调用点仅删两行。

---

## 8. 编译和测试结果

```text
go vet ./...      → exit 0
go build ./...    → exit 0
go test ./...     → exit 0（全部 ok / no test files，无 FAIL）
```

| 测试 | 结果 |
|---|---|
| `api/platform/v1`：`routes_test.go`（既有）+ `routes_regression_test.go`（新，24 条） | PASS |
| `api/merchant/v1`：`routes_regression_test.go`（新，15 条） | PASS |
| `api/device/v1`：`routes_test.go`（既有）+ `routes_regression_test.go`（新，12 条） | PASS |
| `api/openapi/v1`：`routes_regression_test.go`（新，7 条） | PASS |
| `api/platform/v1/user`、`api/platform/v1/system`（迁移后的 Handler 测试） | PASS |
| `modules/*` 既有单元测试 | PASS |

其他核对项：`go.mod` / `go.sum` 未修改；`migrations/`、`configs/`、`internal/{auth,middleware}`、`pkg/response`、`docs/swagger` 未修改；swagger 注解随 Handler 原样迁移（`@Summary/@Param/@Success/@Router` 内容与路径未变）。

swagger 等价性验证：用 `swag init --generalInfo cmd/service/main.go --output .tmp-swagger --parseDependency --parseInternal` 生成到临时目录后与仓库既有 `docs/swagger/swagger.json` 逐字节比对，结果**完全一致**（比对完成后已删除临时目录），说明本次迁移未改变任何接口文档契约。

---

## 9. 尚未解决的问题

1. **平台端认证中间件仍处于注释状态**：`api/platform/v1/routes.go` 中 `protected.Use(middleware.Authenticate(jwt, auth.AudiencePlatform))` 原为 `//TODO 临时注释`，重构前后行为一致。本次按「不扩大范围」原则未开启，需业务方确认后单独处理。
2. **仓库存在 49 个从未 gofmt 的既有文件**（`cmd/`、`internal/` 多数文件、`modules/*/{model,service,repository}`、`pkg/response`）。本次仅对重构新增/修改的文件执行 gofmt（`gofmt -l api internal/bootstrap/routes.go` 无输出），仓库级 `gofmt -w .` 会产生与本次重构无关的批量改动，未执行，建议作为独立提交。
3. **HTTP 专用 DTO 仍留在 `modules/*/model`**：`identitymodel.LoginRequest`、`identitymodel.RefreshRequest`、`deviceauthmodel.DeviceRefreshRequest` 严格来说只被 Handler 使用，按第 5.1 节理由本轮保留；若要彻底迁移，需同步调整 swagger 注解引用类型，建议单独评估。
4. **`api/*/v1/{handler,middleware,request,response}` 等既有空目录**：为历史遗留空目录，本次未清理（不影响编译）。
5. **`modules` 中的业务层注释与文档**（如 `docs/` 下其他架构文档）描述的是「模块自带 handler」的旧结构，未在本次范围内同步更新。
