// Package profile 是商家管理端的商家资料接入层。
//
// URL 前缀：/api/merchant/v1/profile
//
// 设计要点：
//   - 本包只负责 HTTP 协议相关工作；业务逻辑位于 modules/merchant/service。
//   - 依赖 "merchant_id" 由 MerchantContext 中间件注入 gin.Context；缺失时返回 500，防止静默越权。
package profile

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"

	merchantmodel "dms-server-api/modules/merchant/model"
	"dms-server-api/modules/merchant/repository"
	"dms-server-api/modules/merchant/service"
	"dms-server-api/pkg/response"
)

// Handler 封装商家资料接口。
type Handler struct {
	svc *service.Service
}

// New 通过构造函数注入 Service。
func New(svc *service.Service) *Handler { return &Handler{svc: svc} }

// merchantIDFromContext 取出 MerchantContext 中间件注入的 merchant_id。
func merchantIDFromContext(c *gin.Context) (uint64, bool) {
	v, ok := c.Get("merchant_id")
	if !ok {
		return 0, false
	}
	id, ok := v.(uint64)
	return id, ok
}

// GetProfile GET /profile
//
//	@Summary		获取商家资料
//	@Description	返回当前商家的基本信息。
//	@Tags			merchant
//	@Produce		json
//	@Success		200	{object}	response.Response{data=merchantmodel.Merchant}
//	@Failure		401	{object}	response.Response
//	@Router			/api/merchant/v1/profile [get]
func (h *Handler) GetProfile(c *gin.Context) {
	merchantID, ok := merchantIDFromContext(c)
	if !ok {
		response.Error(c, http.StatusInternalServerError, http.StatusInternalServerError, "merchant context missing")
		return
	}
	m, err := h.svc.GetProfile(c.Request.Context(), merchantID)
	if err != nil {
		h.mapError(c, err)
		return
	}
	response.OK(c, m)
}

// UpdateProfile PUT /profile
//
//	@Summary		更新商家资料
//	@Description	更新当前商家的可编辑字段。
//	@Tags			merchant
//	@Accept			json
//	@Produce		json
//	@Param			req	body		merchantmodel.UpdateProfileRequest	true	"更新请求"
//	@Success		200	{object}	response.Response{data=merchantmodel.Merchant}
//	@Failure		400	{object}	response.Response
//	@Failure		401	{object}	response.Response
//	@Router			/api/merchant/v1/profile [put]
func (h *Handler) UpdateProfile(c *gin.Context) {
	merchantID, ok := merchantIDFromContext(c)
	if !ok {
		response.Error(c, http.StatusInternalServerError, http.StatusInternalServerError, "merchant context missing")
		return
	}
	var req merchantmodel.UpdateProfileRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, http.StatusBadRequest, err.Error())
		return
	}
	m, err := h.svc.UpdateProfile(c.Request.Context(), merchantID, req)
	if err != nil {
		h.mapError(c, err)
		return
	}
	response.OK(c, m)
}

// mapError 将 Service 层错误映射为 HTTP 状态码。
func (h *Handler) mapError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, service.ErrServiceUnavailable):
		response.Error(c, http.StatusServiceUnavailable, http.StatusServiceUnavailable, err.Error())
	case errors.Is(err, repository.ErrMerchantNotFound),
		errors.Is(err, repository.ErrMemberNotFound):
		response.Error(c, http.StatusNotFound, http.StatusNotFound, err.Error())
	case errors.Is(err, repository.ErrMemberExists):
		response.Error(c, http.StatusConflict, http.StatusConflict, err.Error())
	default:
		// "user not found" 等普通错误也返回 400，避免暴露内部细节
		response.Error(c, http.StatusBadRequest, http.StatusBadRequest, fmt.Sprintf("%v", err))
	}
}
