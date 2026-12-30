# DMS Server API 四端架构与开发实施规范

## 1. 项目目标

本项目是基于 Go + Cobra + Gin 构建的 DMS 后端服务。

采用模块化单体架构（Modular Monolith），在同一个 Go 项目、同一个 Go Module 中，提供四套相互独立的 API：

1. Platform API：平台管理端
2. Merchant API：商家管理端
3. Device API：设备通信端
4. Open API：第三方开放接口

本次架构调整的核心目标：

- 四套 API 的路由、认证、请求和响应结构相互独立。
- 四套 API 独立管理版本，不共用版本生命周期。
- 业务领域模块可以共享，不重复实现业务逻辑。
- 商家端、平台端升级不能影响旧设备 API。
- 默认使用一个服务实例运行全部 API。
- 预留将不同 API 独立部署的能力。
- 保持现有业务和设备协议兼容，避免无必要的破坏性改造。

## 2. 核心架构决策

### 2.1 项目组织方式

采用：

**一个项目 + 四套 API 入口 + 共享业务模块 + 一个默认运行实例。**

不采用四个独立 Go 项目，也不在当前阶段拆分微服务。

### 2.2 API URL 采用独立版本管理

最终确定使用方案 B：

| API 类型 | URL 前缀 | 版本管理 |
|---|---|---|
| Platform API | `/api/platform/v1/` | 独立版本 |
| Merchant API | `/api/merchant/v1/` | 独立版本 |
| Device API | `/api/device/v1/` | 独立版本 |
| Open API | `/open/v1/` | 独立版本 |

注意：

- 不使用 `/api/v1/platform/`。
- 不使用 `/api/v1/merchant/`。
- 不使用 `/api/v1/device/`。
- Platform、Merchant、Device 分别维护自己的版本号。
- Open API 使用独立的版本号体系。
- 某一套 API 升级，不要求其他 API 同步升级。

例如：

```text
/api/platform/v1/users
/api/merchant/v2/devices
/api/device/v1/heartbeat
/open/v1/devices
```

上述路径只是说明不同 API 可以独立演进，实际开发初期均从 v1 开始。

### 2.3 源码目录与 URL 保持对应

源码目录采用：

```text
api/
├── platform/
│   └── v1/
├── merchant/
│   └── v1/
├── device/
│   └── v1/
└── openapi/
    └── v1/
```

## 3. 推荐项目目录结构

在充分检查现有项目后，逐步调整为以下结构：

```text
dms-server-api/
├── cmd/
│   └── service/
│       └── main.go
│
├── api/
│   ├── platform/
│   │   └── v1/
│   │       ├── handler/
│   │       ├── request/
│   │       ├── response/
│   │       ├── middleware/
│   │       └── routes.go
│   │
│   ├── merchant/
│   │   └── v1/
│   │       ├── handler/
│   │       ├── request/
│   │       ├── response/
│   │       ├── middleware/
│   │       └── routes.go
│   │
│   ├── device/
│   │   └── v1/
│   │       ├── handler/
│   │       ├── request/
│   │       ├── response/
│   │       ├── middleware/
│   │       └── routes.go
│   │
│   └── openapi/
│       └── v1/
│           ├── handler/
│           ├── request/
│           ├── response/
│           ├── middleware/
│           └── routes.go
│
├── modules/
│   ├── identity/
│   ├── iam/
│   ├── user/
│   ├── system/
│   ├── merchant/
│   ├── shop/
│   ├── device/
│   ├── product/
│   └── order/
│
├── internal/
│   ├── command/
│   ├── http/
│   ├── bootstrap/
│   │   ├── dependencies.go
│   │   └── routes.go
│   ├── auth/
│   ├── middleware/
│   ├── config/
│   ├── db/
│   ├── redis/
│   ├── logger/
│   └── observability/
│
├── configs/
├── migrations/
├── docs/
│   ├── architecture/
│   ├── database/
│   └── api/
│
├── tests/
│   ├── contract/
│   ├── integration/
│   └── security/
│
├── deployments/
├── go.mod
└── README.md
```

目录职责：

| 目录 | 职责 |
|---|---|
| `api/` | 对外 HTTP 接口层 |
| `modules/` | 业务领域模块 |
| `internal/` | 公共基础设施和应用启动能力 |
| `cmd/` | 程序入口 |
| `configs/` | 配置文件 |
| `migrations/` | 数据库迁移 |
| `docs/` | 项目文档 |
| `tests/` | 契约、集成和安全测试 |

## 4. 分层和依赖规范

### 4.1 API 层

负责：

- HTTP 路由注册
- Handler
- Request DTO
- Response DTO
- 参数校验
- HTTP 状态码和错误转换
- API 专属认证和中间件

API 层不能直接编写复杂业务逻辑。

### 4.2 业务模块层

业务模块负责：

- Application Service
- Domain
- Repository
- Model
- 业务规则
- 事务管理
- 数据权限约束

业务模块不依赖 Gin，不依赖某个 API 版本的 Handler 或 DTO。

### 4.3 基础设施层

负责：

- MySQL
- Redis
- Logger
- 配置管理
- Token 基础能力
- 消息队列
- 监控和链路追踪

### 4.4 依赖方向

```text
api/platform/v1 ─────┐
api/merchant/v1 ─────┤
api/device/v1 ───────┼──> modules/*
api/openapi/v1 ──────┘

internal/bootstrap ─────> 依赖组装、路由注册
internal/db ────────────> 数据库基础设施
internal/redis ─────────> Redis 基础设施
```

禁止：

- API 之间互相调用 Handler。
- 业务模块依赖 Gin。
- 业务 Service 依赖 HTTP Request/Response DTO。
- Repository 处理 HTTP 身份认证。
- 将某个 API 的业务逻辑复制到另一个 API 中。

## 5. Platform API 规划

URL 前缀：

`/api/platform/v1`

负责整个 DMS 系统的管理。

### 5.1 认证接口

```text
POST   /api/platform/v1/auth/login
POST   /api/platform/v1/auth/refresh
POST   /api/platform/v1/auth/logout
GET    /api/platform/v1/auth/me
```

### 5.2 平台用户和权限

```text
GET    /api/platform/v1/users
POST   /api/platform/v1/users
GET    /api/platform/v1/users/:id
PUT    /api/platform/v1/users/:id
DELETE /api/platform/v1/users/:id

GET    /api/platform/v1/roles
POST   /api/platform/v1/roles
PUT    /api/platform/v1/roles/:id
DELETE /api/platform/v1/roles/:id

GET    /api/platform/v1/permissions
```

### 5.3 商家管理

```text
GET    /api/platform/v1/merchants
POST   /api/platform/v1/merchants
GET    /api/platform/v1/merchants/:id
PUT    /api/platform/v1/merchants/:id
DELETE /api/platform/v1/merchants/:id
```

### 5.4 门店管理

```text
GET    /api/platform/v1/shops
POST   /api/platform/v1/shops
GET    /api/platform/v1/shops/:id
PUT    /api/platform/v1/shops/:id
DELETE /api/platform/v1/shops/:id
```

### 5.5 设备管理

```text
GET    /api/platform/v1/devices
POST   /api/platform/v1/devices
GET    /api/platform/v1/devices/:id
PUT    /api/platform/v1/devices/:id
DELETE /api/platform/v1/devices/:id

GET    /api/platform/v1/devices/:id/status
GET    /api/platform/v1/devices/:id/logs
GET    /api/platform/v1/devices/:id/commands
POST   /api/platform/v1/devices/:id/commands
POST   /api/platform/v1/devices/:id/credentials/reset
```

其他平台级管理能力根据现有业务逐步接入。

## 6. Merchant API 规划

URL 前缀：

`/api/merchant/v1`

负责商家自己的业务管理。

### 6.1 认证接口

```text
POST   /api/merchant/v1/auth/login
POST   /api/merchant/v1/auth/refresh
POST   /api/merchant/v1/auth/logout
GET    /api/merchant/v1/auth/me

GET    /api/merchant/v1/auth/merchants
POST   /api/merchant/v1/auth/switch-merchant
```

如果用户属于多个商家，允许切换当前商家上下文。

### 6.2 商家管理

```text
GET    /api/merchant/v1/profile
PUT    /api/merchant/v1/profile
```

商户与用户的归属关系统一以 `wm_users.merchant_id` 为准，`/members` 系列接口已移除。

### 6.3 门店管理

```text
GET    /api/merchant/v1/shops
POST   /api/merchant/v1/shops
GET    /api/merchant/v1/shops/:id
PUT    /api/merchant/v1/shops/:id
```

### 6.4 设备管理

```text
GET    /api/merchant/v1/devices
GET    /api/merchant/v1/devices/:id
GET    /api/merchant/v1/devices/:id/status
GET    /api/merchant/v1/devices/:id/logs
GET    /api/merchant/v1/devices/:id/commands
POST   /api/merchant/v1/devices/:id/commands
```

商家只能访问自己所属商家及授权门店的数据。

订单、商品、统计等业务，根据现有业务逐步接入。

## 7. Device API 规划

URL 前缀：

`/api/device/v1`

这是需要重点保护兼容性的 API。

设备可能使用无法升级的旧固件，因此必须保证现有设备协议不被无必要地改变。

### 7.1 认证接口

```text
POST   /api/device/v1/auth/login
POST   /api/device/v1/auth/refresh
POST   /api/device/v1/auth/logout
```

### 7.2 设备通信接口

```text
POST   /api/device/v1/heartbeat
GET    /api/device/v1/config
POST   /api/device/v1/config/ack
POST   /api/device/v1/status
POST   /api/device/v1/events
POST   /api/device/v1/logs
```

### 7.3 实时消息

设备实时消息继续通过 Centrifugo WebSocket 处理。

职责划分：

- HTTP API：设备认证、心跳、配置、状态和业务数据上报。
- Centrifugo：实时消息、远程指令推送。
- 业务模块：生成指令、记录指令状态、处理设备响应。

不要在 HTTP API 中重复实现已有的 WebSocket 指令功能。

如果现有设备协议使用其他 URL、字段或认证方式，必须先盘点并保持兼容，不得为了符合新目录结构而直接更改设备请求协议。

### 7.4 兼容性要求

- 保留旧设备仍在使用的请求字段。
- 不随意修改字段类型。
- 不随意修改响应结构。
- 不改变设备认证语义。
- 不改变现有设备通信流程。
- 对重复上报实现幂等处理。
- 未来新增设备协议时，通过独立版本或兼容适配层实现。

## 8. Open API 规划

URL 前缀：

`/open/v1`

用于第三方系统对接。

### 8.1 OAuth2 认证

```text
POST /open/oauth/token
```

采用 OAuth2 Client Credentials 模式。

第三方应用通过：

- Client ID
- Client Secret
- Grant Type
- Scopes

获取访问 Token。

### 8.2 第三方业务接口

```text
GET  /open/v1/devices
GET  /open/v1/devices/:id
GET  /open/v1/devices/:id/status

POST /open/v1/devices/:id/commands

GET  /open/v1/orders
GET  /open/v1/orders/:id
```

### 8.3 第三方应用管理

应用管理属于 Platform API：

```text
GET    /api/platform/v1/open-apps
POST   /api/platform/v1/open-apps
GET    /api/platform/v1/open-apps/:id
PUT    /api/platform/v1/open-apps/:id
POST   /api/platform/v1/open-apps/:id/rotate-secret
POST   /api/platform/v1/open-apps/:id/disable
```

第三方应用需要支持：

- Scopes 权限控制。
- 商家和门店授权范围。
- IP 白名单。
- 请求限流。
- Secret 安全存储。
- Secret 轮换。
- 调用审计日志。

## 9. 认证与授权体系

四套 API 的认证入口和 Token Audience 必须隔离。

| API | Principal Type | Audience |
|---|---|---|
| Platform | user | platform-api |
| Merchant | user | merchant-api |
| Device | device | device-api |
| Open API | application | open-api |

### 9.1 平台与商家用户

平台和商家可以共享底层用户身份体系，但必须独立处理：

- 登录入口
- Token Audience
- 权限体系
- 数据访问范围

平台 Token 不允许直接访问 Merchant API。

Merchant Token 不允许直接访问 Platform API。

### 9.2 设备身份

设备使用独立身份体系。

不能使用平台用户或商家用户 Token 认证设备。

设备认证需要结合设备凭证、设备状态和设备授权关系。

### 9.3 第三方应用身份

使用 Client ID / Client Secret。

Token 应包含必要的：

- application_id
- audience
- scopes
- 授权数据范围
- 过期时间

### 9.4 Principal 结构建议

```go
type Principal struct {
    ID          string
    Type        string
    Audience    string
    MerchantID  string
    ShopIDs     []string
    Permissions []string
    Scopes      []string
}
```

实际实现应根据项目现有身份模型确定字段类型，避免不必要的重复模型。

## 10. RBAC 与数据权限

系统采用 RBAC + 数据范围控制。

建议支持：

| 数据范围 | 含义 |
|---|---|
| ALL | 全部数据 |
| MERCHANT | 当前商家 |
| SHOP | 指定门店 |
| SELF | 当前用户自己的数据 |
| CUSTOM | 自定义授权范围 |

数据权限必须在业务查询路径中生效。

不能只在 Handler 层过滤数据。

例如：

```text
Merchant A 请求 Device ID
    ↓
身份认证
    ↓
权限检查
    ↓
验证设备是否属于 Merchant A
    ↓
查询设备
    ↓
返回结果
```

禁止通过修改 URL 中的 ID 越权访问其他商家的资源。

如果授权范围为空，应返回空结果或拒绝访问，不能因为没有授权范围而跳过租户过滤。

## 11. 路由注册和依赖注入

所有 API 由统一 Bootstrap 负责装配。

建议结构：

```text
internal/bootstrap/
├── dependencies.go
└── routes.go
```

### 11.1 依赖注入

使用手动依赖注入。

由 Bootstrap 创建：

- DB
- Redis
- Logger
- Repository
- Service
- Handler
- Router

不要为了本项目引入不必要的 DI 框架。

### 11.2 路由注册

每套 API 提供独立的 RegisterRoutes 方法。

示意：

```go
platformv1.RegisterRoutes(router, platformDeps)
merchantv1.RegisterRoutes(router, merchantDeps)
devicev1.RegisterRoutes(router, deviceDeps)
openapiv1.RegisterRoutes(router, openAPIDeps)
```

上述为接口设计示例，实际参数应根据现有项目依赖结构确定。

路由注册时使用各自的 URL 前缀：

```text
/api/platform/v1
/api/merchant/v1
/api/device/v1
/open/v1
```

认证中间件应按 API 类型独立配置。

## 12. 启动模式

当前默认一个服务实例运行全部 API：

```bash
./dms-server-api serve
```

未来预留以下模式：

```bash
./dms-server-api serve --mode=all
./dms-server-api serve --mode=backend
./dms-server-api serve --mode=platform
./dms-server-api serve --mode=merchant
./dms-server-api serve --mode=device
./dms-server-api serve --mode=openapi
```

模式定义：

| 模式 | 启动 API |
|---|---|
| all | 全部 API |
| backend | Platform + Merchant |
| platform | Platform |
| merchant | Merchant |
| device | Device |
| openapi | Open API |

当前阶段：

- 默认实现 all。
- 其他模式可以预留配置和接口。
- 不要求立即完成独立部署。
- 所有模式共用同一套业务模块。
- 不允许因独立运行模式而复制业务代码。

## 13. 数据库规划

首先检查现有数据库表结构。

不要在没有检查的情况下创建重复的用户、商家、门店、设备和权限表。

建议重点检查以下领域：

### 13.1 用户与身份

```text
sys_users
sys_user_sessions
```

### 13.2 商家与门店

```text
sys_merchants
sys_shops
sys_shop_members
```

商户与用户的归属统一由 `wm_users.merchant_id`（配合 `wm_merchant.user_id` 指向店主）表达，
不再设计 `sys_merchant_members`。

### 13.3 权限

```text
sys_roles
sys_permissions
sys_user_roles
sys_role_permissions
sys_role_scopes
```

### 13.4 设备身份

```text
device_credentials
device_sessions
```

### 13.5 第三方应用

```text
open_api_apps
open_api_credentials
open_api_scopes
open_api_ip_rules
open_api_logs
```

这些是逻辑规划名称，不代表必须新建同名表。

Trae 必须先对照现有数据库，输出：

- 已存在的表。
- 可以复用的表。
- 缺失的表。
- 需要调整的字段。
- 可能影响旧业务的数据库变更。

数据库变更采用 Expand-Contract 方式，优先保持向后兼容，并制定迁移和恢复策略。

## 14. API 规范

所有 API 遵循统一约定，但四套 API 可以有自己的 DTO 和业务兼容策略。

### 14.1 Request 和 Response

- Request DTO 不直接使用 GORM Model。
- Response DTO 不直接暴露数据库 Model。
- 参数校验统一。
- 错误响应结构统一基础格式。
- 分页参数和分页响应尽可能统一。
- 时间统一使用明确的时区和格式约定。

### 14.2 错误处理

建议使用统一错误码体系。

错误码至少区分：

- 参数错误
- 未认证
- 无权限
- 资源不存在
- 业务冲突
- 限流
- 服务内部错误

不要将数据库错误、堆栈和内部敏感信息直接返回给客户端。

### 14.3 版本升级原则

每套 API 独立升级。

例如：

```text
/api/platform/v1/
/api/platform/v2/

/api/merchant/v1/
/api/merchant/v2/

/api/device/v1/

/open/v1/
```

只有确实存在不兼容变更时才创建新版本。

普通新增可选字段、向后兼容的接口扩展，不应机械地创建新版本。

旧版本需要有明确的维护和下线策略。Device API 应优先考虑长期兼容。

## 15. 安全要求

必须实现：

1. Token Audience 校验。
2. 商家数据隔离。
3. 门店数据范围控制。
4. 设备身份隔离。
5. 第三方 Scope 校验。
6. 登录和接口限流。
7. 敏感操作审计。
8. 密码和 Secret 安全存储。
9. 生产环境 CORS 白名单。
10. 防止 URL ID 越权访问。

生产环境禁止使用 `Access-Control-Allow-Origin: *` 配合 credentials。

不同 API 应支持不同的认证和限流策略。

## 16. 测试要求

测试目录：

```text
tests/
├── contract/
│   ├── platform/
│   ├── merchant/
│   ├── device/
│   └── openapi/
│
├── integration/
│   ├── platform/
│   ├── merchant/
│   ├── device/
│   └── openapi/
│
└── security/
```

必须验证：

### API 隔离

- Merchant DTO 变化不影响 Device API。
- Platform 权限变化不影响 Device 认证。
- 不同 API 的 Token Audience 不能混用。
- 不同 API 的版本可以独立注册和维护。

### 数据权限

- 商家 A 不能读取商家 B 的设备。
- 商家不能越权读取其他门店的数据。
- 第三方应用不能访问未授权 Scope。
- URL ID 越权访问必须被阻止。

### 设备兼容

- 旧设备请求保持兼容。
- 旧设备认证流程不发生意外变化。
- 重复上报可以幂等处理。
- 设备凭证禁用后不能继续认证。

### 基础能力

- 路由正确注册。
- 统一错误处理正常。
- 数据库事务正常。
- Redis 故障有合理处理。
- 服务能够正常关闭。

## 17. Trae 分阶段实施计划

必须按阶段实施，不要一次性重构整个项目。

### Phase 1：现状审查

先阅读整个项目。

输出：

1. 当前项目目录结构。
2. 当前所有 HTTP 路由清单。
3. 当前 Handler、Service、Repository 对应关系。
4. 当前数据库表结构及其业务归属。
5. 当前认证与授权实现。
6. 当前设备 API 协议和兼容风险。
7. 现有业务模块与目标模块的映射。
8. 需要迁移的文件清单。
9. 需要新增或调整的文件清单。
10. 分阶段实施计划。

**Phase 1 只审查和输出报告，不进行大规模代码修改。**

完成后等待人工确认。

### Phase 2：基础架构调整

目标：

- 创建根目录 `api/`。
- 建立四套 API 的版本目录。
- 调整 Bootstrap 和路由注册。
- 整理依赖注入。
- 保证默认服务仍能正常启动。
- 不修改现有业务行为。

完成后执行编译和现有测试。

### Phase 3：Platform API 迁移

- 迁移平台端 Handler。
- 整理 Request 和 Response DTO。
- 独立平台认证和权限中间件。
- 注册 `/api/platform/v1` 路由。
- 保持现有业务功能。

### Phase 4：Merchant API 迁移

- 迁移商家端 Handler。
- 建立独立商家认证。
- 实现商家上下文和数据权限。
- 注册 `/api/merchant/v1` 路由。
- 验证商家数据隔离。

### Phase 5：Device API 迁移

优先级最高的是兼容性。

- 迁移现有设备接口。
- 保持设备请求和响应协议。
- 保持现有认证行为。
- 注册 `/api/device/v1` 路由。
- 验证旧设备协议。
- 不重复实现 Centrifugo 实时消息功能。

### Phase 6：Open API

- 实现第三方应用身份。
- 实现 OAuth2 Client Credentials。
- 实现 Scope。
- 实现数据范围。
- 实现 Secret 轮换和 IP 白名单。
- 注册 `/open/v1` 路由。

### Phase 7：独立启动模式与最终测试

- 完成 all 模式。
- 预留或实现其他启动模式。
- 执行完整测试。
- 检查跨 API 依赖。
- 检查数据权限。
- 检查设备兼容性。
- 更新项目文档。

## 18. 硬性约束

以下要求不得违反：

1. 保持一个 Go Module。
2. 默认一个服务实例运行四套 API。
3. 四套 API 独立版本管理。
4. URL 必须采用：
   - `/api/platform/v1`
   - `/api/merchant/v1`
   - `/api/device/v1`
   - `/open/v1`
5. API 源码统一放在根目录 `api/`。
6. 业务领域代码统一放在 `modules/`。
7. API 之间不能互相依赖 Handler。
8. 业务 Service 不能依赖 Gin。
9. 不重复实现相同业务逻辑。
10. 不擅自改变旧设备协议。
11. 不在未检查数据库的情况下创建重复表。
12. 不为了架构整洁而大规模破坏现有可用功能。
13. 不在 Phase 1 未确认时直接执行大规模迁移。

## 19. 最终验收标准

完成后必须满足：

- [ ] 项目能够正常编译。
- [ ] 默认启动能够运行四套 API。
- [ ] 四套 API 具有独立的源码目录。
- [ ] 四套 API 具有独立的认证策略。
- [ ] 四套 API 可以独立管理版本。
- [ ] Platform API 使用 `/api/platform/v1`。
- [ ] Merchant API 使用 `/api/merchant/v1`。
- [ ] Device API 使用 `/api/device/v1`。
- [ ] Open API 使用 `/open/v1`。
- [ ] 商家数据权限隔离有效。
- [ ] Token Audience 隔离有效。
- [ ] 旧设备协议保持兼容。
- [ ] Centrifugo 实时通信功能不受影响。
- [ ] 没有不必要的业务代码重复。
- [ ] 现有功能回归测试通过。
- [ ] 项目架构文档已更新。

## 20. 给 Trae 的执行要求

请先完整阅读项目代码和本开发规范。

第一步只执行 Phase 1。

不要直接开始大规模修改代码。

请结合当前仓库实际情况，识别现有目录、路由、认证、数据库和业务模块，输出一份详细的《项目现状审查与架构迁移报告》。

报告必须明确：

- 哪些代码可以直接复用。
- 哪些代码需要迁移。
- 哪些代码需要重构。
- 哪些代码暂时不应修改。
- 每个阶段涉及哪些文件。
- 每个阶段如何验证没有破坏现有功能。
- 旧设备协议有哪些兼容风险。

如果实际项目与本文档存在差异，先列出差异和建议，不要擅自改变已经确定的架构决策。

完成 Phase 1 后等待确认，再开始 Phase 2。