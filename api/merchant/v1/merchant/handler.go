// Package merchant 是商家管理端的商家资料 / 成员管理接入层。
//
// URL 前缀：/api/merchant/v1（/profile、/members）
//
// 设计要点：
//   - 本包只负责 HTTP 协议相关工作；业务逻辑位于 modules/merchant/service。
//   - 通过构造函数注入 Service，不持有全局变量。
//   - 依赖 "merchant_id" 由 MerchantContext 中间件注入 gin.Context；缺失时返回 500，防止静默越权。
//   - 错误处理：用 errors.Is 判断 Service/Repository 层哨兵错误 → 映射 HTTP 状态码 + 统一 response.Response。
package merchant

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"dms-server-api/internal/auth"
	merchantmodel "dms-server-api/modules/merchant/model"
	"dms-server-api/modules/merchant/repository"
	"dms-server-api/modules/merchant/service"
	"dms-server-api/pkg/response"
)

// Handler 封装 merchant 模块的 HTTP Handler。
//
// 所有 Handler 依赖 "merchant_id" 从 gin.Context 中取出（由 MerchantContext 中间件注入）。
// 如果该 key 缺失 —— 说明路由组没有挂 MerchantContext 中间件 —— 返回 500，防止静默越权。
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

// ListMembers GET /members
//
//	@Summary		查询商家成员列表
//	@Description	分页返回当前商家下的所有成员。
//	@Tags			merchant
//	@Produce		json
//	@Param			page	query		int		false	"页码"
//	@Param			size	query		int		false	"每页数量"
//	@Success		200	{object}	response.Response{data=merchantmodel.ListMerchantMembersResponse}
//	@Failure		401	{object}	response.Response
//	@Router			/api/merchant/v1/members [get]
func (h *Handler) ListMembers(c *gin.Context) {
	merchantID, ok := merchantIDFromContext(c)
	if !ok {
		response.Error(c, http.StatusInternalServerError, http.StatusInternalServerError, "merchant context missing")
		return
	}
	page, size := parsePagination(c)
	resp, err := h.svc.ListMembers(c.Request.Context(), merchantID, page, size)
	if err != nil {
		h.mapError(c, err)
		return
	}
	response.OK(c, resp)
}

// AddMember POST /members
//
//	@Summary		添加商家成员
//	@Description	将一个用户添加为当前商家的成员并分配角色。
//	@Tags			merchant
//	@Accept			json
//	@Produce		json
//	@Param			req	body		merchantmodel.AddMemberRequest	true	"添加请求"
//	@Success		201	{object}	response.Response{data=merchantmodel.MerchantMember}
//	@Failure		400	{object}	response.Response
//	@Failure		401	{object}	response.Response
//	@Failure		409	{object}	response.Response
//	@Router			/api/merchant/v1/members [post]
func (h *Handler) AddMember(c *gin.Context) {
	merchantID, ok := merchantIDFromContext(c)
	if !ok {
		response.Error(c, http.StatusInternalServerError, http.StatusInternalServerError, "merchant context missing")
		return
	}
	var req merchantmodel.AddMemberRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, http.StatusBadRequest, err.Error())
		return
	}
	member, err := h.svc.AddMember(c.Request.Context(), merchantID, req)
	if err != nil {
		h.mapError(c, err)
		return
	}
	c.JSON(http.StatusCreated, response.Response{
		Code:    http.StatusCreated,
		Message: "created",
		Data:    member,
	})
}

// UpdateMember PUT /members/:id
//
//	@Summary		更新商家成员角色
//	@Description	修改指定成员的角色。
//	@Tags			merchant
//	@Accept			json
//	@Produce		json
//	@Param			id		path		int								true	"成员 ID"
//	@Param			req		body		merchantmodel.UpdateMemberRequest	true	"更新请求"
//	@Success		200	{object}	response.Response
//	@Failure		400	{object}	response.Response
//	@Failure		401	{object}	response.Response
//	@Failure		404	{object}	response.Response
//	@Router			/api/merchant/v1/members/{id} [put]
func (h *Handler) UpdateMember(c *gin.Context) {
	merchantID, ok := merchantIDFromContext(c)
	if !ok {
		response.Error(c, http.StatusInternalServerError, http.StatusInternalServerError, "merchant context missing")
		return
	}
	memberID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.Error(c, http.StatusBadRequest, http.StatusBadRequest, "invalid member id")
		return
	}
	var req merchantmodel.UpdateMemberRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, http.StatusBadRequest, err.Error())
		return
	}
	if err := h.svc.UpdateMemberRole(c.Request.Context(), merchantID, memberID, req); err != nil {
		h.mapError(c, err)
		return
	}
	response.OK(c, nil)
}

// RemoveMember DELETE /members/:id
//
//	@Summary		移除商家成员
//	@Description	将指定成员从当前商家中移除。
//	@Tags			merchant
//	@Produce		json
//	@Param			id	path		int	true	"成员 ID"
//	@Success		200	{object}	response.Response
//	@Failure		401	{object}	response.Response
//	@Failure		404	{object}	response.Response
//	@Router			/api/merchant/v1/members/{id} [delete]
func (h *Handler) RemoveMember(c *gin.Context) {
	merchantID, ok := merchantIDFromContext(c)
	if !ok {
		response.Error(c, http.StatusInternalServerError, http.StatusInternalServerError, "merchant context missing")
		return
	}
	memberID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.Error(c, http.StatusBadRequest, http.StatusBadRequest, "invalid member id")
		return
	}
	if err := h.svc.RemoveMember(c.Request.Context(), merchantID, memberID); err != nil {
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
	case errors.Is(err, repository.ErrMerchantNotFound),
		errors.Is(err, repository.ErrMemberNotFound):
		response.Error(c, http.StatusNotFound, http.StatusNotFound, err.Error())
	case errors.Is(err, repository.ErrMemberExists):
		response.Error(c, http.StatusConflict, http.StatusConflict, err.Error())
	case errors.Is(err, service.ErrInvalidPaginationPage),
		errors.Is(err, service.ErrInvalidPaginationSize):
		response.Error(c, http.StatusBadRequest, http.StatusBadRequest, err.Error())
	default:
		// "user not found" 等普通错误也返回 400，避免暴露内部细节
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

// 确保 auth 包被引用（principal key 在 Handler 未直接用到，中间件已注入）
var _ = auth.GetPrincipal
