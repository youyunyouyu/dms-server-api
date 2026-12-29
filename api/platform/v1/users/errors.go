package users

import (
	"errors"
	"net/http"

	"dms-server-api/modules/user/service"
	"dms-server-api/pkg/ginx"
)

// respond 统一处理 Service 调用结果：出错走 mapError，成功输出 data。
func (h *Handler) respond(ctx *ginx.Context, data any, err error) {
	if err != nil {
		h.mapError(ctx, err)
		return
	}
	ctx.Success(data)
}

// mapError 将 Service 层的哨兵错误映射为 HTTP 状态码 + 统一响应。
// 未识别的错误一律按 500 处理。
func (h *Handler) mapError(c *ginx.Context, err error) {
	switch {
	case errors.Is(err, service.ErrUserNotFound):
		c.FailWith(http.StatusNotFound, err.Error())
	case errors.Is(err, service.ErrEmailConflict):
		c.FailWith(http.StatusConflict, err.Error())
	case errors.Is(err, service.ErrInvalidEmail),
		errors.Is(err, service.ErrInvalidName),
		errors.Is(err, service.ErrInvalidPassword),
		errors.Is(err, service.ErrInvalidPaginationPage),
		errors.Is(err, service.ErrInvalidPaginationSize):
		c.FailWith(http.StatusBadRequest, err.Error())
	case errors.Is(err, service.ErrServiceUnavailable):
		c.FailWith(http.StatusServiceUnavailable, err.Error())
	default:
		c.Fail(err)
	}
}
