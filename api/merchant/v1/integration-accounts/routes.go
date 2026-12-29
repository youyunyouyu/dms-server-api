package integrationaccounts

import (
	"github.com/gin-gonic/gin"

	"dms-server-api/modules/integration/service"
)

// RegisterRoutes 在 parent group 上注册账号绑定路由。
//
// parent 必须已挂好商家认证 + MerchantContext 中间件。
func RegisterRoutes(parent *gin.RouterGroup, svc *service.Service) {
	h := New(svc)
	g := parent.Group("/integration-accounts")
	g.POST("", h.Bind)
	g.GET("/:id", h.Get)
	g.DELETE("/:id", h.Unbind)
}
