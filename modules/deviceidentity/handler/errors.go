// Package handler 封装设备身份模块的 HTTP Handler。
//
// 设计要点：
//   - Handler 可以使用 *gin.Context。
//   - 通过构造函数注入 Service，不持有全局变量。
//   - 用 errors.Is 判断 Service 哨兵错误 → 映射 HTTP 状态码 + 统一 response 结构。
package handler

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/youyun/dms-server-api/modules/deviceidentity/service"
	"github.com/youyun/dms-server-api/pkg/response"
)

// mapError 将 Service 层哨兵错误映射为 HTTP 状态码 + 统一响应。
// 未识别的错误一律按 500 处理。
func mapError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, service.ErrInvalidPublicKey),
		errors.Is(err, service.ErrActivationCodeInvalid),
		errors.Is(err, service.ErrPreboundDeviceUnavailable),
		errors.Is(err, service.ErrDeviceTypeNotFound),
		errors.Is(err, service.ErrInvalidQuantity),
		errors.Is(err, service.ErrInvalidExpiresAt),
		errors.Is(err, service.ErrInvalidPaginationPage),
		errors.Is(err, service.ErrInvalidPaginationSize):
		response.Error(c, http.StatusBadRequest, http.StatusBadRequest, err.Error())

	case errors.Is(err, service.ErrAuthFailed):
		response.Error(c, http.StatusUnauthorized, http.StatusUnauthorized, err.Error())

	case errors.Is(err, service.ErrActivationCodeNotFound),
		errors.Is(err, service.ErrCredentialNotFound),
		errors.Is(err, service.ErrDeviceNotFound):
		response.Error(c, http.StatusNotFound, http.StatusNotFound, err.Error())

	case errors.Is(err, service.ErrActivationCodeNotRevocable),
		errors.Is(err, service.ErrMIDSequenceExhausted):
		response.Error(c, http.StatusConflict, http.StatusConflict, err.Error())

	case errors.Is(err, service.ErrServiceUnavailable),
		errors.Is(err, service.ErrChallengeStoreUnavailable):
		response.Error(c, http.StatusServiceUnavailable, http.StatusServiceUnavailable, err.Error())

	default:
		response.Fail(c, err)
	}
}
