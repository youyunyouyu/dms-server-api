// Package shop 是门店业务模块。
//
// 被 Merchant API（/api/merchant/v1）调用，所有查询都带 merchant_id 数据隔离条件。
package shop

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/youyun/dms-server-api/modules/shop/handler"
	"github.com/youyun/dms-server-api/modules/shop/repository"
	"github.com/youyun/dms-server-api/modules/shop/service"
)

// RegisterRoutes 在 parent group 上注册 /shops CRUD 路由。
//
// parent 必须已挂好 Authenticate + MerchantContext 中间件。
func RegisterRoutes(parent *gin.RouterGroup, db *gorm.DB) {
	var repo *repository.Repository
	if db != nil {
		repo = repository.New(db)
	}
	svc := service.New(repo)
	h := handler.New(svc)

	g := parent.Group("/shops")
	{
		g.POST("", h.CreateShop)
		g.GET("", h.ListShops)
		g.GET("/:id", h.GetShop)
		g.PUT("/:id", h.UpdateShop)
		g.DELETE("/:id", h.DeleteShop)
	}
}
