// Package openauth 是开放 API 的 OAuth2 认证接入层。
//
// URL 前缀：/open/oauth（不带版本号，文档 §8.1 明确）
//
// 设计要点：
//   - OAuth2 Client Credentials（RFC 6749 §4.4）
//   - 本包只负责 HTTP 协议相关工作；业务逻辑位于 modules/openauth/service。
//   - 主体类型 application，Token Audience = "open-api"。
package openauth

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	openmodel "dms-server-api/modules/openauth/model"
	"dms-server-api/modules/openauth/service"
	"dms-server-api/pkg/response"
)

// Handler 封装开放 API OAuth2 令牌端点的 HTTP Handler。
type Handler struct {
	svc *service.Service
}

// New 通过构造函数注入 Service。
func New(svc *service.Service) *Handler { return &Handler{svc: svc} }

// Token POST /open/oauth/token
// OAuth2 Client Credentials 令牌端点。
//
//	@Summary		OAuth2 令牌端点
//	@Description	通过 client_id + client_secret 获取 open-api access_token（Client Credentials 模式）。
//	@Tags			open-auth
//	@Accept			json
//	@Produce		json
//	@Param			req	body		openmodel.TokenRequest	true	"令牌请求"
//	@Success		200	{object}	response.Response{data=openmodel.TokenResponse}
//	@Failure		400	{object}	response.Response
//	@Failure		401	{object}	response.Response
//	@Failure		403	{object}	response.Response
//	@Router			/open/oauth/token [post]
func (h *Handler) Token(c *gin.Context) {
	var req openmodel.TokenRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, http.StatusBadRequest, err.Error())
		return
	}
	resp, err := h.svc.IssueToken(c.Request.Context(), req)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrInvalidClient):
			response.Error(c, http.StatusUnauthorized, http.StatusUnauthorized, err.Error())
		case errors.Is(err, service.ErrScopeNotAllowed):
			response.Error(c, http.StatusForbidden, http.StatusForbidden, err.Error())
		default:
			response.Fail(c, err)
		}
		return
	}
	response.OK(c, resp)
}
