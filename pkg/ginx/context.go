// Package ginx 在 gin.Context 之上封装一层，统一 API 响应格式。
//
// 设计要点：
//   - 内嵌 *gin.Context，Param / Query 等原生能力保持不变。
//   - 成功：HTTP 200 + code 200 + message "success" + data。
//   - 失败：只返回 code 与 message，Data 为 nil 时由 omitempty 省略。
package ginx

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"dms-server-api/pkg/response"
)

// Context 是 *gin.Context 的薄封装，供 Handler 统一输出响应。
type Context struct {
	*gin.Context
}

// Response 是统一响应结构的别名，供 Swagger 注释引用。
type Response = response.Response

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

// FailWith 输出失败响应，业务 code 默认等于 HTTP 状态码。
func (c *Context) FailWith(httpStatus int, msg string) {
	c.Error(httpStatus, httpStatus, msg)
}

// DecodeJSON 解析 JSON 请求体；失败时直接输出 400 并返回 false（与 gin 原生返回 error 不同）。
func (c *Context) DecodeJSON(req any) bool {
	if err := c.ShouldBindJSON(req); err != nil {
		c.Error(http.StatusBadRequest, http.StatusBadRequest, err.Error())
		return false
	}
	return true
}

// Pagination 解析 page / size 查询参数，缺失或非法时使用默认值。
func (c *Context) Pagination(defaultPage, defaultSize int) (page, size int) {
	page, size = defaultPage, defaultSize
	if v := c.Query("page"); v != "" {
		if p, err := strconv.Atoi(v); err == nil {
			page = p
		}
	}
	if v := c.Query("size"); v != "" {
		if s, err := strconv.Atoi(v); err == nil {
			size = s
		}
	}
	return page, size
}
