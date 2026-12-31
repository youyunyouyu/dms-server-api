package merchants

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"dms-server-api/internal/permission"
	"dms-server-api/modules/merchant/repository"
	"dms-server-api/modules/merchant/service"
)

// RegisterRoutes 在 parent（/api/platform/v1）上注册 /merchants CRUD 路由。
//
// db 为 nil 时，repo 也为 nil → Service 各方法返回 ErrServiceUnavailable
// → Handler 映射为 503，不 panic。
// az 用于创建商户（同时创建店主账号）后重建 Casbin g 策略。
func RegisterRoutes(parent *gin.RouterGroup, db *gorm.DB, az *permission.Authorizer) {
	var repo *repository.Repository
	if db != nil {
		repo = repository.New(db)
	}
	h := New(service.New(repo), az)

	g := parent.Group("/merchants")
	g.POST("", h.Create)
	g.GET("", h.List)
	g.GET("/:id", h.Get)
	g.PUT("/:id", h.Update)
	g.DELETE("/:id", h.Delete)
}
