// Package httpx 是设备端 Handler 的共享辅助函数。
//
// 本包不对应任何 URL 业务资源，因此没有 routes.go / handler.go；
// 只被 api/device/v1/{business} 下各业务模块引用。
package httpx

import (
	"errors"
	"net/http"
	"strconv"

	"dms-server-api/internal/auth"
	devicecomm "dms-server-api/modules/devicecomm/service"
	deviceidentity "dms-server-api/modules/deviceidentity/service"
	"dms-server-api/pkg/ginx"
)

// DeviceID 从 device-api Claims 解析设备 ID。
// 返回 false 表示未通过设备端认证中间件。
func DeviceID(c *ginx.Context) (uint64, bool) {
	claims, ok := auth.GetDeviceClaims(c.Context)
	if !ok {
		return 0, false
	}
	id, err := strconv.ParseUint(claims.Subject, 10, 64)
	if err != nil {
		return 0, false
	}
	return id, true
}

// MapIdentityError 将 modules/deviceidentity/service 的哨兵错误映射为 HTTP 状态码。
// 未识别的错误一律按 500 处理。
func MapIdentityError(c *ginx.Context, err error) {
	switch {
	case errors.Is(err, deviceidentity.ErrInvalidPublicKey),
		errors.Is(err, deviceidentity.ErrInvalidPrivateKey),
		errors.Is(err, deviceidentity.ErrActivationCodeInvalid),
		errors.Is(err, deviceidentity.ErrPreboundDeviceUnavailable),
		errors.Is(err, deviceidentity.ErrDeviceTypeNotFound),
		errors.Is(err, deviceidentity.ErrInvalidQuantity),
		errors.Is(err, deviceidentity.ErrInvalidExpiresAt),
		errors.Is(err, deviceidentity.ErrInvalidPaginationPage),
		errors.Is(err, deviceidentity.ErrInvalidPaginationSize):
		c.FailWith(http.StatusBadRequest, err.Error())

	case errors.Is(err, deviceidentity.ErrAuthFailed):
		c.FailWith(http.StatusUnauthorized, err.Error())

	case errors.Is(err, deviceidentity.ErrActivationCodeNotFound),
		errors.Is(err, deviceidentity.ErrCredentialNotFound),
		errors.Is(err, deviceidentity.ErrDeviceNotFound):
		c.FailWith(http.StatusNotFound, err.Error())

	case errors.Is(err, deviceidentity.ErrActivationCodeNotRevocable),
		errors.Is(err, deviceidentity.ErrMIDSequenceExhausted):
		c.FailWith(http.StatusConflict, err.Error())

	case errors.Is(err, deviceidentity.ErrServiceUnavailable),
		errors.Is(err, deviceidentity.ErrChallengeStoreUnavailable):
		c.FailWith(http.StatusServiceUnavailable, err.Error())

	default:
		c.Fail(err)
	}
}

// MapCommError 将 modules/devicecomm/service 的哨兵错误映射为 HTTP 状态码。
func MapCommError(c *ginx.Context, err error) {
	switch {
	case errors.Is(err, devicecomm.ErrDeviceNotFound):
		c.FailWith(http.StatusNotFound, err.Error())
	case errors.Is(err, devicecomm.ErrServiceUnavailable):
		c.FailWith(http.StatusServiceUnavailable, err.Error())
	default:
		c.Fail(err)
	}
}
