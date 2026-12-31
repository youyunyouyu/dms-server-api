package auth

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"dms-server-api/internal/auth"
	"dms-server-api/internal/middleware"
	"dms-server-api/internal/permission"
	"dms-server-api/modules/identity/service"
	merchantrepo "dms-server-api/modules/merchant/repository"
	merchantsvc "dms-server-api/modules/merchant/service"
	userrepo "dms-server-api/modules/user/repository"
)

// RegisterRoutes 在 parent（/api/merchant/v1）上注册本业务模块的路由。
//
//	POST /auth/login     ← 免认证（登录时解析 merchant_id 写入 Token）
//	POST /auth/refresh   ← 免认证
//	POST /auth/logout    ← merchant-api 认证
//	GET  /auth/me        ← merchant-api 认证
//	GET  /auth/profile   ← merchant-api 认证（返回 role / permissions / menus）
//
// db 为 nil 时 repo / resolver 也为 nil，Service 各方法返回 ErrServiceUnavailable，不 panic。
func RegisterRoutes(parent *gin.RouterGroup, jwt *auth.Manager, db *gorm.DB, az *permission.Authorizer) {
	var repo *userrepo.Repository
	var resolver service.MerchantResolver
	if db != nil {
		repo = userrepo.New(db)
		mrepo := merchantrepo.New(db)
		resolver = merchantsvc.New(mrepo) // merchant.Service 本身就是 MerchantResolver
	}
	svc := service.NewMerchant(jwt, repo, resolver)
	h := New(svc, auth.AudienceMerchant, az)

	authGroup := parent.Group("/auth")

	// 免认证
	authGroup.POST("/login", h.Login)
	authGroup.POST("/refresh", h.Refresh)

	// 需认证（audience 自动匹配）
	authGroup.Use(middleware.Authenticate(jwt, auth.AudienceMerchant))
	authGroup.POST("/logout", h.Logout)
	authGroup.GET("/me", h.Me)
	authGroup.GET("/profile", h.Profile)
}
