// Package merchant 的商家端路由注册。
package merchant

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"dms-server-api/modules/merchant/repository"
	"dms-server-api/modules/merchant/service"
)

// RegisterRoutes 在 parent group 上注册 /profile 和 /members 路由。
//
// parent 必须已挂好 Authenticate(jwt, merchant-api) + MerchantContext 中间件，
// 这样 Handler 可以从 context 里拿到 merchant_id。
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

	parent.GET("/profile", h.GetProfile)
	parent.PUT("/profile", h.UpdateProfile)

	parent.GET("/members", h.ListMembers)
	parent.POST("/members", h.AddMember)
	parent.PUT("/members/:id", h.UpdateMember)
	parent.DELETE("/members/:id", h.RemoveMember)
}
