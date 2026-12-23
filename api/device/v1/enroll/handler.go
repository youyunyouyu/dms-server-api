// Package enroll 是设备端的激活码注册接入层。
//
// URL：POST /api/device/v1/enroll（免认证）
//
// 设计要点：
//   - 本包只负责 HTTP 协议相关工作；业务逻辑位于 modules/deviceidentity/service。
package enroll

import (
	"net/http"

	"github.com/gin-gonic/gin"

	devhttpx "dms-server-api/api/device/v1/internal/httpx"
	"dms-server-api/modules/deviceidentity/model"
	"dms-server-api/modules/deviceidentity/service"
	"dms-server-api/pkg/response"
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
//	@Success		201	{object}	response.Response{data=model.EnrollResponse}
//	@Failure		400	{object}	response.Response
//	@Failure		409	{object}	response.Response
//	@Failure		503	{object}	response.Response
//	@Router			/api/device/v1/enroll [post]
func (h *Handler) Enroll(c *gin.Context) {
	var req model.EnrollRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, http.StatusBadRequest, err.Error())
		return
	}

	resp, err := h.svc.Enroll(c.Request.Context(), req)
	if err != nil {
		devhttpx.MapIdentityError(c, err)
		return
	}

	c.JSON(http.StatusCreated, response.Response{
		Code:    http.StatusCreated,
		Message: "registered",
		Data:    resp,
	})
}
