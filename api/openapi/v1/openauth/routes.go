package openauth

import (
	"github.com/gin-gonic/gin"

	"dms-server-api/internal/auth"
	"dms-server-api/modules/openauth/service"
)

// RegisterRoutes 在 root 上注册 /open/oauth/token 端点（不带 v1 前缀）。
// 文档明确 OAuth2 token 端点独立于版本号。
func RegisterRoutes(root *gin.Engine, jwt *auth.Manager) {
	svc := service.New(jwt)
	h := New(svc)

	g := root.Group("/open/oauth")
	g.POST("/token", h.Token)
}
