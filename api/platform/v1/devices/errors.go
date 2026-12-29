package devices

import (
	"errors"
	"net/http"

	devicesvc "dms-server-api/modules/device/service"
	identitysvc "dms-server-api/modules/deviceidentity/service"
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

// mapError 将 modules/device/service 的哨兵错误映射为 HTTP 状态码 + 统一响应。
// 未识别的错误一律按 500 处理。
func (h *Handler) mapError(c *ginx.Context, err error) {
	switch {
	case errors.Is(err, devicesvc.ErrDeviceNotFound):
		c.FailWith(http.StatusNotFound, err.Error())
	case errors.Is(err, devicesvc.ErrMidConflict):
		c.FailWith(http.StatusConflict, err.Error())
	case errors.Is(err, devicesvc.ErrServiceUnavailable):
		c.FailWith(http.StatusServiceUnavailable, err.Error())
	case errors.Is(err, devicesvc.ErrInvalidPaginationPage),
		errors.Is(err, devicesvc.ErrInvalidPaginationSize):
		c.FailWith(http.StatusBadRequest, err.Error())
	default:
		c.Fail(err)
	}
}

// mapIdentityError 将 modules/deviceidentity/service 的哨兵错误映射为 HTTP 状态码 + 统一响应。
// 未识别的错误一律按 500 处理。
func mapIdentityError(c *ginx.Context, err error) {
	switch {
	case errors.Is(err, identitysvc.ErrInvalidPublicKey),
		errors.Is(err, identitysvc.ErrActivationCodeInvalid),
		errors.Is(err, identitysvc.ErrPreboundDeviceUnavailable),
		errors.Is(err, identitysvc.ErrDeviceTypeNotFound),
		errors.Is(err, identitysvc.ErrInvalidQuantity),
		errors.Is(err, identitysvc.ErrInvalidExpiresAt),
		errors.Is(err, identitysvc.ErrInvalidPaginationPage),
		errors.Is(err, identitysvc.ErrInvalidPaginationSize):
		c.FailWith(http.StatusBadRequest, err.Error())

	case errors.Is(err, identitysvc.ErrAuthFailed):
		c.FailWith(http.StatusUnauthorized, err.Error())

	case errors.Is(err, identitysvc.ErrActivationCodeNotFound),
		errors.Is(err, identitysvc.ErrCredentialNotFound),
		errors.Is(err, identitysvc.ErrDeviceNotFound):
		c.FailWith(http.StatusNotFound, err.Error())

	case errors.Is(err, identitysvc.ErrActivationCodeNotRevocable),
		errors.Is(err, identitysvc.ErrMIDSequenceExhausted):
		c.FailWith(http.StatusConflict, err.Error())

	case errors.Is(err, identitysvc.ErrServiceUnavailable),
		errors.Is(err, identitysvc.ErrChallengeStoreUnavailable):
		c.FailWith(http.StatusServiceUnavailable, err.Error())

	default:
		c.Fail(err)
	}
}
