package members

import (
	"errors"
	"fmt"
	"net/http"

	"dms-server-api/modules/merchant/repository"
	"dms-server-api/modules/merchant/service"
	"dms-server-api/pkg/ginx"
)

// mapError 将 Service 层错误映射为 HTTP 状态码。
func (h *Handler) mapError(c *ginx.Context, err error) {
	switch {
	case errors.Is(err, service.ErrServiceUnavailable):
		c.FailWith(http.StatusServiceUnavailable, err.Error())
	case errors.Is(err, repository.ErrMerchantNotFound),
		errors.Is(err, repository.ErrMemberNotFound):
		c.FailWith(http.StatusNotFound, err.Error())
	case errors.Is(err, repository.ErrMemberExists):
		c.FailWith(http.StatusConflict, err.Error())
	case errors.Is(err, service.ErrInvalidPaginationPage),
		errors.Is(err, service.ErrInvalidPaginationSize):
		c.FailWith(http.StatusBadRequest, err.Error())
	default:
		// "user not found" 等普通错误也返回 400，避免暴露内部细节
		c.FailWith(http.StatusBadRequest, fmt.Sprintf("%v", err))
	}
}
