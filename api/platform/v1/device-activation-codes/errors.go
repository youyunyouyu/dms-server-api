package deviceactivationcodes

import (
	"errors"
	"net/http"

	"dms-server-api/modules/deviceidentity/service"
	"dms-server-api/pkg/ginx"
)

// mapError 将 modules/deviceidentity/service 的哨兵错误映射为 HTTP 状态码 + 统一响应。
// 未识别的错误一律按 500 处理。
func mapError(c *ginx.Context, err error) {
	switch {
	case errors.Is(err, service.ErrInvalidPublicKey),
		errors.Is(err, service.ErrActivationCodeInvalid),
		errors.Is(err, service.ErrPreboundDeviceUnavailable),
		errors.Is(err, service.ErrDeviceTypeNotFound),
		errors.Is(err, service.ErrInvalidQuantity),
		errors.Is(err, service.ErrInvalidExpiresAt),
		errors.Is(err, service.ErrInvalidPaginationPage),
		errors.Is(err, service.ErrInvalidPaginationSize):
		c.FailWith(http.StatusBadRequest, err.Error())

	case errors.Is(err, service.ErrAuthFailed):
		c.FailWith(http.StatusUnauthorized, err.Error())

	case errors.Is(err, service.ErrActivationCodeNotFound),
		errors.Is(err, service.ErrCredentialNotFound),
		errors.Is(err, service.ErrDeviceNotFound):
		c.FailWith(http.StatusNotFound, err.Error())

	case errors.Is(err, service.ErrActivationCodeNotRevocable),
		errors.Is(err, service.ErrMIDSequenceExhausted):
		c.FailWith(http.StatusConflict, err.Error())

	case errors.Is(err, service.ErrServiceUnavailable),
		errors.Is(err, service.ErrChallengeStoreUnavailable):
		c.FailWith(http.StatusServiceUnavailable, err.Error())

	default:
		c.Fail(err)
	}
}
