// Package deviceactivationcodes 是平台管理端的设备激活码管理接入层。
//
// URL 前缀：/api/platform/v1/device-activation-codes
//
// 职责：激活码生成 / 列表 / 详情 / 撤销。
// 业务逻辑位于 modules/deviceidentity/service。
package deviceactivationcodes

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"dms-server-api/internal/auth"
	"dms-server-api/modules/deviceidentity/model"
	"dms-server-api/modules/deviceidentity/service"
	"dms-server-api/pkg/ginx"
)

// Handler 处理平台端激活码管理接口。
type Handler struct {
	svc *service.ActivationCodeService
}

// New 通过构造函数注入 Service。
func New(svc *service.ActivationCodeService) *Handler {
	return &Handler{svc: svc}
}

// Generate POST /api/platform/v1/device-activation-codes
//
//	@Summary		批量生成设备激活码
//	@Description	生成后明文一并入库，列表 / 详情接口可随时回查；code_hash 仍用于注册校验。
//	@Tags			device-identity
//	@Accept			json
//	@Produce		json
//	@Param			req	body		model.GenerateActivationCodesRequest	true	"生成请求"
//	@Success		200	{object}	ginx.Response{data=model.GeneratedActivationCodesResponse}
//	@Failure		400	{object}	ginx.Response
//	@Router			/api/platform/v1/device-activation-codes [post]
func (h *Handler) Generate(c *gin.Context) {
	ctx := ginx.Wrap(c)

	var req model.GenerateActivationCodesRequest
	if !ctx.DecodeJSON(&req) {
		return
	}

	resp, err := h.svc.Generate(ctx.Request.Context(), req, createdByFromContext(c))
	if err != nil {
		mapError(ctx, err)
		return
	}
	ctx.Success(resp)
}

// List GET /api/platform/v1/device-activation-codes
//
//	@Summary		激活码列表（含明文）
//	@Tags			device-identity
//	@Produce		json
//	@Param			status		query		string	false	"状态过滤"
//	@Param			device_type	query		string	false	"设备类型过滤"
//	@Param			page		query		int		false	"页码"
//	@Param			size		query		int		false	"每页数量"
//	@Success		200			{object}	ginx.Response{data=model.ListActivationCodesResponse}
//	@Router			/api/platform/v1/device-activation-codes [get]
func (h *Handler) List(c *gin.Context) {
	ctx := ginx.Wrap(c)

	page, size := ctx.Pagination(1, 10)

	resp, err := h.svc.List(ctx.Request.Context(), model.ListActivationCodesQuery{
		Status:     ctx.Query("status"),
		DeviceType: ctx.Query("device_type"),
		Page:       page,
		Size:       size,
	})
	if err != nil {
		mapError(ctx, err)
		return
	}
	ctx.Success(resp)
}

// Get GET /api/platform/v1/device-activation-codes/:id
//
//	@Summary		激活码详情（含明文）
//	@Tags			device-identity
//	@Produce		json
//	@Param			id	path		int	true	"激活码 ID"
//	@Success		200	{object}	ginx.Response{data=model.ActivationCodeListItem}
//	@Failure		404	{object}	ginx.Response
//	@Router			/api/platform/v1/device-activation-codes/{id} [get]
func (h *Handler) Get(c *gin.Context) {
	ctx := ginx.Wrap(c)

	id, ok := parseIDParam(ctx, "id")
	if !ok {
		return
	}
	item, err := h.svc.Get(ctx.Request.Context(), id)
	if err != nil {
		mapError(ctx, err)
		return
	}
	ctx.Success(item)
}

// Revoke POST /api/platform/v1/device-activation-codes/:id/revoke
//
//	@Summary		撤销激活码
//	@Tags			device-identity
//	@Produce		json
//	@Param			id	path		int	true	"激活码 ID"
//	@Success		200	{object}	ginx.Response{data=model.ActivationCodeListItem}
//	@Failure		404	{object}	ginx.Response
//	@Failure		409	{object}	ginx.Response
//	@Router			/api/platform/v1/device-activation-codes/{id}/revoke [post]
func (h *Handler) Revoke(c *gin.Context) {
	ctx := ginx.Wrap(c)

	id, ok := parseIDParam(ctx, "id")
	if !ok {
		return
	}
	item, err := h.svc.Revoke(ctx.Request.Context(), id)
	if err != nil {
		mapError(ctx, err)
		return
	}
	ctx.Success(item)
}

// createdByFromContext 从平台端 Claims 解析操作人 ID（可选）。
func createdByFromContext(c *gin.Context) *uint64 {
	claims, ok := auth.GetPlatformClaims(c)
	if !ok {
		return nil
	}
	id, err := strconv.ParseUint(claims.Subject, 10, 64)
	if err != nil {
		return nil
	}
	return &id
}

// parseIDParam 解析正整数 path 参数，失败时直接写 400 响应。
func parseIDParam(c *ginx.Context, name string) (uint64, bool) {
	id, err := strconv.ParseUint(c.Param(name), 10, 64)
	if err != nil || id == 0 {
		c.FailWith(http.StatusBadRequest, "invalid "+name)
		return 0, false
	}
	return id, true
}
