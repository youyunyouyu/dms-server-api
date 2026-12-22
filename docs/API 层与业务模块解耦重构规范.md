# dms-server-api API 层与业务模块解耦重构规范

## 1. 重构目标

当前项目采用模块化架构，但 `modules` 中的 Handler 混合了平台管理端、商家管理端、设备端、开放 API 四端的接口代码，导致：

- 不同 API 端的接口混杂，代码定位困难。
- Handler 与业务模块耦合。
- API 请求、响应结构与业务逻辑边界不清晰。
- 后续增加 API 端或调整接口时，维护成本较高。

本次重构目标：

1. 将所有 HTTP Handler 从 `modules` 迁移至根目录 `api`。
2. 按 API 端划分目录。
3. 每个 API 端内部再按业务模块划分。
4. `modules` 只保留业务逻辑，不再存放 HTTP Handler。
5. 保持现有业务逻辑、API 路径、请求参数、响应格式和权限行为不变。

## 2. 目标目录结构

```text
dms-server-api/
├── api/
│   ├── platform/                  # 平台管理端
│   │   ├── v1/
│   │   │   ├── device/
│   │   │   │   ├── handler.go
│   │   │   │   ├── request.go
│   │   │   │   ├── response.go
│   │   │   │   └── routes.go
│   │   │   ├── merchant/
│   │   │   ├── shop/
│   │   │   ├── user/
│   │   │   └── system/
│   │   └── router.go
│   │
│   ├── merchant/                  # 商家管理端
│   │   ├── v1/
│   │   │   ├── device/
│   │   │   ├── shop/
│   │   │   ├── user/
│   │   │   └── ...
│   │   └── router.go
│   │
│   ├── device/                    # 设备端
│   │   ├── v1/
│   │   │   ├── auth/
│   │   │   ├── device/
│   │   │   ├── deviceauth/
│   │   │   ├── deviceidentity/
│   │   │   └── ...
│   │   └── router.go
│   │
│   └── openapi/                   # 开放 API
│       ├── v1/
│       │   ├── device/
│       │   ├── merchant/
│       │   └── ...
│       └── router.go
│
├── modules/                       # 业务模块
│   ├── device/
│   │   ├── service/
│   │   ├── repository/
│   │   ├── model/
│   │   └── ...
│   │
│   ├── deviceauth/
│   ├── devicecomm/
│   ├── deviceidentity/
│   ├── identity/
│   ├── merchant/
│   ├── openauth/
│   ├── shop/
│   ├── system/
│   └── user/
│
├── internal/
├── pkg/
├── cmd/
├── configs/
├── migrations/
└── docs/
```

说明：

- `api/{端}/v1/{业务模块}`：负责 HTTP API 接入。
- `modules/{业务模块}`：负责具体业务能力。
- 目录仅作为目标结构示例，实际目录根据现有接口和业务模块调整。
- 不需要强制每个 API 端都创建所有业务模块目录，只创建实际存在接口的目录。

## 3. API 层职责

API 层负责所有与 HTTP 协议相关的工作。

每个 API 业务目录可以包含：

| 文件 | 职责 |
|---|---|
| handler.go | HTTP 请求处理、调用 Service |
| request.go | HTTP 请求参数结构 |
| response.go | HTTP 响应结构 |
| routes.go | 当前业务模块的路由注册 |

具体职责：

### Handler

- 接收 HTTP 请求。
- 解析请求参数。
- 执行请求参数校验。
- 获取当前请求的身份和上下文信息。
- 调用对应业务 Service。
- 转换业务结果为 API 响应。
- 返回统一响应格式。

Handler 不允许直接编写复杂业务逻辑。

### Request / Response

HTTP 专用的 Request、Response 结构统一放在 API 层。

不同 API 端可以有不同的请求和响应结构，即使操作的是同一个业务对象，也不要求强制共用 DTO。

### Routes

每个业务模块负责注册自身路由。

每个 API 端提供统一的路由注册入口，由主路由统一挂载。

## 4. Modules 层职责

`modules` 是独立于 HTTP API 的业务层。

允许保留：

- Service：业务逻辑。
- Repository：数据访问抽象及实现（按现有架构组织）。
- Model / Entity：业务实体和领域模型。
- 业务 DTO：模块之间传递的业务数据对象。
- 业务校验规则。
- 业务事件及业务相关组件。

禁止保留：

- HTTP Handler。
- Gin Context。
- HTTP Request / Response。
- HTTP 路由注册。
- API 端专属的请求和响应结构。
- HTTP 状态码及 HTTP 协议处理逻辑。

特别说明：

如果现有 `modules/dto` 中的 DTO 是 HTTP 请求或响应专用结构，应迁移到对应 API 端。

如果 DTO 是业务层内部使用，或者跨模块传递的数据对象，则可以继续保留。

## 5. 依赖关系

必须遵循以下依赖方向：

```text
                 API Layer
                    |
       +------------+------------+
       |            |            |
    Platform     Merchant      Device      OpenAPI
       |            |            |           |
       +------------+------------+-----------+
                    |
                 Modules
                    |
              Repository
                    |
                 Database
```

核心规则：

1. API 可以依赖 Modules。
2. Modules 不允许依赖 API。
3. Modules 不允许导入 Gin Context。
4. Modules 不允许直接处理 HTTP Request / Response。
5. Handler 不允许直接操作数据库。
6. 不同 API 端的 Handler 不允许相互调用。
7. 多端共享业务能力必须通过 Service 实现。
8. 不允许为了区分 API 端，在 Modules 中复制相同的业务逻辑。

## 6. API 端与 URL 规范

继续遵循已经确定的 URL 规范：

| API 端 | URL 前缀 |
|---|---|
| 平台管理端 | `/platform/v1/` |
| 商家管理端 | `/merchant/v1/` |
| 设备端 | `/device/v1/` |
| 开放 API | `/openapi/v1/` |

示例：

```text
GET  /platform/v1/device/list
GET  /merchant/v1/device/list
POST /device/v1/auth/login
GET  /openapi/v1/device/detail
```

本次只调整代码目录，不重新设计 API URL。

## 7. 路由注册规范

每个 API 端提供统一的路由注册入口。

例如：

```go
// api/platform/router.go

func RegisterRoutes(
    router *gin.RouterGroup,
    deps *Dependencies,
) {
    v1 := router.Group("/v1")

    device.RegisterRoutes(v1, deps)
    merchant.RegisterRoutes(v1, deps)
    shop.RegisterRoutes(v1, deps)
    user.RegisterRoutes(v1, deps)
}
```

业务模块路由：

```go
// api/platform/v1/device/routes.go

func RegisterRoutes(
    router *gin.RouterGroup,
    deps *Dependencies,
) {
    handler := NewHandler(deps.DeviceService)

    group := router.Group("/device")

    group.GET("/list", handler.List)
    group.GET("/detail", handler.Detail)
}
```

以上为结构示例，实际函数签名应与现有依赖注入方式保持一致。

四个 API 端分别注册，不能混用路由组。

## 8. 权限和认证

本次重构不改变现有认证授权机制。

必须保证：

- 平台管理端继续使用平台身份认证及平台 RBAC。
- 商家管理端继续使用商家身份认证及商家 RBAC。
- 设备端继续使用设备身份认证。
- 开放 API 继续使用现有开放 API 认证和授权机制。

不同端的中间件在各自 API 路由注册时挂载。

不能因为目录调整而导致认证中间件遗漏、重复执行或权限范围扩大。

## 9. 重构执行步骤

请按照以下顺序执行。

### 第一阶段：现状盘点

1. 扫描所有 `modules` 目录。
2. 找出所有 Handler、Request、Response、Routes。
3. 确认每个 Handler 属于哪个 API 端。
4. 确认每个 Handler 对应哪个业务模块。
5. 检查现有路由注册关系。
6. 检查 Service 依赖和依赖注入关系。
7. 输出迁移清单。

无法确定所属 API 端的接口，先标记出来，不允许自行猜测。

### 第二阶段：创建 API 目录

根据实际接口创建：

```text
api/
├── platform/
├── merchant/
├── device/
└── openapi/
```

每个 API 端内部按照 `v1/业务模块` 组织。

### 第三阶段：迁移 Handler

1. 将 Handler 迁移到对应 API 目录。
2. 将 HTTP Request / Response 结构迁移到 API 层。
3. 将对应路由迁移到业务模块的 `routes.go`。
4. 修改所有 import 路径。
5. 保持 Handler 对应的 Service 调用关系。
6. 如果原 Handler 中存在业务逻辑，将其合理迁移到 Modules Service。
7. 不允许在迁移过程中复制业务逻辑。

### 第四阶段：调整 Modules

清理 Modules 中不属于业务层的代码：

- 删除已经迁移的 HTTP Handler。
- 删除已经迁移的 HTTP Request / Response。
- 删除旧路由注册代码。
- 保留业务 Service。
- 保留 Repository。
- 保留业务 Model / Entity。
- 保留真正属于业务层的 DTO。

确保 Modules 不再依赖 API。

### 第五阶段：调整路由和依赖注入

1. 更新四端路由注册入口。
2. 更新主路由挂载关系。
3. 更新依赖注入。
4. 保证 Service 实例可以被多个 API 端共享。
5. 保证原有中间件和权限配置不变。

### 第六阶段：验证

执行：

```bash
gofmt -w .
go test ./...
go vet ./...
go build ./...
```

另外检查：

- 所有原有 API 路径是否保留。
- HTTP Method 是否一致。
- 请求参数是否一致。
- 响应 JSON 结构是否一致。
- HTTP 状态码是否一致。
- 认证和授权是否正常。
- 四端路由是否正确挂载。
- Modules 是否还存在 Handler。
- Modules 是否还依赖 Gin 或 API 包。

## 10. 严格禁止事项

本次属于架构目录重构，不是业务重写。

禁止：

1. 修改数据库表结构。
2. 修改 API URL。
3. 修改 API 请求字段。
4. 修改 API 响应结构。
5. 修改业务逻辑。
6. 修改认证和授权规则。
7. 修改业务 Service 的功能和语义。
8. 删除现有接口。
9. 引入新的架构框架。
10. 为了目录统一而大规模重写无关代码。

如果发现现有代码存在问题，先记录到重构报告，不要擅自扩大本次重构范围。

## 11. 最终交付要求

完成后输出重构报告，至少包含：

1. 原目录结构与新目录结构对比。
2. 所有 Handler 迁移清单。
3. 每个 Handler 原位置和新位置。
4. 无法确定 API 归属的代码清单。
5. Modules 清理结果。
6. 路由注册变更情况。
7. 依赖注入变更情况。
8. 编译和测试结果。
9. 尚未解决的问题。

最终验收标准：

- 所有 HTTP Handler 全部位于 `api`。
- API 按四端隔离。
- 每个 API 端内部按业务模块组织。
- Modules 不再保存 HTTP 接入层代码。
- 多端共享业务逻辑通过 Service 实现。
- 原有接口行为保持兼容。
- 项目能够正常编译和运行。

**请先完成现状盘点并输出迁移计划，再执行重构。不要未经分析直接批量移动文件。**