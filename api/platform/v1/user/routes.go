// Package user 的平台端路由注册。
package user

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"dms-server-api/modules/user/repository"
	"dms-server-api/modules/user/service"
)

// RegisterRoutes 在 parent（/api/platform/v1）上注册 /users CRUD 路由。
//
// db 为 nil 时，repo 也为 nil → Service 各方法返回 ErrServiceUnavailable
// → Handler 映射为 503，不 panic。
func RegisterRoutes(parent *gin.RouterGroup, db *gorm.DB) {
	var repo *repository.Repository
	if db != nil {
		repo = repository.New(db)
	}
	svc := service.New(repo)
	h := New(svc)

	g := parent.Group("/users")
	{
		g.POST("", h.Create)
		g.GET("", h.List)
		g.GET("/:id", h.Get)
		g.PUT("/:id", h.Update)
		g.DELETE("/:id", h.Delete)
	}
}
