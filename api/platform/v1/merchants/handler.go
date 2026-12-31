// Package merchants 是平台管理端的商户管理接入层。
//
// URL 前缀：/api/platform/v1/merchants
//
// 设计要点：
//   - 本包只负责 HTTP 协议相关工作：解析参数 → 调用 Service → 映射状态码。
//   - 业务逻辑位于 modules/merchant/service，DTO 由 modules/merchant/model 提供。
//   - 响应统一通过 ginx.Context 输出，遵守 API 设计规范。
package merchants

import (
	"github.com/gin-gonic/gin"

	"dms-server-api/internal/permission"
	"dms-server-api/modules/merchant/model"
	"dms-server-api/modules/merchant/service"
	"dms-server-api/pkg/ginx"
)

// Handler 封装商户管理的 HTTP Handler。
type Handler struct {
	svc *service.Service
	az  *permission.Authorizer
}

// New 通过构造函数注入 Service 与授权入口（创建商户后重建店主账号的 g 策略）。
func New(svc *service.Service, az *permission.Authorizer) *Handler { return &Handler{svc: svc, az: az} }

// Create 处理 POST /api/platform/v1/merchants。
//
//	@Summary		创建商户
//	@Description	创建商户并同事务创建店主账号（由 contact_email / contact_name / contact_phone 推导）；password 为空时自动生成初始密码并返回一次
//	@Tags			merchant
//	@Accept			json
//	@Produce		json
//	@Param			merchant	body		model.CreateMerchantRequest	true	"商户信息（contact_email 必填）"
//	@Success		200			{object}	ginx.Response{data=model.CreateMerchantResponse}
//	@Failure		400			{object}	ginx.Response
//	@Failure		409			{object}	ginx.Response
//	@Router			/api/platform/v1/merchants [post]
func (h *Handler) Create(c *gin.Context) {
	ctx := ginx.Wrap(c)

	var req model.CreateMerchantRequest
	if !ctx.DecodeJSON(&req) {
		return
	}

	m, err := h.svc.CreateMerchant(ctx.Request.Context(), req)
	if err == nil && m != nil {
		err = h.az.RebuildSubject(ctx.Request.Context(), m.UserID)
	}
	h.respond(ctx, m, err)
}

// Get 处理 GET /api/platform/v1/merchants/:id。
//
//	@Summary		获取单个商户
//	@Description	按 ID 获取商户
//	@Tags			merchant
//	@Produce		json
//	@Param			id	path		int	true	"商户 ID"
//	@Success		200	{object}	ginx.Response{data=model.Merchant}
//	@Failure		404	{object}	ginx.Response
//	@Router			/api/platform/v1/merchants/{id} [get]
func (h *Handler) Get(c *gin.Context) {
	ctx := ginx.Wrap(c)
	m, err := h.svc.GetMerchantByIDStr(ctx.Request.Context(), ctx.Param("id"))
	h.respond(ctx, m, err)
}

// List 处理 GET /api/platform/v1/merchants?page=1&size=10。
//
//	@Summary		分页查询商户列表
//	@Description	支持按 page/size 分页（size 上限 100）
//	@Tags			merchant
//	@Produce		json
//	@Param			page	query		int		false	"页码"
//	@Param			size	query		int		false	"每页数量"
//	@Success		200		{object}	ginx.Response{data=model.ListMerchantResponse}
//	@Router			/api/platform/v1/merchants [get]
func (h *Handler) List(c *gin.Context) {
	ctx := ginx.Wrap(c)

	page, size := ctx.Pagination(1, 10)

	resp, err := h.svc.ListMerchants(ctx.Request.Context(), page, size)
	h.respond(ctx, resp, err)
}

// Update 处理 PUT /api/platform/v1/merchants/:id。
//
//	@Summary		更新商户
//	@Description	按 ID 更新商户字段，支持部分更新
//	@Tags			merchant
//	@Accept			json
//	@Produce		json
//	@Param			id			path		int							true	"商户 ID"
//	@Param			merchant	body		model.UpdateMerchantRequest	true	"更新字段"
//	@Success		200			{object}	ginx.Response{data=model.Merchant}
//	@Failure		400			{object}	ginx.Response
//	@Failure		404			{object}	ginx.Response
//	@Failure		409			{object}	ginx.Response
//	@Router			/api/platform/v1/merchants/{id} [put]
func (h *Handler) Update(c *gin.Context) {
	ctx := ginx.Wrap(c)

	var req model.UpdateMerchantRequest
	if !ctx.DecodeJSON(&req) {
		return
	}

	m, err := h.svc.UpdateMerchantByIDStr(ctx.Request.Context(), ctx.Param("id"), req)
	h.respond(ctx, m, err)
}

// Delete 处理 DELETE /api/platform/v1/merchants/:id。
//
//	@Summary		删除商户
//	@Description	按 ID 软删除商户
//	@Tags			merchant
//	@Produce		json
//	@Param			id	path		int	true	"商户 ID"
//	@Success		200	{object}	ginx.Response
//	@Failure		404	{object}	ginx.Response
//	@Router			/api/platform/v1/merchants/{id} [delete]
func (h *Handler) Delete(c *gin.Context) {
	ctx := ginx.Wrap(c)
	err := h.svc.DeleteMerchantByIDStr(ctx.Request.Context(), ctx.Param("id"))
	h.respond(ctx, nil, err)
}
