// Package deviceauth 是设备端的设备认证接入层。
//
// URL 前缀：/api/device/v1/auth
//
// 职责：设备登录 / 刷新 / 登出。
//
// 设计要点：
//   - 本包只负责 HTTP 协议相关工作；业务逻辑位于 modules/deviceauth/service。
//   - 设备使用独立身份体系（Principal.Type = "device"），Token Audience = "device-api"。
//   - login / refresh 免认证，logout 需 device-api 认证。
package deviceauth

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"dms-server-api/internal/auth"
	deviceauthmodel "dms-server-api/modules/deviceauth/model"
	"dms-server-api/modules/deviceauth/service"
	"dms-server-api/pkg/response"
)

// Handler 封装设备端认证接口的 HTTP Handler。
type Handler struct {
	svc *service.Service
}

// New 通过构造函数注入 Service。
func New(svc *service.Service) *Handler { return &Handler{svc: svc} }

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
	tokens, err := h.svc.Login(c.Request.Context(), req)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrInvalidCredential):
			response.Error(c, http.StatusUnauthorized, http.StatusUnauthorized, err.Error())
		case errors.Is(err, service.ErrDeviceDisabled):
			response.Error(c, http.StatusForbidden, http.StatusForbidden, err.Error())
		case errors.Is(err, service.ErrServiceUnavailable):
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
	tokens, err := h.svc.Refresh(req.RefreshToken)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrRefreshInvalid):
			response.Error(c, http.StatusUnauthorized, http.StatusUnauthorized, err.Error())
		default:
			response.Fail(c, err)
		}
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
	p, err := auth.GetPrincipal(c)
	if err != nil {
		response.Error(c, http.StatusUnauthorized, http.StatusUnauthorized, "unauthenticated")
		return
	}
	if err := h.svc.Logout(p); err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, nil)
}
