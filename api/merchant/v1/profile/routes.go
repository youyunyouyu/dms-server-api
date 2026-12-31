package profile

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	authmw "dms-server-api/internal/middleware/auth"
	"dms-server-api/internal/permission"
	"dms-server-api/modules/merchant/repository"
	"dms-server-api/modules/merchant/service"
)

// RegisterRoutes 在 parent group 上注册本业务模块的路由。
//
// parent 必须已挂好 Authenticate(jwt, merchant-api) + MerchantContext 中间件，
// 这样 Handler 可以从 context 里拿到 merchant_id。
//
//	GET /profile   ← 任意已登录商户成员（自己的资料）
//	PUT /profile   ← 需 profile:update
//
// db 为 nil 时，repo 也为 nil → Service 各方法返回 ErrServiceUnavailable，不 panic。
func RegisterRoutes(parent *gin.RouterGroup, db *gorm.DB, az *permission.Authorizer) {
	var repo *repository.Repository
	if db != nil {
		repo = repository.New(db)
	}
	h := New(service.New(repo))

	parent.GET("/profile", h.GetProfile)
	parent.PUT("/profile", authmw.RequireMerchantPermission(az, "profile:update"), h.UpdateProfile)
}
