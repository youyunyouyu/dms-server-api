// Package handler 封装 openauth 模块 HTTP Handler。
package handler

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	openmodel "github.com/youyun/dms-server-api/modules/openauth/model"
	"github.com/youyun/dms-server-api/modules/openauth/service"
	"github.com/youyun/dms-server-api/pkg/response"
)

// Handler 封装 openauth 模块 HTTP Handler。
type Handler struct {
	svc *service.Service
}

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
