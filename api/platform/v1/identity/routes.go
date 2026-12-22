// Package identity 的平台端路由注册。
package identity

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"dms-server-api/internal/auth"
	"dms-server-api/internal/middleware"
	"dms-server-api/modules/identity/service"
	userrepo "dms-server-api/modules/user/repository"
)

// RegisterRoutes 在 parent（/api/platform/v1）上注册平台端 /auth/* 路由。
//
//	POST /auth/login     ← 免认证
//	POST /auth/refresh   ← 免认证
//	POST /auth/logout    ← platform-api 认证
//	GET  /auth/me        ← platform-api 认证
//
// db 为 nil 时 repo 也为 nil，Service 各方法返回 ErrServiceUnavailable，不 panic。
func RegisterRoutes(parent *gin.RouterGroup, jwt *auth.Manager, db *gorm.DB) {
	var repo *userrepo.Repository
	if db != nil {
		repo = userrepo.New(db)
	}
	svc := service.New(jwt, repo)
	h := New(svc, auth.AudiencePlatform)

	authGroup := parent.Group("/auth")

	// 免认证
	authGroup.POST("/login", h.Login)
	authGroup.POST("/refresh", h.Refresh)

	// 需认证（audience 自动匹配）
	authGroup.Use(middleware.Authenticate(jwt, auth.AudiencePlatform))
	authGroup.POST("/logout", h.Logout)
	authGroup.GET("/me", h.Me)
}
