package oauth

import (
	"github.com/gin-gonic/gin"

	"dms-server-api/internal/auth"
	"dms-server-api/modules/openauth/service"
)

// RegisterRoutes 在 root 上注册 /open/oauth/token 端点（不带 v1 前缀）。
//
// OAuth2 token 端点独立于版本号（文档 §8.1），因此本模块的路由前缀
// /open/oauth 直接挂在 engine 上，而不是挂在 /open/v1 分组下。
func RegisterRoutes(root *gin.Engine, jwt *auth.Manager) {
	h := New(service.New(jwt))

	g := root.Group("/open/oauth")
	g.POST("/token", h.Token)
}
