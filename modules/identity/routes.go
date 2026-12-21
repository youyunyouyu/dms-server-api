// Package identity 是认证业务模块。
//
// 职责：登录 / 登出 / 刷新 / me。
// 被 platform API 和 merchant API 共用，通过 audience 区分签发的 Token，
// 商家端额外通过 MerchantResolver 写入 merchant_id 到 Principal。
package identity

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/youyun/dms-server-api/internal/auth"
	"github.com/youyun/dms-server-api/internal/middleware"
	"github.com/youyun/dms-server-api/modules/identity/handler"
	"github.com/youyun/dms-server-api/modules/identity/service"
	userrepo "github.com/youyun/dms-server-api/modules/user/repository"
)

// RegisterRoutes 在 parent group 上注册 /auth/* 路由（平台端 / 无 merchant_id 变体）。
// audience 是签发 Token 时写入的 aud claim（如 "platform-api"）。
func RegisterRoutes(parent *gin.RouterGroup, jwt *auth.Manager, db *gorm.DB, audience string) {
	var repo *userrepo.Repository
	if db != nil {
		repo = userrepo.New(db)
	}
	svc := service.New(jwt, repo)
	registerIdentityHandlers(parent, svc, jwt, audience)
}

// RegisterMerchantRoutes 在 parent group 上注册 /auth/* 路由（商家端 / 带 merchant_id 解析）。
// resolver 用于登录时根据 userID 解析 merchantID，写入 Token 的 Principal.MerchantID。
func RegisterMerchantRoutes(parent *gin.RouterGroup, jwt *auth.Manager, db *gorm.DB, resolver service.MerchantResolver) {
	var repo *userrepo.Repository
	if db != nil {
		repo = userrepo.New(db)
	}
	svc := service.NewMerchant(jwt, repo, resolver)
	registerIdentityHandlers(parent, svc, jwt, auth.AudienceMerchant)
}

// registerIdentityHandlers 内部公共注册函数。
func registerIdentityHandlers(parent *gin.RouterGroup, svc *service.Service, jwt *auth.Manager, audience string) {
	h := handler.New(svc)

	authGroup := parent.Group("/auth")
	authGroup.Use(targetAudience(audience))

	// 免认证
	authGroup.POST("/login", h.Login)
	authGroup.POST("/refresh", h.Refresh)

	// 需认证（audience 自动匹配）
	authGroup.Use(middleware.Authenticate(jwt, audience))
	authGroup.POST("/logout", h.Logout)
	authGroup.GET("/me", h.Me)
}

// targetAudience 把 audience 写入 gin.Context，供 handler 取出。
func targetAudience(audience string) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Set("_target_audience", audience)
		c.Next()
	}
}
