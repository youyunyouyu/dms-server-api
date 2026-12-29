// Package shops 是商家管理端的门店管理接入层。
//
// URL 前缀：/api/merchant/v1/shops
//
// 设计要点：
//   - 本包只负责 HTTP 协议相关工作；业务逻辑位于 modules/shop/service。
//   - 通过构造函数注入 Service，不持有全局变量。
//   - 依赖 "merchant_id" 由 MerchantContext 中间件注入 gin.Context；缺失时返回 500，防止静默越权。
//   - 错误处理：用 errors.Is 判断 Service/Repository 层哨兵错误 → 映射 HTTP 状态码 + 统一 ginx.Response。
package shops

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	shopmodel "dms-server-api/modules/shop/model"
	"dms-server-api/modules/shop/service"
	"dms-server-api/pkg/ginx"
)

// Handler 封装 shop 模块的 HTTP Handler。
//
// 依赖 "merchant_id" 已由 MerchantContext 中间件注入 context。
type Handler struct {
	svc *service.Service
}

// New 通过构造函数注入 Service。
func New(svc *service.Service) *Handler { return &Handler{svc: svc} }

func merchantIDFromContext(ctx *ginx.Context) (uint64, bool) {
	v, ok := ctx.Get("merchant_id")
	if !ok {
		return 0, false
	}
	id, ok := v.(uint64)
	return id, ok
}

// Create POST /shops
//
//	@Summary		创建门店
//	@Description	为当前商家创建一个新门店。
//	@Tags			shop
//	@Accept			json
//	@Produce		json
//	@Param			req	body		shopmodel.CreateShopRequest	true	"创建请求"
//	@Success		200	{object}	ginx.Response{data=shopmodel.Shop}
//	@Failure		400	{object}	ginx.Response
//	@Failure		401	{object}	ginx.Response
//	@Router			/api/merchant/v1/shops [post]
func (h *Handler) Create(c *gin.Context) {
	ctx := ginx.Wrap(c)
	merchantID, ok := merchantIDFromContext(ctx)
	if !ok {
		ctx.FailWith(http.StatusInternalServerError, "merchant context missing")
		return
	}
	var req shopmodel.CreateShopRequest
	if !ctx.DecodeJSON(&req) {
		return
	}
	shop, err := h.svc.CreateShop(ctx.Request.Context(), merchantID, req)
	if err != nil {
		h.mapError(ctx, err)
		return
	}
	ctx.Success(shop)
}

// Get GET /shops/:id
//
//	@Summary		获取门店详情
//	@Description	按 ID 获取门店详情（属于当前商家）。
//	@Tags			shop
//	@Produce		json
//	@Param			id	path		int	true	"门店 ID"
//	@Success		200	{object}	ginx.Response{data=shopmodel.Shop}
//	@Failure		401	{object}	ginx.Response
//	@Failure		404	{object}	ginx.Response
//	@Router			/api/merchant/v1/shops/{id} [get]
func (h *Handler) Get(c *gin.Context) {
	ctx := ginx.Wrap(c)
	merchantID, ok := merchantIDFromContext(ctx)
	if !ok {
		ctx.FailWith(http.StatusInternalServerError, "merchant context missing")
		return
	}
	shopID, err := strconv.ParseUint(ctx.Param("id"), 10, 64)
	if err != nil {
		ctx.FailWith(http.StatusBadRequest, "invalid shop id")
		return
	}
	shop, err := h.svc.GetShop(ctx.Request.Context(), merchantID, shopID)
	if err != nil {
		h.mapError(ctx, err)
		return
	}
	ctx.Success(shop)
}

// List GET /shops
//
//	@Summary		查询门店列表
//	@Description	分页返回当前商家下的所有门店。
//	@Tags			shop
//	@Produce		json
//	@Param			page	query		int		false	"页码"
//	@Param			size	query		int		false	"每页数量"
//	@Success		200	{object}	ginx.Response{data=shopmodel.ListShopsResponse}
//	@Failure		401	{object}	ginx.Response
//	@Router			/api/merchant/v1/shops [get]
func (h *Handler) List(c *gin.Context) {
	ctx := ginx.Wrap(c)
	merchantID, ok := merchantIDFromContext(ctx)
	if !ok {
		ctx.FailWith(http.StatusInternalServerError, "merchant context missing")
		return
	}
	page, size := ctx.Pagination(1, 10)
	resp, err := h.svc.ListShops(ctx.Request.Context(), merchantID, page, size)
	if err != nil {
		h.mapError(ctx, err)
		return
	}
	ctx.Success(resp)
}

// Update PUT /shops/:id
//
//	@Summary		更新门店
//	@Description	更新指定门店的字段（属于当前商家）。
//	@Tags			shop
//	@Accept			json
//	@Produce		json
//	@Param			id	path		int							true	"门店 ID"
//	@Param			req	body		shopmodel.UpdateShopRequest	true	"更新请求"
//	@Success		200	{object}	ginx.Response{data=shopmodel.Shop}
//	@Failure		400	{object}	ginx.Response
//	@Failure		401	{object}	ginx.Response
//	@Failure		404	{object}	ginx.Response
//	@Router			/api/merchant/v1/shops/{id} [put]
func (h *Handler) Update(c *gin.Context) {
	ctx := ginx.Wrap(c)
	merchantID, ok := merchantIDFromContext(ctx)
	if !ok {
		ctx.FailWith(http.StatusInternalServerError, "merchant context missing")
		return
	}
	shopID, err := strconv.ParseUint(ctx.Param("id"), 10, 64)
	if err != nil {
		ctx.FailWith(http.StatusBadRequest, "invalid shop id")
		return
	}
	var req shopmodel.UpdateShopRequest
	if !ctx.DecodeJSON(&req) {
		return
	}
	shop, err := h.svc.UpdateShop(ctx.Request.Context(), merchantID, shopID, req)
	if err != nil {
		h.mapError(ctx, err)
		return
	}
	ctx.Success(shop)
}

// Delete DELETE /shops/:id
//
//	@Summary		删除门店
//	@Description	删除指定门店（属于当前商家）。
//	@Tags			shop
//	@Produce		json
//	@Param			id	path		int	true	"门店 ID"
//	@Success		200	{object}	ginx.Response
//	@Failure		401	{object}	ginx.Response
//	@Failure		404	{object}	ginx.Response
//	@Router			/api/merchant/v1/shops/{id} [delete]
func (h *Handler) Delete(c *gin.Context) {
	ctx := ginx.Wrap(c)
	merchantID, ok := merchantIDFromContext(ctx)
	if !ok {
		ctx.FailWith(http.StatusInternalServerError, "merchant context missing")
		return
	}
	shopID, err := strconv.ParseUint(ctx.Param("id"), 10, 64)
	if err != nil {
		ctx.FailWith(http.StatusBadRequest, "invalid shop id")
		return
	}
	if err := h.svc.DeleteShop(ctx.Request.Context(), merchantID, shopID); err != nil {
		h.mapError(ctx, err)
		return
	}
	ctx.Success(nil)
}
