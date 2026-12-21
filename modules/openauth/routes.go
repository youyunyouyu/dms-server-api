// Package openauth 是开放 API OAuth2 认证模块。
//
// 职责：OAuth2 Client Credentials 令牌颁发（/open/oauth/token）。
// 被 Open API 独立路由组调用（不带 /open/v1 前缀）。
//
// 设计要点：
//   - OAuth2 Client Credentials（RFC 6749 §4.4）
//   - 主体类型：application（Principal.Type = "application"）
//   - Token Audience = "open-api"
//   - Principal.Scopes 承载 OAuth scope（devices:read / devices:write / commands:send / orders:read）
package openauth

import (
	"github.com/gin-gonic/gin"

	"github.com/youyun/dms-server-api/internal/auth"
	"github.com/youyun/dms-server-api/modules/openauth/handler"
	"github.com/youyun/dms-server-api/modules/openauth/service"
)

// RegisterRoutes 在 root 上注册 /open/oauth/token 端点（不带 v1 前缀）。
// 文档明确 OAuth2 token 端点独立于版本号。
func RegisterRoutes(root *gin.Engine, jwt *auth.Manager) {
	svc := service.New(jwt)
	h := handler.New(svc)

	g := root.Group("/open/oauth")
	g.POST("/token", h.Token)
}
