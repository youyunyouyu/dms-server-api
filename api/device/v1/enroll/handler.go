// Package enroll 是设备端的激活码注册接入层。
//
// URL：POST /api/device/v1/enroll（免认证）
//
// 设计要点：
//   - 本包只负责 HTTP 协议相关工作；业务逻辑位于 modules/deviceidentity/service。
package enroll

import (
	"github.com/gin-gonic/gin"

	devhttpx "dms-server-api/api/device/v1/internal/httpx"
	"dms-server-api/modules/deviceidentity/model"
	"dms-server-api/modules/deviceidentity/service"
	"dms-server-api/pkg/ginx"
)

// Handler 封装设备激活码注册接口。
type Handler struct {
	svc *service.EnrollmentService
}

// New 通过构造函数注入 Service。
func New(svc *service.EnrollmentService) *Handler {
	return &Handler{svc: svc}
}

// Enroll POST /api/device/v1/enroll（免认证）
//
//	@Summary		设备激活码注册
//	@Description	一次性激活码 + Ed25519 公钥注册设备，返回 MID 与 key_id（不返回长期令牌）。
//	@Tags			device-identity
//	@Accept			json
//	@Produce		json
//	@Param			req	body		model.EnrollRequest	true	"注册请求"
//	@Success		200	{object}	ginx.Response{data=model.EnrollResponse}
//	@Failure		400	{object}	ginx.Response
//	@Failure		409	{object}	ginx.Response
//	@Failure		503	{object}	ginx.Response
//	@Router			/api/device/v1/enroll [post]
func (h *Handler) Enroll(c *gin.Context) {
	ctx := ginx.Wrap(c)

	var req model.EnrollRequest
	if !ctx.DecodeJSON(&req) {
		return
	}

	resp, err := h.svc.Enroll(ctx.Request.Context(), req)
	if err != nil {
		devhttpx.MapIdentityError(ctx, err)
		return
	}

	ctx.Success(resp)
}
