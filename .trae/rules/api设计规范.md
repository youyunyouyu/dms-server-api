---
alwaysApply: false
description: 编写或修改 api、接口、Handler、路由、URL、统一响应、Swagger 注释、新建资源模块
---

## 适用范围

- 强制适用：`api/{端}/v1/` 下**新建或本次改造**的接口。
- 存量模块（仍使用 `pkg/response`、201/created 的接口）不做一次性整改；
  改动这些模块时，顺带把被改动的接口迁移到本规范。
- 分层边界：**api 层目录跟随 URL**（kebab-case + 复数），
  **modules 层业务模块用单数、无连字符**（`user`、`deviceidentity`），不跟 URL 改名。

### API 目录命名规范：

| 对象 | 规则 | 示例 |
|---|---|---|
| URL 资源段 | kebab-case、保留复数、不去连字符、不转单数 | `/device-activation-codes` |
| api 资源目录 | 必须与 URL 资源段完全一致 | `api/platform/v1/device-activation-codes/` |
| Go package | 合法小写标识符，可与目录名不同 | package `deviceactivationcodes` |
| modules 业务模块 | 单数、无连字符，与 URL 无关 | `modules/user`、`modules/deviceidentity` |
| 接口索引 | 文件路径必须保留真实目录名（`cmd/api-index` 依赖） | `api/platform/v1/users/handler.go` |

例外：CRUD 资源统一用复数；功能入口用单数或不可数名词。

### API 接口返回规范：

- 成功：HTTP 200，`Code` 200，`Message` success，`Data` 返回数据。
- 失败：HTTP 状态码，`Code` 错误码，`Message` 错误信息，`Data` 为空。
- 统一通过 `pkg/ginx` 的 `Success` / `FailWith` / `Fail` 输出；
  创建接口同样返回 200（Swagger 同步写 `@Success 200`），禁止 201 / created。
- Handler 内禁止直接调用 `c.JSON(...)`，也禁止直接调用 `pkg/response`。

### API 接入层目录与文件职责：

参考实现：`api/platform/v1/users`。

1. 目录为 `api/{端}/v1/{资源}/`，端取值：platform / merchant / device / openapi / callback。
2. 文件职责：
   - `handler.go`：包注释（用途 + URL 前缀 + 设计要点）+ Handler + New + 全部 HTTP 方法
   - `errors.go`：`respond` + `mapError`，错误映射的唯一位置
   - `routes.go`：`RegisterRoutes(parent *gin.RouterGroup, deps...)`
   - `handler_test.go`：白盒测试
3. api 层不定义 Model / DTO，统一引用 `modules/{域}/model`；不写业务判断。
4. 认证、租户等中间件由父级 group 挂载，资源模块内不挂中间件。
5. 拆文件按关注点拆（如 `devices` 的 `credential.go`），不按行数拆。

### Handler 编写规范：

1. 签名固定为 `func (h *Handler) Xxx(c *gin.Context)`，首行 `ctx := ginx.Wrap(c)`。
2. 解析参数：JSON 用 `ctx.DecodeJSON(&req)`；分页用 `ctx.Pagination(defaultPage, defaultSize)`；
   路径参数用 `ctx.Param("id")`。禁止手写 `strconv.Atoi` 解析分页。
3. 调用 Service 必须传 `ctx.Request.Context()`；ID 原样传给 `XxxByIDStr`，解析与校验在 Service。
4. 出参统一走 `h.respond(ctx, data, err)`；无返回数据用 `h.respond(ctx, nil, err)`。
5. 路由注册必须使用方法值（如 `g.GET("/:id", h.Get)`），禁止包一层闭包——
   `cmd/api-index` 依赖运行时 Handler 符号定位源码。
6. 依赖 nil 安全：`routes.go` 中 db 为 nil 时不 panic，由 Service 返回
   `ErrServiceUnavailable`，Handler 映射为 503（测试规范第 3 条覆盖此行为）。

### Swagger 注释规范：

1. 每个方法必须有 `@Summary`、`@Description`、`@Tags`、`@Produce`、
   `@Success`、`@Failure`、`@Router`（有请求体时加 `@Accept`、`@Param`）。
2. `@Tags` 使用单数小写领域名；`@Router` 写完整路径（含 group 前缀）。
3. 响应类型统一写 `ginx.Response`，带数据时写 `ginx.Response{data=model.Xxx}`。
4. 创建接口写 `@Success 200`。

### 测试规范：

1. Handler 测试与 handler 同 package，文件名 `handler_test.go`；建议与 handler 同步新增。
2. 用统一 `setupHandlerTest`（`gin.TestMode` + `gin.New()`），返回 engine 与 handler。
3. 用 nil 依赖触发 `ErrServiceUnavailable`，断言 HTTP 503 与统一响应结构。
4. `pkg/ginx` 等公共封装的分支逻辑，在本包内用表驱动测试覆盖。

### 提交前自检：

1. 目录名与 URL 资源段完全一致。
2. 改动范围内没有 `c.JSON(`、`response.OK/Error/Fail(`、201/created。
3. `go build ./...` 与涉及包的 `go test` 通过，Swagger 注释与实现一致。
