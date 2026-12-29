// Package profile 是商家管理端的商家资料接入层。
//
// URL 前缀：/api/merchant/v1/profile
//
// 设计要点：
//   - 本包只负责 HTTP 协议相关工作；业务逻辑位于 modules/merchant/service。
//   - 依赖 "merchant_id" 由 MerchantContext 中间件注入 gin.Context；缺失时返回 500，防止静默越权。
package profile

import (
	"net/http"

	"github.com/gin-gonic/gin"

	merchantmodel "dms-server-api/modules/merchant/model"
	"dms-server-api/modules/merchant/service"
	"dms-server-api/pkg/ginx"
)

// Handler 封装商家资料接口。
type Handler struct {
	svc *service.Service
}

// New 通过构造函数注入 Service。
func New(svc *service.Service) *Handler { return &Handler{svc: svc} }

// merchantIDFromContext 取出 MerchantContext 中间件注入的 merchant_id。
func merchantIDFromContext(c *ginx.Context) (uint64, bool) {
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
//	@Success		200	{object}	ginx.Response{data=merchantmodel.Merchant}
//	@Failure		401	{object}	ginx.Response
//	@Router			/api/merchant/v1/profile [get]
func (h *Handler) GetProfile(c *gin.Context) {
	ctx := ginx.Wrap(c)

	merchantID, ok := merchantIDFromContext(ctx)
	if !ok {
		ctx.FailWith(http.StatusInternalServerError, "merchant context missing")
		return
	}
	m, err := h.svc.GetProfile(ctx.Request.Context(), merchantID)
	if err != nil {
		h.mapError(ctx, err)
		return
	}
	ctx.Success(m)
}

// UpdateProfile PUT /profile
//
//	@Summary		更新商家资料
//	@Description	更新当前商家的可编辑字段。
//	@Tags			merchant
//	@Accept			json
//	@Produce		json
//	@Param			req	body		merchantmodel.UpdateProfileRequest	true	"更新请求"
//	@Success		200	{object}	ginx.Response{data=merchantmodel.Merchant}
//	@Failure		400	{object}	ginx.Response
//	@Failure		401	{object}	ginx.Response
//	@Router			/api/merchant/v1/profile [put]
func (h *Handler) UpdateProfile(c *gin.Context) {
	ctx := ginx.Wrap(c)

	merchantID, ok := merchantIDFromContext(ctx)
	if !ok {
		ctx.FailWith(http.StatusInternalServerError, "merchant context missing")
		return
	}
	var req merchantmodel.UpdateProfileRequest
	if !ctx.DecodeJSON(&req) {
		return
	}
	m, err := h.svc.UpdateProfile(ctx.Request.Context(), merchantID, req)
	if err != nil {
		h.mapError(ctx, err)
		return
	}
	ctx.Success(m)
}
