# API 层与业务模块解耦重构 Spec

## Why

`modules/*/handler` + `modules/*/routes.go` 目前同时承担 HTTP 接入与业务模块内部职责，四端（平台 / 商家 / 设备 / 开放 API）的 Handler 混在业务模块里，`api/` 目录只剩一个空壳路由入口。需要把 HTTP 接入层整体上移到 `api/`，让 `modules/` 回归纯业务层，为后续新增 API 端与接口降低维护成本。

## What Changes

- 迁移 10 个 `modules/*/handler` 目录中的 HTTP Handler 到 `api/{端}/v1/{业务模块}/`。
- 迁移 9 个 `modules/*/routes.go` 的路由注册与 Handler→Service 组装逻辑到 `api/{端}/v1/{业务模块}/routes.go`。
- `api/{端}/v1/routes.go` 改为调用本端各业务模块的 `RegisterRoutes`，不再直接依赖 `modules/{模块}` 的包级 `RegisterRoutes`。
- `api/openapi/v1/routes.go` 内联的 6 个 stub handler 拆分到 `api/openapi/v1/device` 与 `api/openapi/v1/order`。
- `modules/openauth` 的 `/open/oauth/token` 注册逻辑上移到 `api/openapi/v1/openauth`，`internal/bootstrap` 不再直接依赖 `modules/openauth`。
- `modules/` 删除全部 Handler、路由注册、Gin 依赖，只保留 service / repository / model / crypto。
- **BREAKING**（仅代码结构）：`modules/*/handler`、`modules/*/routes.go` 包路径不再存在。
- 不改变任何 URL、HTTP Method、请求字段、响应结构、状态码、认证与授权行为。

## 现状盘点（第一阶段产出）

### 1. 现有分层事实

| 层 | 位置 | 说明 |
|---|---|---|
| 四端入口 | `api/{platform,merchant,device,openapi}/v1/routes.go` | 只做 URL 前缀分组 + 中间件 + 调用 `modules/*.RegisterRoutes` |
| Handler | `modules/*/handler/*.go` | 10 个目录、16 个文件，含 Gin 依赖 |
| 路由注册 | `modules/*/routes.go` | 9 个文件，组装 repo→service→handler 并注册路由 |
| 业务层 | `modules/*/service`、`repository`、`model`、`crypto` | 可保留 |
| 主入口 | `internal/bootstrap/routes.go` | 按 mode 调用四端 + `modules/openauth.RegisterRoutes` |

### 2. Handler 与 API 端归属清单

平台管理端 URL 前缀 `/api/platform/v1`：

| 原位置 | Handler / 方法 | 目标位置 |
|---|---|---|
| `modules/identity/handler/handler.go` | `Handler.Login/Refresh/Logout/Me`（无 merchant_id 变体） | `api/platform/v1/identity/handler.go` |
| `modules/user/handler/handler.go` | `Handler.Create/Get/List/Update/Delete` | `api/platform/v1/user/handler.go` |
| `modules/device/handler/handler.go` | `Handler.Create/Get/List/Update/Delete` | `api/platform/v1/device/handler.go` |
| `modules/system/handler/handler.go` | `Handler.Info` | `api/platform/v1/system/handler.go` |
| `modules/deviceidentity/handler/activation_code_handler.go` | `ActivationCodeHandler.Generate/List/Get/Revoke` | `api/platform/v1/deviceidentity/activation_code.go` |
| `modules/deviceidentity/handler/credential_handler.go` | `CredentialHandler.ListCredentials/RevokeCredential/ListFingerprints/DisableDevice/EnableDevice` | `api/platform/v1/deviceidentity/credential.go` |
| `modules/deviceidentity/handler/errors.go` | `mapError`（哨兵错误 → HTTP 状态码） | 复制到 `api/platform/v1/deviceidentity/errors.go` |

商家管理端 URL 前缀 `/api/merchant/v1`：

| 原位置 | Handler / 方法 | 目标位置 |
|---|---|---|
| `modules/identity/handler/handler.go` | `Handler.Login/Refresh/Logout/Me`（带 `MerchantResolver` 变体） | `api/merchant/v1/identity/handler.go` |
| `modules/merchant/handler/handler.go` | `GetProfile/UpdateProfile/ListMembers/AddMember/UpdateMember/RemoveMember` | `api/merchant/v1/merchant/handler.go` |
| `modules/shop/handler/handler.go` | `CreateShop/GetShop/ListShops/UpdateShop/DeleteShop` | `api/merchant/v1/shop/handler.go` |

设备端 URL 前缀 `/api/device/v1`：

| 原位置 | Handler / 方法 | 目标位置 |
|---|---|---|
| `modules/deviceidentity/handler/enrollment_handler.go` | `EnrollmentHandler.Enroll` | `api/device/v1/deviceidentity/enrollment.go` |
| `modules/deviceidentity/handler/auth_handler.go` | `AuthHandler.Challenge/Verify` | `api/device/v1/deviceidentity/auth.go` |
| `modules/deviceidentity/handler/errors.go` | `mapError` | 复制到 `api/device/v1/deviceidentity/errors.go` |
| `modules/deviceauth/handler/handler.go` | `Login/Refresh/Logout` | `api/device/v1/deviceauth/handler.go` |
| `modules/devicecomm/handler/handler.go` | `Heartbeat/GetConfig/AckConfig/ReportStatus/ReportEvent/ReportLog` | `api/device/v1/devicecomm/handler.go` |

开放 API：

| 原位置 | Handler / 方法 | 目标位置 |
|---|---|---|
| `modules/openauth/handler/handler.go` | `Handler.Token`（`POST /open/oauth/token`） | `api/openapi/v1/openauth/handler.go` |
| `api/openapi/v1/routes.go`（内联 stub） | `stubDevicesList/stubDeviceGet/stubDeviceStatus/stubDeviceCommand` | `api/openapi/v1/device/handler.go` |
| `api/openapi/v1/routes.go`（内联 stub） | `stubOrdersList/stubOrderGet` | `api/openapi/v1/order/handler.go` |

### 3. 路由注册迁移清单

| 原位置 | 目标位置 | 备注 |
|---|---|---|
| `modules/identity/routes.go` | `api/platform/v1/identity/routes.go` + `api/merchant/v1/identity/routes.go` | 双端拆成两份；audience 由各端固定（platform-api / merchant-api），去掉 `_target_audience` context 传递 |
| `modules/user/routes.go` | `api/platform/v1/user/routes.go` | |
| `modules/device/routes.go` | `api/platform/v1/device/routes.go` | |
| `modules/system/routes.go` | `api/platform/v1/system/routes.go` | 仍接收 `*db.DB` |
| `modules/deviceidentity/routes.go` | `api/platform/v1/deviceidentity/routes.go` + `api/device/v1/deviceidentity/routes.go` | `RegisterPlatformRoutes` / `RegisterDeviceRoutes` 各自落到对应端 |
| `modules/merchant/routes.go` | `api/merchant/v1/merchant/routes.go` | |
| `modules/shop/routes.go` | `api/merchant/v1/shop/routes.go` | |
| `modules/deviceauth/routes.go` | `api/device/v1/deviceauth/routes.go` | |
| `modules/devicecomm/routes.go` | `api/device/v1/devicecomm/routes.go` | |
| `modules/openauth/routes.go` | `api/openapi/v1/openauth/routes.go` | 由 `api/openapi/v1/routes.go` 调用，`internal/bootstrap` 删除该直接依赖 |

### 4. 需要一起迁移的测试

| 原位置 | 目标位置 |
|---|---|
| `modules/user/handler/handler_test.go` | `api/platform/v1/user/handler_test.go` |
| `modules/system/handler/handler_test.go` | `api/platform/v1/system/handler_test.go` |

### 5. 无法确定 API 归属的代码

| 代码 | 结论 |
|---|---|
| `modules/identity/handler`（Login/Refresh/Logout/Me） | 被平台端与商家端共用。业务逻辑保留在 `modules/identity/service`；Handler 在两端各留一份薄封装，只传各自 audience。不视为归属不明。 |
| `modules/deviceidentity/handler` | 一个包内混了两端接口（设备端 enroll/challenge/verify + 平台端激活码/凭证），按方法拆分到两端。 |
| `modules/device/handler` | 仅被平台端注册；该模块 `repository` 被 `deviceauth` 复用属正常业务复用，不随 Handler 迁移。 |
| `auth_handler.go` 中的 `createdByFromContext` | 仅被平台端激活码生成使用，迁移到 `api/platform/v1/deviceidentity`，不复制到设备端。 |

未发现真正无法判定归属的 Handler。

### 6. DTO 归属判定（关键决策）

现有 `modules/*/model` 中的「请求/响应结构」几乎全部作为 **Service 方法签名入参/返回值** 使用，例如：

- `service.CreateDevice(ctx, req model.CreateDeviceRequest)`、`service.ListUsers(...) (*model.ListUserResponse, error)`
- `service.Generate(ctx, req model.GenerateActivationCodesRequest)`、`service.Heartbeat(ctx, id, req model.HeartbeatRequest)`
- `service.IssueToken(ctx, req openmodel.TokenRequest)`、`service.Login(ctx, req model.DeviceLoginRequest)`

因此按规范 §4「业务 DTO 可以继续保留」处理：**DTO 全部保留在 `modules/*/model`**，Handler 继续引用模块 DTO，API 层不复制结构。

理由（同时记入重构报告）：

1. 若迁移 DTO，必须改写 Service 签名与全部调用点，属于规范 §10.10 禁止的大规模无关重写。
2. `modules` 不允许依赖 `api`；把被 Service 使用的结构迁到 `api` 会形成反向依赖。
3. 这些结构被 swagger 注解（`@Param ... body model.XxxRequest`）引用；迁移会改变生成文档中的定义名，与 §10.4「不修改响应结构」冲突。

真正「仅 HTTP 出入参、且 Service 不感知」的少数结构（`identitymodel.LoginRequest`、`identitymodel.RefreshRequest`、`deviceauthmodel.DeviceRefreshRequest`）本次同样保留在模块 model 内，理由同上第 3 点（swagger 定义名不变）。在重构报告的「尚未解决问题」中记录为可选的后续增量项。

### 7. 依赖注入决策

保持现有方式，不引入 DI 框架（§10.9）：各端 `api/{端}/v1/{模块}/routes.go` 内部完成 `repository.New → service.New → handler.New` 组装并注册路由，等价迁移自 `modules/{模块}/routes.go`。Service 依然可被多端复用（identity 由两端各自构造实例，业务逻辑只有一份）。

## 目标目录结构

```text
api/
├── platform/v1/
│   ├── routes.go
│   ├── identity/{handler.go,routes.go}
│   ├── user/{handler.go,handler_test.go,routes.go}
│   ├── device/{handler.go,routes.go}
│   ├── system/{handler.go,handler_test.go,routes.go}
│   └── deviceidentity/{activation_code.go,credential.go,errors.go,routes.go}
├── merchant/v1/
│   ├── routes.go
│   ├── identity/{handler.go,routes.go}
│   ├── merchant/{handler.go,routes.go}
│   └── shop/{handler.go,routes.go}
├── device/v1/
│   ├── routes.go
│   ├── deviceidentity/{enrollment.go,auth.go,errors.go,routes.go}
│   ├── deviceauth/{handler.go,routes.go}
│   └── devicecomm/{handler.go,routes.go}
└── openapi/v1/
    ├── routes.go
    ├── openauth/{handler.go,routes.go}
    ├── device/handler.go
    └── order/handler.go

modules/            # 仅保留业务层
├── device/{model,repository,service}
├── deviceauth/{model,service}
├── devicecomm/{model,service}
├── deviceidentity/{crypto,model,repository,service}
├── identity/{model,service}
├── merchant/{model,repository,service}
├── openauth/{model,service}
├── shop/{model,repository,service}
├── system/service
└── user/{model,repository,service}
```

## Impact

- Affected specs：`add-device-identity-enrollment`（已完成，其产出的路由与测试必须保持等价）。
- Affected code：
  - `api/{platform,merchant,device,openapi}/v1/**`
  - `modules/{device,deviceauth,devicecomm,deviceidentity,identity,merchant,openauth,shop,system,user}/**`
  - `internal/bootstrap/routes.go`
- 不改动：`go.mod`、`migrations/`、`configs/`、`internal/middleware`、`internal/auth`、`pkg/response`、`docs/swagger` 生成产物。

## ADDED Requirements

### Requirement: API 层按四端隔离组织

`api/` SHALL 按 `{端}/v1/{业务模块}` 组织，每个业务模块目录 SHALL 只包含该端该模块的 Handler 与路由注册。

#### Scenario: 平台端设备治理接口
- **WHEN** 审查 `api/platform/v1/deviceidentity`
- **THEN** 目录内只有激活码与凭证治理的 Handler、错误映射与路由注册，不包含设备端 enroll/challenge/verify

#### Scenario: 设备端注册接口
- **WHEN** 审查 `api/device/v1/deviceidentity`
- **THEN** 目录内只有 enroll / auth/challenge / auth/verify 的 Handler 与路由注册

### Requirement: Modules 层不含 HTTP 接入代码

`modules/` SHALL NOT 包含 Handler、`gin.Context`、HTTP 状态码、路由注册。

#### Scenario: 静态检查
- **WHEN** 在 `modules/` 下搜索 `github.com/gin-gonic/gin`
- **THEN** 无任何匹配

## MODIFIED Requirements

### Requirement: 四端路由注册入口

`api/{端}/v1/routes.go` 保持现有函数签名与 URL 前缀（`/api/platform/v1`、`/api/merchant/v1`、`/api/device/v1`、`/open/v1`、`/open/oauth/token`），但注册来源改为本端 `api/{端}/v1/{模块}.RegisterRoutes`；`internal/bootstrap/routes.go` 不再直接依赖 `modules/*` 的路由注册函数与 `modules/openauth`。

## REMOVED Requirements

### Requirement: 业务模块自带 HTTP 路由注册

**Reason**：与 API 层解耦目标冲突，Handler 与路由属于接入层。

**Migration**：`modules/*/routes.go` 内容等价迁移至 `api/{端}/v1/{模块}/routes.go`；`modules/*/handler` 内容等价迁移至 `api/{端}/v1/{模块}/`，Service 调用关系与错误映射保持逐行等价。
