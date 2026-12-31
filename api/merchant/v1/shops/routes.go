package shops

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	authmw "dms-server-api/internal/middleware/auth"
	"dms-server-api/internal/permission"
	"dms-server-api/modules/shop/repository"
	"dms-server-api/modules/shop/service"
)

// RegisterRoutes 在 parent group 上注册 /shops CRUD 路由。
//
// parent 必须已挂好 Authenticate(jwt, merchant-api) + MerchantContext 中间件。
//
// db 为 nil 时，repo 也为 nil → Service 各方法返回 ErrServiceUnavailable
// → Handler 映射为 503，不 panic。
func RegisterRoutes(parent *gin.RouterGroup, db *gorm.DB, az *permission.Authorizer) {
	var repo *repository.Repository
	if db != nil {
		repo = repository.New(db)
	}
	h := New(service.New(repo))

	g := parent.Group("/shops")
	g.POST("", authmw.RequireMerchantPermission(az, "shop:create"), h.Create)
	g.GET("", authmw.RequireMerchantPermission(az, "shop:list"), h.List)
	g.GET("/:id", authmw.RequireMerchantPermission(az, "shop:detail"), h.Get)
	g.PUT("/:id", authmw.RequireMerchantPermission(az, "shop:update"), h.Update)
	g.DELETE("/:id", authmw.RequireMerchantPermission(az, "shop:delete"), h.Delete)
}
