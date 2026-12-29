package integrationaccounts

import (
	"errors"
	"net/http"

	"dms-server-api/integrations/device"
	"dms-server-api/modules/integration/repository"
	"dms-server-api/modules/integration/service"
	"dms-server-api/pkg/ginx"
)

// mapError 把 Service 错误映射为 HTTP 状态码。
func mapError(c *ginx.Context, err error) {
	var apiErr *device.APIError
	switch {
	case errors.Is(err, service.ErrAccountNotFound):
		c.FailWith(http.StatusNotFound, err.Error())
	case errors.Is(err, service.ErrForbidden):
		c.FailWith(http.StatusForbidden, err.Error())
	case errors.Is(err, service.ErrAccountAlreadyBound), errors.Is(err, service.ErrAccountBoundByOther):
		c.FailWith(http.StatusConflict, err.Error())
	case errors.Is(err, service.ErrInvalidCredentials),
		errors.Is(err, service.ErrInvalidCallback),
		errors.Is(err, service.ErrBoxNotFound):
		c.FailWith(http.StatusBadRequest, err.Error())
	case errors.Is(err, service.ErrProviderNotConfigured),
		errors.Is(err, service.ErrCallbackNotConfigured),
		errors.Is(err, repository.ErrUnavailable):
		c.FailWith(http.StatusServiceUnavailable, err.Error())
	case errors.As(err, &apiErr):
		c.FailWith(http.StatusBadGateway, err.Error())
	default:
		c.FailWith(http.StatusInternalServerError, err.Error())
	}
}
