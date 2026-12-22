// Package shop 是商家管理端的门店管理接入层。
//
// URL 前缀：/api/merchant/v1/shops
//
// 设计要点：
//   - 本包只负责 HTTP 协议相关工作；业务逻辑位于 modules/shop/service。
//   - 通过构造函数注入 Service，不持有全局变量。
//   - 依赖 "merchant_id" 由 MerchantContext 中间件注入 gin.Context；缺失时返回 500，防止静默越权。
//   - 错误处理：用 errors.Is 判断 Service/Repository 层哨兵错误 → 映射 HTTP 状态码 + 统一 response.Response。
package shop

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	shopmodel "dms-server-api/modules/shop/model"
	"dms-server-api/modules/shop/repository"
	"dms-server-api/modules/shop/service"
	"dms-server-api/pkg/response"
)

// Handler 封装 shop 模块的 HTTP Handler。
//
// 依赖 "merchant_id" 已由 MerchantContext 中间件注入 context。
type Handler struct {
	svc *service.Service
}

// New 通过构造函数注入 Service。
func New(svc *service.Service) *Handler { return &Handler{svc: svc} }

func merchantIDFromContext(c *gin.Context) (uint64, bool) {
	v, ok := c.Get("merchant_id")
	if !ok {
		return 0, false
	}
	id, ok := v.(uint64)
	return id, ok
}

// CreateShop POST /shops
//
//	@Summary		创建门店
//	@Description	为当前商家创建一个新门店。
//	@Tags			shop
//	@Accept			json
//	@Produce		json
//	@Param			req	body		shopmodel.CreateShopRequest	true	"创建请求"
//	@Success		201	{object}	response.Response{data=shopmodel.Shop}
//	@Failure		400	{object}	response.Response
//	@Failure		401	{object}	response.Response
//	@Router			/api/merchant/v1/shops [post]
func (h *Handler) CreateShop(c *gin.Context) {
	merchantID, ok := merchantIDFromContext(c)
	if !ok {
		response.Error(c, http.StatusInternalServerError, http.StatusInternalServerError, "merchant context missing")
		return
	}
	var req shopmodel.CreateShopRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, http.StatusBadRequest, err.Error())
		return
	}
	shop, err := h.svc.CreateShop(c.Request.Context(), merchantID, req)
	if err != nil {
		h.mapError(c, err)
		return
	}
	c.JSON(http.StatusCreated, response.Response{Code: http.StatusCreated, Message: "created", Data: shop})
}

// GetShop GET /shops/:id
//
//	@Summary		获取门店详情
//	@Description	按 ID 获取门店详情（属于当前商家）。
//	@Tags			shop
//	@Produce		json
//	@Param			id	path		int	true	"门店 ID"
//	@Success		200	{object}	response.Response{data=shopmodel.Shop}
//	@Failure		401	{object}	response.Response
//	@Failure		404	{object}	response.Response
//	@Router			/api/merchant/v1/shops/{id} [get]
func (h *Handler) GetShop(c *gin.Context) {
	merchantID, ok := merchantIDFromContext(c)
	if !ok {
		response.Error(c, http.StatusInternalServerError, http.StatusInternalServerError, "merchant context missing")
		return
	}
	shopID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.Error(c, http.StatusBadRequest, http.StatusBadRequest, "invalid shop id")
		return
	}
	shop, err := h.svc.GetShop(c.Request.Context(), merchantID, shopID)
	if err != nil {
		h.mapError(c, err)
		return
	}
	response.OK(c, shop)
}

// ListShops GET /shops
//
//	@Summary		查询门店列表
//	@Description	分页返回当前商家下的所有门店。
//	@Tags			shop
//	@Produce		json
//	@Param			page	query		int		false	"页码"
//	@Param			size	query		int		false	"每页数量"
//	@Success		200	{object}	response.Response{data=shopmodel.ListShopsResponse}
//	@Failure		401	{object}	response.Response
//	@Router			/api/merchant/v1/shops [get]
func (h *Handler) ListShops(c *gin.Context) {
	merchantID, ok := merchantIDFromContext(c)
	if !ok {
		response.Error(c, http.StatusInternalServerError, http.StatusInternalServerError, "merchant context missing")
		return
	}
	page, size := parsePagination(c)
	resp, err := h.svc.ListShops(c.Request.Context(), merchantID, page, size)
	if err != nil {
		h.mapError(c, err)
		return
	}
	response.OK(c, resp)
}

// UpdateShop PUT /shops/:id
//
//	@Summary		更新门店
//	@Description	更新指定门店的字段（属于当前商家）。
//	@Tags			shop
//	@Accept			json
//	@Produce		json
//	@Param			id	path		int							true	"门店 ID"
//	@Param			req	body		shopmodel.UpdateShopRequest	true	"更新请求"
//	@Success		200	{object}	response.Response{data=shopmodel.Shop}
//	@Failure		400	{object}	response.Response
//	@Failure		401	{object}	response.Response
//	@Failure		404	{object}	response.Response
//	@Router			/api/merchant/v1/shops/{id} [put]
func (h *Handler) UpdateShop(c *gin.Context) {
	merchantID, ok := merchantIDFromContext(c)
	if !ok {
		response.Error(c, http.StatusInternalServerError, http.StatusInternalServerError, "merchant context missing")
		return
	}
	shopID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.Error(c, http.StatusBadRequest, http.StatusBadRequest, "invalid shop id")
		return
	}
	var req shopmodel.UpdateShopRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, http.StatusBadRequest, err.Error())
		return
	}
	shop, err := h.svc.UpdateShop(c.Request.Context(), merchantID, shopID, req)
	if err != nil {
		h.mapError(c, err)
		return
	}
	response.OK(c, shop)
}

// DeleteShop DELETE /shops/:id
//
//	@Summary		删除门店
//	@Description	删除指定门店（属于当前商家）。
//	@Tags			shop
//	@Produce		json
//	@Param			id	path		int	true	"门店 ID"
//	@Success		200	{object}	response.Response
//	@Failure		401	{object}	response.Response
//	@Failure		404	{object}	response.Response
//	@Router			/api/merchant/v1/shops/{id} [delete]
func (h *Handler) DeleteShop(c *gin.Context) {
	merchantID, ok := merchantIDFromContext(c)
	if !ok {
		response.Error(c, http.StatusInternalServerError, http.StatusInternalServerError, "merchant context missing")
		return
	}
	shopID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.Error(c, http.StatusBadRequest, http.StatusBadRequest, "invalid shop id")
		return
	}
	if err := h.svc.DeleteShop(c.Request.Context(), merchantID, shopID); err != nil {
		h.mapError(c, err)
		return
	}
	response.OK(c, nil)
}

// mapError 将 Service 层错误映射为 HTTP 状态码。
func (h *Handler) mapError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, service.ErrServiceUnavailable):
		response.Error(c, http.StatusServiceUnavailable, http.StatusServiceUnavailable, err.Error())
	case errors.Is(err, repository.ErrShopNotFound):
		response.Error(c, http.StatusNotFound, http.StatusNotFound, err.Error())
	case errors.Is(err, service.ErrInvalidPaginationPage),
		errors.Is(err, service.ErrInvalidPaginationSize):
		response.Error(c, http.StatusBadRequest, http.StatusBadRequest, err.Error())
	default:
		response.Error(c, http.StatusBadRequest, http.StatusBadRequest, fmt.Sprintf("%v", err))
	}
}

// parsePagination 从 query 解析 page/size，默认 page=1 size=10。
func parsePagination(c *gin.Context) (int, int) {
	page := 1
	size := 10
	if v := c.Query("page"); v != "" {
		if p, err := strconv.Atoi(v); err == nil {
			page = p
		}
	}
	if v := c.Query("size"); v != "" {
		if s, err := strconv.Atoi(v); err == nil {
			size = s
		}
	}
	return page, size
}
