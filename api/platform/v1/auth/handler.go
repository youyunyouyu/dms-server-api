// Package auth 是平台管理端的身份认证接入层。
//
// URL 前缀：/api/platform/v1/auth
//
// 设计要点：
//   - 本包只负责 HTTP 协议相关工作；业务逻辑位于 modules/identity/service。
//   - 平台端与商家端共用同一份 Service，通过 audience 区分签发 Token（platform-api）。
//   - audience 由本包路由注册时固定，不再依赖 gin.Context 传递。
//
// 当前状态：平台端认证路由暂未挂载（见 api/platform/v1/routes.go 的 TODO），
// 模块保留完整实现，待启用认证中间件时只需在版本入口调用 RegisterRoutes。
package auth

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"dms-server-api/internal/auth"
	identitymodel "dms-server-api/modules/identity/model"
	"dms-server-api/modules/identity/service"
	"dms-server-api/pkg/response"
)

// Handler 封装平台端身份认证的 HTTP Handler。
type Handler struct {
	svc      *service.Service
	audience string
}

// New 构造 Handler，audience 为本端签发 Token 的 aud claim。
func New(svc *service.Service, audience string) *Handler {
	return &Handler{svc: svc, audience: audience}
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
func (h *Handler) Login(c *gin.Context) {
	var req identitymodel.LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, http.StatusBadRequest, err.Error())
		return
	}

	tokens, err := h.svc.Login(c.Request.Context(), req.Email, req.Password)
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
func (h *Handler) Refresh(c *gin.Context) {
	var req identitymodel.RefreshRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, http.StatusBadRequest, err.Error())
		return
	}

	tokens, err := h.svc.Refresh(req.RefreshToken)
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
func (h *Handler) Logout(c *gin.Context) {
	claims, ok := auth.GetPlatformClaims(c)
	if !ok {
		response.Error(c, http.StatusUnauthorized, http.StatusUnauthorized, "unauthenticated")
		return
	}
	if err := h.svc.Logout(c.Request.Context(), claims.Subject); err != nil {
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
func (h *Handler) Me(c *gin.Context) {
	claims, ok := auth.GetPlatformClaims(c)
	if !ok {
		response.Error(c, http.StatusUnauthorized, http.StatusUnauthorized, "unauthenticated")
		return
	}
	me, err := h.svc.MePlatform(c.Request.Context(), claims)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, me)
}
