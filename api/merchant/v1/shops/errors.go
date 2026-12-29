package shops

import (
	"errors"
	"fmt"
	"net/http"

	"dms-server-api/modules/shop/repository"
	"dms-server-api/modules/shop/service"
	"dms-server-api/pkg/ginx"
)

// mapError 将 Service 层错误映射为 HTTP 状态码。
func (h *Handler) mapError(c *ginx.Context, err error) {
	switch {
	case errors.Is(err, service.ErrServiceUnavailable):
		c.FailWith(http.StatusServiceUnavailable, err.Error())
	case errors.Is(err, repository.ErrShopNotFound):
		c.FailWith(http.StatusNotFound, err.Error())
	case errors.Is(err, service.ErrInvalidPaginationPage),
		errors.Is(err, service.ErrInvalidPaginationSize):
		c.FailWith(http.StatusBadRequest, err.Error())
	default:
		c.FailWith(http.StatusBadRequest, fmt.Sprintf("%v", err))
	}
}
