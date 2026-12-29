# 封装 ginx.Context 并统一 users 模块响应格式

## Summary

新增 `pkg/ginx` 包，在 `*gin.Context` 之上封装一层 `ginx.Context`，让 Handler 通过
`ctx.Success(...)` / `ctx.Error(...)` / `ctx.Fail(...)` 输出符合
[api设计规范.md](file:///e:/code/youyun/dms-server-api/.trae/rules/api设计规范.md#L21-L30) 的响应：

- 成功：`Code=200`、`Message="success"`、`Data=返回数据`
- 失败：`Code=错误码`、`Message=错误信息`、`Data` 为空

本次范围仅限 `api/platform/v1/users` 模块（用户已确认），`*gin.Context` 签名保持不变，
在函数内 `ginx.Wrap(c)` 后使用（用户已确认）。创建接口严格按规范改为 HTTP 200 + code 200 + success，
不再返回 201/created（用户已确认）。

## Current State Analysis

- 统一响应入口：[response.go](file:///e:/code/youyun/dms-server-api/pkg/response/response.go)
  - `OK`：200 + `Message: "ok"`（与规范要求的 `success` 不一致）
  - `Error`：指定 HTTP 状态码 + 业务码 + 错误信息，不写 `Data`
  - `Fail`：500，不写 `Data`
- 目标 Handler：[handler.go](file:///e:/code/youyun/dms-server-api/api/platform/v1/users/handler.go)
  - `Create`（L44-62）手写 `c.JSON(http.StatusCreated, ...)`，`Message: "created"`，`Code: 201`
  - `Get/List/Update/Delete` 直接调用 `response.OK`（message 为 `"ok"`）
  - `mapError`（L166-182）接收 `*gin.Context`，内部调用 `response.Error` / `response.Fail`
  - Swagger 注释 `@Success 201`（L40）
- 调用面约束：
  - [routes.go](file:///e:/code/youyun/dms-server-api/api/platform/v1/users/routes.go) 直接注册 `h.Create` 等方法值，
    `*gin.Context` 签名不变 → 无需改动
  - [handler_test.go](file:///e:/code/youyun/dms-server-api/api/platform/v1/users/handler_test.go) 只断言 503，签名不变 → 无需改动
  - [cmd/api-index/locate.go](file:///e:/code/youyun/dms-server-api/cmd/api-index/locate.go#L83-L93) 依赖 gin 运行时 Handler 符号定位源码，
    签名不变 → 接口索引不受影响
- 受影响的既有断言：[server_test.go](file:///e:/code/youyun/dms-server-api/internal/http/server_test.go#L64-L66) 断言 `message == "ok"`

## Proposed Changes

### 1. 新增 `pkg/ginx/context.go`

新建文件，内容如下：

```go
// Package ginx 在 gin.Context 之上封装一层，统一 API 响应格式。
//
// 设计要点：
//   - 内嵌 *gin.Context，Param / Query / BindJSON 等原生能力保持不变。
//   - 成功：HTTP 200 + code 200 + message "success" + data。
//   - 失败：只返回 code 与 message，Data 为 nil 时由 omitempty 省略。
package ginx

import (
	"github.com/gin-gonic/gin"

	"dms-server-api/pkg/response"
)

// Context 是 *gin.Context 的薄封装，供 Handler 统一输出响应。
type Context struct {
	*gin.Context
}

// Wrap 将 *gin.Context 包装为 *Context。
func Wrap(c *gin.Context) *Context {
	return &Context{Context: c}
}

// Success 输出成功响应（HTTP 200 / code 200 / message "success"）。
func (c *Context) Success(data any) {
	response.OK(c.Context, data)
}

// Error 输出失败响应：HTTP 状态码、业务错误码、错误信息。
func (c *Context) Error(httpStatus, code int, msg string) {
	response.Error(c.Context, httpStatus, code, msg)
}

// Fail 输出 500 失败响应，用于未识别的错误。
func (c *Context) Fail(err error) {
	response.Fail(c.Context, err)
}
```

不额外提供 `BindJSON` 等包装：内嵌已保留原生能力，避免无谓抽象。

### 2. 修改 `pkg/response/response.go`

- `OK` 的 `Message` 由 `"ok"` 改为 `"success"`（规范要求，且让 `ginx.Success` 复用同一实现，避免两套响应写出逻辑）。
- 同步更新 `OK` 的注释说明。

这是全项目唯一的行为变化：所有成功响应的 `message` 文本由 `ok` 变为 `success`，`code`/HTTP 状态码不变。

### 3. 修改 `internal/http/server_test.go`

- L64-66：期望值由 `"ok"` 改为 `"success"`，错误文案同步调整。

### 4. 修改 `api/platform/v1/users/handler.go`

- import 增加 `dms-server-api/pkg/ginx`；`response` 仅保留 Swagger 注释引用时，仍需要保留（注释不参与编译，可移除 import；实际代码全部改走 ginx）。
- `Create` 重写为：

```go
func (h *Handler) Create(c *gin.Context) {
	ctx := ginx.Wrap(c)

	var req model.CreateUserRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.Error(http.StatusBadRequest, http.StatusBadRequest, err.Error())
		return
	}

	user, err := h.svc.CreateUser(ctx.Request.Context(), req)
	if err != nil {
		h.mapError(ctx, err)
		return
	}

	ctx.Success(user)
}
```

- Swagger 注释：`@Success 201` 改为 `@Success 200`（Create）。
- `Get/List/Update/Delete`：函数首行加 `ctx := ginx.Wrap(c)`，`response.OK(c, x)` 改为 `ctx.Success(x)`，
  参数解析使用 `ctx.Param` / `ctx.Query`（等价于原 `c.*`）。
- `mapError` 签名改为 `func (h *Handler) mapError(c *ginx.Context, err error)`，函数体把
  `response.Error` / `response.Fail` 改为 `c.Error` / `c.Fail`。
- 移除不再使用的 `response` import（源码中不再直接调用；Swagger 注释不参与编译）。
- 保留 `net/http`（仍使用状态码常量）。

### 5. 新增 `pkg/ginx/context_test.go`

小测试验证封装层的输出格式（符合「新增非简单逻辑需自检」）：

- `TestSuccess`：`Success(map[string]any{"id": 1})` → HTTP 200，body `{"code":200,"message":"success","data":{"id":1}}`
- `TestError`：`Error(400, 400, "bad")` → HTTP 400，body `code=400`、`message="bad"`、`data` 字段缺省

## Assumptions & Decisions

1. **范围**：只改造 `api/platform/v1/users`；其它端模块、中间件、`cmd/api-index`、`.trae/scripts/generate_module.py` 均不动。
2. **接入方式**：Handler 保留 `*gin.Context` 签名，函数内 `ginx.Wrap(c)`，避免破坏路由注册、测试与接口索引。
3. **创建返回**：严格按规范，Create 返回 HTTP 200 + code 200 + message `success`，不再使用 201/created。
4. **response.OK 文案全局改为 success**：规范是项目级约束，且 `ginx.Success` 直接复用它可保持单一实现；
   副作用为其它模块成功响应 message 文本变化（code 与 HTTP 状态码不变）。`server_test.go` 同步更新。
5. **失败响应 Data**：`response.Response.Data` 带 `omitempty`，失败时字段被省略，视为满足「Data 为空」；
   不为此去掉 `omitempty`（会产生全项目响应体变化）。
6. **成功 data 为 nil**（如 Delete）：`Data` 被省略，响应体为 `{"code":200,"message":"success"}`。

## Verification

1. `gofmt -l pkg/ginx api/platform/v1/users internal/http pkg/response`（应无输出）
2. `go build ./...`
3. `go test ./pkg/ginx/... ./api/platform/v1/users/... ./internal/http/...`
4. `go vet ./pkg/ginx/... ./api/platform/v1/users/...`
5. 人工确认 [handler.go](file:///e:/code/youyun/dms-server-api/api/platform/v1/users/handler.go) 中不再出现 `c.JSON(` 与 `response.OK(`，
   Create 的 Swagger 注释为 `@Success 200`。
