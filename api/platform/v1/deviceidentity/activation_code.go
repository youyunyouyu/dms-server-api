// Package deviceidentity 是平台管理端的设备身份治理接入层。
//
// URL 前缀：/api/platform/v1
//
// 职责：
//   - 激活码生成 / 列表 / 详情 / 撤销
//   - 设备凭证查询与吊销、指纹历史、设备启停
//
// 业务逻辑位于 modules/deviceidentity/service。
package deviceidentity

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"dms-server-api/internal/auth"
	"dms-server-api/modules/deviceidentity/model"
	"dms-server-api/modules/deviceidentity/service"
	"dms-server-api/pkg/response"
)

// ActivationCodeHandler 处理平台端激活码管理接口。
type ActivationCodeHandler struct {
	svc *service.ActivationCodeService
}

// NewActivationCodeHandler 通过构造函数注入 Service。
func NewActivationCodeHandler(svc *service.ActivationCodeService) *ActivationCodeHandler {
	return &ActivationCodeHandler{svc: svc}
}

// Generate POST /api/platform/v1/device-activation-codes
//
//	@Summary		批量生成设备激活码
//	@Description	生成后明文一并入库，列表 / 详情接口可随时回查；code_hash 仍用于注册校验。
//	@Tags			device-identity
//	@Accept			json
//	@Produce		json
//	@Param			req	body		model.GenerateActivationCodesRequest	true	"生成请求"
//	@Success		201	{object}	response.Response{data=model.GeneratedActivationCodesResponse}
//	@Failure		400	{object}	response.Response
//	@Router			/api/platform/v1/device-activation-codes [post]
func (h *ActivationCodeHandler) Generate(c *gin.Context) {
	var req model.GenerateActivationCodesRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, http.StatusBadRequest, err.Error())
		return
	}

	resp, err := h.svc.Generate(c.Request.Context(), req, createdByFromContext(c))
	if err != nil {
		mapError(c, err)
		return
	}
	c.JSON(http.StatusCreated, response.Response{
		Code:    http.StatusCreated,
		Message: "created",
		Data:    resp,
	})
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
//	@Success		200			{object}	response.Response{data=model.ListActivationCodesResponse}
//	@Router			/api/platform/v1/device-activation-codes [get]
func (h *ActivationCodeHandler) List(c *gin.Context) {
	page := parseIntDefault(c.Query("page"), 1)
	size := parseIntDefault(c.Query("size"), 10)

	resp, err := h.svc.List(c.Request.Context(), model.ListActivationCodesQuery{
		Status:     c.Query("status"),
		DeviceType: c.Query("device_type"),
		Page:       page,
		Size:       size,
	})
	if err != nil {
		mapError(c, err)
		return
	}
	response.OK(c, resp)
}

// Get GET /api/platform/v1/device-activation-codes/:id
//
//	@Summary		激活码详情（含明文）
//	@Tags			device-identity
//	@Produce		json
//	@Param			id	path		int	true	"激活码 ID"
//	@Success		200	{object}	response.Response{data=model.ActivationCodeListItem}
//	@Failure		404	{object}	response.Response
//	@Router			/api/platform/v1/device-activation-codes/{id} [get]
func (h *ActivationCodeHandler) Get(c *gin.Context) {
	id, ok := parseIDParam(c, "id")
	if !ok {
		return
	}
	item, err := h.svc.Get(c.Request.Context(), id)
	if err != nil {
		mapError(c, err)
		return
	}
	response.OK(c, item)
}

// Revoke POST /api/platform/v1/device-activation-codes/:id/revoke
//
//	@Summary		撤销激活码
//	@Tags			device-identity
//	@Produce		json
//	@Param			id	path		int	true	"激活码 ID"
//	@Success		200	{object}	response.Response{data=model.ActivationCodeListItem}
//	@Failure		404	{object}	response.Response
//	@Failure		409	{object}	response.Response
//	@Router			/api/platform/v1/device-activation-codes/{id}/revoke [post]
func (h *ActivationCodeHandler) Revoke(c *gin.Context) {
	id, ok := parseIDParam(c, "id")
	if !ok {
		return
	}
	item, err := h.svc.Revoke(c.Request.Context(), id)
	if err != nil {
		mapError(c, err)
		return
	}
	response.OK(c, item)
}

// createdByFromContext 从平台端 Principal 解析操作人 ID（可选）。
func createdByFromContext(c *gin.Context) *uint64 {
	p, err := auth.GetPrincipal(c)
	if err != nil {
		return nil
	}
	id, err := strconv.ParseUint(p.ID, 10, 64)
	if err != nil {
		return nil
	}
	return &id
}

// parseIDParam 解析正整数 path 参数，失败时直接写 400 响应。
func parseIDParam(c *gin.Context, name string) (uint64, bool) {
	id, err := strconv.ParseUint(c.Param(name), 10, 64)
	if err != nil || id == 0 {
		response.Error(c, http.StatusBadRequest, http.StatusBadRequest, "invalid "+name)
		return 0, false
	}
	return id, true
}

// parseIntDefault 解析 query 整数，失败时返回默认值。
func parseIntDefault(raw string, def int) int {
	if raw == "" {
		return def
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		return def
	}
	return v
}
