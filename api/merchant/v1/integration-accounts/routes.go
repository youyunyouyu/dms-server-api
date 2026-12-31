package integrationaccounts

import (
	"github.com/gin-gonic/gin"

	authmw "dms-server-api/internal/middleware/auth"
	"dms-server-api/internal/permission"
	"dms-server-api/modules/integration/service"
)

// RegisterRoutes 在 parent group 上注册账号绑定路由。
//
// parent 必须已挂好商家认证 + MerchantContext 中间件。
func RegisterRoutes(parent *gin.RouterGroup, svc *service.Service, az *permission.Authorizer) {
	h := New(svc)
	g := parent.Group("/integration-accounts")
	g.POST("", authmw.RequireMerchantPermission(az, "integration:create"), h.Bind)
	g.GET("/:id", authmw.RequireMerchantPermission(az, "integration:list"), h.Get)
	g.DELETE("/:id", authmw.RequireMerchantPermission(az, "integration:delete"), h.Unbind)
}
