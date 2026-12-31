package users

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"dms-server-api/internal/permission"
	"dms-server-api/modules/user/repository"
	"dms-server-api/modules/user/service"
)

// RegisterRoutes 在 parent（/api/platform/v1）上注册 /users CRUD 路由。
//
// db 为 nil 时，repo 也为 nil → Service 各方法返回 ErrServiceUnavailable
// → Handler 映射为 503，不 panic。
// az 用于用户角色变更后重建 Casbin g 策略（nil 时同步失败，返回 503）。
func RegisterRoutes(parent *gin.RouterGroup, db *gorm.DB, az *permission.Authorizer) {
	var repo *repository.Repository
	if db != nil {
		repo = repository.New(db)
	}
	h := New(service.New(repo), az)

	g := parent.Group("/users")
	g.POST("", h.Create)
	g.GET("", h.List)
	g.GET("/:id", h.Get)
	g.PUT("/:id", h.Update)
	g.DELETE("/:id", h.Delete)
}
