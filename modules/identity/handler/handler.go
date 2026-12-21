// Package handler 封装 identity 模块的 HTTP Handler。
package handler

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/youyun/dms-server-api/internal/auth"
	identitymodel "github.com/youyun/dms-server-api/modules/identity/model"
	"github.com/youyun/dms-server-api/modules/identity/service"
	"github.com/youyun/dms-server-api/pkg/response"
)

// Handler 封装 identity 模块的 HTTP Handler。
type Handler struct {
	svc *service.Service
}

// New 构造 Handler。
func New(svc *service.Service) *Handler {
	return &Handler{svc: svc}
}

// Login 处理 POST /auth/login。
//
//	@Summary		用户登录（平台端 / 商家端）
//	@Description	邮箱 + 密码登录，返回 access_token + refresh_token。
//	@Tags			identity
//	@Accept			json
//	@Produce		json
//	@Param			req	body		identitymodel.LoginRequest	true	"登录请求"
//	@Success		200	{object} response.Response{data=auth.TokenPair}
//	@Failure		400	{object} response.Response
//	@Failure		401	{object} response.Response
//	@Failure		403	{object} response.Response
//	@Router			/api/platform/v1/auth/login [post]
//	@Router			/api/merchant/v1/auth/login [post]
func (h *Handler) Login(c *gin.Context) {
	var req identitymodel.LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, http.StatusBadRequest, err.Error())
		return
	}
	// audience 由 routes.go 绑定时确定，从 context 里拿
	audience := c.GetString("_target_audience")

	tokens, err := h.svc.Login(c.Request.Context(), req.Email, req.Password, audience)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrInvalidCredential):
			response.Error(c, http.StatusUnauthorized, http.StatusUnauthorized, err.Error())
		case errors.Is(err, service.ErrUserNotBound):
			response.Error(c, http.StatusForbidden, http.StatusForbidden, err.Error())
		default:
			response.Fail(c, err)
		}
		return
	}
	response.OK(c, tokens)
}

// Refresh 处理 POST /auth/refresh。
//
//	@Summary		刷新 Token
//	@Description	用 refresh_token 换取新的 access_token + refresh_token。
//	@Tags			identity
//	@Accept			json
//	@Produce		json
//	@Param			req	body		identitymodel.RefreshRequest	true	"刷新请求"
//	@Success		200	{object} response.Response{data=auth.TokenPair}
//	@Failure		400	{object} response.Response
//	@Failure		401	{object} response.Response
//	@Router			/api/platform/v1/auth/refresh [post]
//	@Router			/api/merchant/v1/auth/refresh [post]
func (h *Handler) Refresh(c *gin.Context) {
	var req identitymodel.RefreshRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, http.StatusBadRequest, err.Error())
		return
	}
	audience := c.GetString("_target_audience")

	tokens, err := h.svc.Refresh(req.RefreshToken, audience)
	if err != nil {
		if errors.Is(err, service.ErrRefreshInvalid) {
			response.Error(c, http.StatusUnauthorized, http.StatusUnauthorized, err.Error())
			return
		}
		response.Fail(c, err)
		return
	}
	response.OK(c, tokens)
}

// Logout 处理 POST /auth/logout（需认证）。
//
//	@Summary		登出
//	@Description	使当前 Token 失效。
//	@Tags			identity
//	@Produce		json
//	@Success		200	{object}	response.Response
//	@Failure		401	{object}	response.Response
//	@Router			/api/platform/v1/auth/logout [post]
//	@Router			/api/merchant/v1/auth/logout [post]
func (h *Handler) Logout(c *gin.Context) {
	p, err := auth.GetPrincipal(c)
	if err != nil {
		response.Error(c, http.StatusUnauthorized, http.StatusUnauthorized, "unauthenticated")
		return
	}
	if err := h.svc.Logout(c.Request.Context(), p.ID); err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, nil)
}

// Me 处理 GET /auth/me（需认证）。
//
//	@Summary		获取当前登录用户信息
//	@Description	返回当前 Token 对应的用户基本信息。
//	@Tags			identity
//	@Produce		json
//	@Success		200	{object}	response.Response{data=identitymodel.MeResponse}
//	@Failure		401	{object}	response.Response
//	@Router			/api/platform/v1/auth/me [get]
//	@Router			/api/merchant/v1/auth/me [get]
func (h *Handler) Me(c *gin.Context) {
	p, err := auth.GetPrincipal(c)
	if err != nil {
		response.Error(c, http.StatusUnauthorized, http.StatusUnauthorized, "unauthenticated")
		return
	}
	me, err := h.svc.Me(c.Request.Context(), p)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, me)
}
