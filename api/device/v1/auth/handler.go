// Package auth 是设备端的认证接入层。
//
// URL 前缀：/api/device/v1/auth
//
// 职责：
//   - 密码登录 / 刷新 / 登出（modules/deviceauth/service）
//   - Ed25519 挑战应答 / 验签换 Token（modules/deviceidentity/service）
//   - 生成测试用签名（modules/deviceidentity/service，不存储私钥）
//
// 设计要点：
//   - login / refresh / challenge / verify / sign 免认证，logout 需 device-api 认证。
//   - Device Token Audience = "device-api"，与 platform / merchant 完全隔离。
package auth

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	internalauth "dms-server-api/internal/auth"
	deviceauthmodel "dms-server-api/modules/deviceauth/model"
	deviceauthservice "dms-server-api/modules/deviceauth/service"
	"dms-server-api/modules/deviceidentity/model"
	identityservice "dms-server-api/modules/deviceidentity/service"
	"dms-server-api/pkg/response"

	devhttpx "dms-server-api/api/device/v1/internal/httpx"
)

// Handler 封装设备端认证接口的 HTTP Handler。
type Handler struct {
	login     *deviceauthservice.Service
	challenge *identityservice.AuthService
	keyPair   *identityservice.KeyPairService
}

// New 通过构造函数注入 Service。
func New(
	login *deviceauthservice.Service,
	challenge *identityservice.AuthService,
	keyPair *identityservice.KeyPairService,
) *Handler {
	return &Handler{login: login, challenge: challenge, keyPair: keyPair}
}

// Login POST /api/device/v1/auth/login
//
//	@Summary		设备登录
//	@Description	设备用 mid + device_password_hash 登录，返回 device-api audience token。
//	@Tags			device-auth
//	@Accept			json
//	@Produce		json
//	@Param			req	body		deviceauthmodel.DeviceLoginRequest	true	"设备登录请求"
//	@Success		200	{object} response.Response{data=auth.TokenPair}
//	@Failure		400	{object}	response.Response
//	@Failure		401	{object}	response.Response
//	@Failure		403	{object}	response.Response
//	@Failure		503	{object}	response.Response
//	@Router			/api/device/v1/auth/login [post]
func (h *Handler) Login(c *gin.Context) {
	var req deviceauthmodel.DeviceLoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, http.StatusBadRequest, err.Error())
		return
	}
	tokens, err := h.login.Login(c.Request.Context(), req)
	if err != nil {
		switch {
		case errors.Is(err, deviceauthservice.ErrInvalidCredential):
			response.Error(c, http.StatusUnauthorized, http.StatusUnauthorized, err.Error())
		case errors.Is(err, deviceauthservice.ErrDeviceDisabled):
			response.Error(c, http.StatusForbidden, http.StatusForbidden, err.Error())
		case errors.Is(err, deviceauthservice.ErrServiceUnavailable):
			response.Error(c, http.StatusServiceUnavailable, http.StatusServiceUnavailable, err.Error())
		default:
			response.Fail(c, err)
		}
		return
	}
	response.OK(c, tokens)
}

// Refresh POST /api/device/v1/auth/refresh
//
//	@Summary		设备刷新 Token
//	@Description	用 refresh_token 换取新的 device-api access_token。
//	@Tags			device-auth
//	@Accept			json
//	@Produce		json
//	@Param			req	body		deviceauthmodel.DeviceRefreshRequest	true	"刷新请求"
//	@Success		200	{object} response.Response{data=auth.TokenPair}
//	@Failure		400	{object}	response.Response
//	@Failure		401	{object}	response.Response
//	@Router			/api/device/v1/auth/refresh [post]
func (h *Handler) Refresh(c *gin.Context) {
	var req deviceauthmodel.DeviceRefreshRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, http.StatusBadRequest, err.Error())
		return
	}
	tokens, err := h.login.Refresh(req.RefreshToken)
	if err != nil {
		if errors.Is(err, deviceauthservice.ErrRefreshInvalid) {
			response.Error(c, http.StatusUnauthorized, http.StatusUnauthorized, err.Error())
			return
		}
		response.Fail(c, err)
		return
	}
	response.OK(c, tokens)
}

// Logout POST /api/device/v1/auth/logout（需 device-api 认证）
//
//	@Summary		设备登出
//	@Description	使当前设备 Token 失效。
//	@Tags			device-auth
//	@Produce		json
//	@Success		200	{object}	response.Response
//	@Failure		401	{object}	response.Response
//	@Router			/api/device/v1/auth/logout [post]
func (h *Handler) Logout(c *gin.Context) {
	claims, ok := internalauth.GetDeviceClaims(c)
	if !ok {
		response.Error(c, http.StatusUnauthorized, http.StatusUnauthorized, "unauthenticated")
		return
	}
	if err := h.login.Logout(claims); err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, nil)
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
func (h *Handler) Challenge(c *gin.Context) {
	var req model.ChallengeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, http.StatusBadRequest, err.Error())
		return
	}

	resp, err := h.challenge.CreateChallenge(c.Request.Context(), req)
	if err != nil {
		devhttpx.MapIdentityError(c, err)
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
func (h *Handler) Verify(c *gin.Context) {
	var req model.VerifyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, http.StatusBadRequest, err.Error())
		return
	}

	tokens, err := h.challenge.VerifyChallenge(c.Request.Context(), req)
	if err != nil {
		devhttpx.MapIdentityError(c, err)
		return
	}
	response.OK(c, model.VerifyResponse{
		AccessToken: tokens.AccessToken,
		TokenType:   tokens.TokenType,
		ExpiresIn:   tokens.ExpiresIn,
	})
}

// Sign POST /api/device/v1/auth/sign（免认证，测试用）
//
//	@Summary		生成 /auth/verify 所需签名（测试用）
//	@Description	上传 mid / key_id / nonce 与私钥，返回 Base64 签名。私钥仅参与计算，服务端不存储。
//	@Tags			device-identity
//	@Accept			json
//	@Produce		json
//	@Param			req	body		model.SignRequest	true	"签名请求"
//	@Success		200	{object}	response.Response{data=model.SignResponse}
//	@Failure		400	{object}	response.Response
//	@Router			/api/device/v1/auth/sign [post]
func (h *Handler) Sign(c *gin.Context) {
	var req model.SignRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, http.StatusBadRequest, err.Error())
		return
	}

	resp, err := h.keyPair.Sign(req)
	if err != nil {
		devhttpx.MapIdentityError(c, err)
		return
	}
	response.OK(c, resp)
}
