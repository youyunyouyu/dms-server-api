package roles

import (
	"github.com/gin-gonic/gin"

	authmw "dms-server-api/internal/middleware/auth"
	"dms-server-api/internal/permission"
)

// RegisterRoutes 在 parent（/api/platform/v1）上注册只读角色路由。
//
//	GET /roles
//	GET /roles/:id
//
// 角色接口挂权限校验，未认证或无权时分别返回 401 / 403。
func RegisterRoutes(parent *gin.RouterGroup, az *permission.Authorizer) {
	h := New(az)

	g := parent.Group("/roles")
	g.GET("", authmw.RequirePlatformPermission(az, "role:list"), h.List)
	g.GET("/:id", authmw.RequirePlatformPermission(az, "role:detail"), h.Get)
}
