// Package integrationaccounts 是商家管理端的第三方账号绑定接入层。
//
// URL 前缀：/api/merchant/v1/integration-accounts
//
// 只负责 HTTP 协议；绑定/解绑/验证逻辑在 modules/integration/service。
package integrationaccounts

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"dms-server-api/modules/integration/model"
	"dms-server-api/modules/integration/service"
	"dms-server-api/pkg/ginx"
)

// Handler 账号绑定接口。
type Handler struct {
	svc *service.Service
}

// New 构造 Handler。
func New(svc *service.Service) *Handler { return &Handler{svc: svc} }

// Bind POST /integration-accounts
//
//	@Summary		绑定第三方账号
//	@Description	用 appId/appSecret 验证并绑定彩云卷账号，成功后可同步设备。
//	@Tags			integration
//	@Accept			json
//	@Produce		json
//	@Param			req	body		model.BindAccountRequest	true	"绑定请求"
//	@Success		200	{object}	ginx.Response{data=model.AccountResponse}
//	@Failure		400	{object}	ginx.Response
//	@Failure		409	{object}	ginx.Response
//	@Router			/api/merchant/v1/integration-accounts [post]
func (h *Handler) Bind(c *gin.Context) {
	ctx := ginx.Wrap(c)

	merchantID, ok := merchantIDFromContext(ctx)
	if !ok {
		ctx.FailWith(http.StatusInternalServerError, "merchant context missing")
		return
	}
	var req model.BindAccountRequest
	if !ctx.DecodeJSON(&req) {
		return
	}
	account, err := h.svc.BindAccount(ctx.Request.Context(), merchantID, req)
	if err != nil {
		mapError(ctx, err)
		return
	}
	ctx.Success(account)
}

// Get GET /integration-accounts/:id
//
//	@Summary		查询账号绑定
//	@Tags			integration
//	@Produce		json
//	@Param			id	path		int	true	"绑定 ID"
//	@Success		200	{object}	ginx.Response{data=model.AccountResponse}
//	@Failure		404	{object}	ginx.Response
//	@Router			/api/merchant/v1/integration-accounts/{id} [get]
func (h *Handler) Get(c *gin.Context) {
	ctx := ginx.Wrap(c)

	merchantID, ok := merchantIDFromContext(ctx)
	if !ok {
		ctx.FailWith(http.StatusInternalServerError, "merchant context missing")
		return
	}
	id, err := strconv.ParseUint(ctx.Param("id"), 10, 64)
	if err != nil {
		ctx.FailWith(http.StatusBadRequest, "invalid account id")
		return
	}
	account, err := h.svc.GetAccount(ctx.Request.Context(), merchantID, id)
	if err != nil {
		mapError(ctx, err)
		return
	}
	ctx.Success(account)
}

// Unbind DELETE /integration-accounts/:id
//
//	@Summary		解绑第三方账号
//	@Description	解绑后停止同步；历史订单/收益数据保留。
//	@Tags			integration
//	@Produce		json
//	@Param			id	path		int	true	"绑定 ID"
//	@Success		200	{object}	ginx.Response
//	@Failure		404	{object}	ginx.Response
//	@Router			/api/merchant/v1/integration-accounts/{id} [delete]
func (h *Handler) Unbind(c *gin.Context) {
	ctx := ginx.Wrap(c)

	merchantID, ok := merchantIDFromContext(ctx)
	if !ok {
		ctx.FailWith(http.StatusInternalServerError, "merchant context missing")
		return
	}
	id, err := strconv.ParseUint(ctx.Param("id"), 10, 64)
	if err != nil {
		ctx.FailWith(http.StatusBadRequest, "invalid account id")
		return
	}
	if err := h.svc.UnbindAccount(ctx.Request.Context(), merchantID, id); err != nil {
		mapError(ctx, err)
		return
	}
	ctx.Success(nil)
}

func merchantIDFromContext(c *ginx.Context) (uint64, bool) {
	v, ok := c.Get("merchant_id")
	if !ok {
		return 0, false
	}
	id, ok := v.(uint64)
	return id, ok
}
