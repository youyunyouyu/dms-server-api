// Package shop 的商家端路由注册。
package shop

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"dms-server-api/modules/shop/repository"
	"dms-server-api/modules/shop/service"
)

// RegisterRoutes 在 parent group 上注册 /shops CRUD 路由。
//
// parent 必须已挂好 Authenticate(jwt, merchant-api) + MerchantContext 中间件。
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

	g := parent.Group("/shops")
	{
		g.POST("", h.CreateShop)
		g.GET("", h.ListShops)
		g.GET("/:id", h.GetShop)
		g.PUT("/:id", h.UpdateShop)
		g.DELETE("/:id", h.DeleteShop)
	}
}
