// Package members 是商家管理端的成员管理接入层。
//
// URL 前缀：/api/merchant/v1/members
//
// 设计要点：
//   - 本包只负责 HTTP 协议相关工作；业务逻辑位于 modules/merchant/service。
//   - 依赖 "merchant_id" 由 MerchantContext 中间件注入 gin.Context；缺失时返回 500，防止静默越权。
package members

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	merchantmodel "dms-server-api/modules/merchant/model"
	"dms-server-api/modules/merchant/service"
	"dms-server-api/pkg/ginx"
)

// Handler 封装商家成员接口。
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

// ListMembers GET /members
//
//	@Summary		查询商家成员列表
//	@Description	分页返回当前商家下的所有成员。
//	@Tags			merchant
//	@Produce		json
//	@Param			page	query		int		false	"页码"
//	@Param			size	query		int		false	"每页数量"
//	@Success		200	{object}	ginx.Response{data=merchantmodel.ListMerchantMembersResponse}
//	@Failure		401	{object}	ginx.Response
//	@Router			/api/merchant/v1/members [get]
func (h *Handler) ListMembers(c *gin.Context) {
	ctx := ginx.Wrap(c)

	merchantID, ok := merchantIDFromContext(ctx)
	if !ok {
		ctx.FailWith(http.StatusInternalServerError, "merchant context missing")
		return
	}
	page, size := ctx.Pagination(1, 10)
	resp, err := h.svc.ListMembers(ctx.Request.Context(), merchantID, page, size)
	if err != nil {
		h.mapError(ctx, err)
		return
	}
	ctx.Success(resp)
}

// AddMember POST /members
//
//	@Summary		添加商家成员
//	@Description	将一个用户添加为当前商家的成员并分配角色。
//	@Tags			merchant
//	@Accept			json
//	@Produce		json
//	@Param			req	body		merchantmodel.AddMemberRequest	true	"添加请求"
//	@Success		200	{object}	ginx.Response{data=merchantmodel.MerchantMember}
//	@Failure		400	{object}	ginx.Response
//	@Failure		401	{object}	ginx.Response
//	@Failure		409	{object}	ginx.Response
//	@Router			/api/merchant/v1/members [post]
func (h *Handler) AddMember(c *gin.Context) {
	ctx := ginx.Wrap(c)

	merchantID, ok := merchantIDFromContext(ctx)
	if !ok {
		ctx.FailWith(http.StatusInternalServerError, "merchant context missing")
		return
	}
	var req merchantmodel.AddMemberRequest
	if !ctx.DecodeJSON(&req) {
		return
	}
	member, err := h.svc.AddMember(ctx.Request.Context(), merchantID, req)
	if err != nil {
		h.mapError(ctx, err)
		return
	}
	ctx.Success(member)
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
//	@Success		200	{object}	ginx.Response
//	@Failure		400	{object}	ginx.Response
//	@Failure		401	{object}	ginx.Response
//	@Failure		404	{object}	ginx.Response
//	@Router			/api/merchant/v1/members/{id} [put]
func (h *Handler) UpdateMember(c *gin.Context) {
	ctx := ginx.Wrap(c)

	merchantID, ok := merchantIDFromContext(ctx)
	if !ok {
		ctx.FailWith(http.StatusInternalServerError, "merchant context missing")
		return
	}
	memberID, err := strconv.ParseUint(ctx.Param("id"), 10, 64)
	if err != nil {
		ctx.FailWith(http.StatusBadRequest, "invalid member id")
		return
	}
	var req merchantmodel.UpdateMemberRequest
	if !ctx.DecodeJSON(&req) {
		return
	}
	if err := h.svc.UpdateMemberRole(ctx.Request.Context(), merchantID, memberID, req); err != nil {
		h.mapError(ctx, err)
		return
	}
	ctx.Success(nil)
}

// RemoveMember DELETE /members/:id
//
//	@Summary		移除商家成员
//	@Description	将指定成员从当前商家中移除。
//	@Tags			merchant
//	@Produce		json
//	@Param			id	path		int	true	"成员 ID"
//	@Success		200	{object}	ginx.Response
//	@Failure		401	{object}	ginx.Response
//	@Failure		404	{object}	ginx.Response
//	@Router			/api/merchant/v1/members/{id} [delete]
func (h *Handler) RemoveMember(c *gin.Context) {
	ctx := ginx.Wrap(c)

	merchantID, ok := merchantIDFromContext(ctx)
	if !ok {
		ctx.FailWith(http.StatusInternalServerError, "merchant context missing")
		return
	}
	memberID, err := strconv.ParseUint(ctx.Param("id"), 10, 64)
	if err != nil {
		ctx.FailWith(http.StatusBadRequest, "invalid member id")
		return
	}
	if err := h.svc.RemoveMember(ctx.Request.Context(), merchantID, memberID); err != nil {
		h.mapError(ctx, err)
		return
	}
	ctx.Success(nil)
}
