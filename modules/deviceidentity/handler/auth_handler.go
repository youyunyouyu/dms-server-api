package handler

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/youyun/dms-server-api/internal/auth"
	"github.com/youyun/dms-server-api/modules/deviceidentity/model"
	"github.com/youyun/dms-server-api/modules/deviceidentity/service"
	"github.com/youyun/dms-server-api/pkg/response"
)

// AuthHandler 处理设备 Challenge-Response 认证接口。
type AuthHandler struct {
	svc *service.AuthService
}

// NewAuthHandler 通过构造函数注入 Service。
func NewAuthHandler(svc *service.AuthService) *AuthHandler {
	return &AuthHandler{svc: svc}
}

// Challenge POST /api/device/v1/auth/challenge（免认证）
//
//	@Summary		获取设备认证 Challenge
//	@Description	下发一次性 nonce，Redis 保存 mid / key_id / purpose 绑定信息，TTL 默认 60s。
//	@Tags			device-identity
//	@Accept			json
//	@Produce		json
//	@Param			req	body		model.ChallengeRequest	true	"Challenge 请求"
//	@Success		200	{object}	response.Response{data=model.ChallengeResponse}
//	@Failure		400	{object}	response.Response
//	@Failure		401	{object}	response.Response
//	@Failure		503	{object}	response.Response
//	@Router			/api/device/v1/auth/challenge [post]
func (h *AuthHandler) Challenge(c *gin.Context) {
	var req model.ChallengeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, http.StatusBadRequest, err.Error())
		return
	}

	resp, err := h.svc.CreateChallenge(c.Request.Context(), req)
	if err != nil {
		mapError(c, err)
		return
	}
	response.OK(c, resp)
}

// Verify POST /api/device/v1/auth/verify（免认证）
//
//	@Summary		提交签名换取设备 JWT
//	@Description	验证 Ed25519 签名后原子消费 Challenge，签发 device-api audience 的 Token。
//	@Tags			device-identity
//	@Accept			json
//	@Produce		json
//	@Param			req	body		model.VerifyRequest	true	"验签请求"
//	@Success		200	{object}	response.Response{data=model.VerifyResponse}
//	@Failure		400	{object}	response.Response
//	@Failure		401	{object}	response.Response
//	@Failure		503	{object}	response.Response
//	@Router			/api/device/v1/auth/verify [post]
func (h *AuthHandler) Verify(c *gin.Context) {
	var req model.VerifyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, http.StatusBadRequest, err.Error())
		return
	}

	tokens, err := h.svc.VerifyChallenge(c.Request.Context(), req)
	if err != nil {
		mapError(c, err)
		return
	}
	response.OK(c, model.VerifyResponse{
		AccessToken: tokens.AccessToken,
		TokenType:   tokens.TokenType,
		ExpiresIn:   tokens.ExpiresIn,
	})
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
