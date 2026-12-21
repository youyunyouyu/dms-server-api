// Package merchant 是商家 self-service 业务模块。
//
// 被 Merchant API（/api/merchant/v1）的 protected 路由组调用。
// 依赖 merchant_id 已由 MerchantContext 中间件注入 gin.Context。
package merchant

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/youyun/dms-server-api/modules/merchant/handler"
	"github.com/youyun/dms-server-api/modules/merchant/repository"
	"github.com/youyun/dms-server-api/modules/merchant/service"
)

// RegisterRoutes 在 parent group 上注册 /profile 和 /members 路由。
//
// parent 必须已挂好 Authenticate(jwt, "merchant-api") + MerchantContext 中间件，
// 这样 Handler 可以从 context 里拿到 merchant_id。
func RegisterRoutes(parent *gin.RouterGroup, db *gorm.DB) {
	var repo *repository.Repository
	if db != nil {
		repo = repository.New(db)
	}
	svc := service.New(repo)
	h := handler.New(svc)

	parent.GET("/profile", h.GetProfile)
	parent.PUT("/profile", h.UpdateProfile)

	parent.GET("/members", h.ListMembers)
	parent.POST("/members", h.AddMember)
	parent.PUT("/members/:id", h.UpdateMember)
	parent.DELETE("/members/:id", h.RemoveMember)
}
