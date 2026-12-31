// Package auth 的平台端路由注册（当前未挂载）。
//
// 说明：平台端认证接口（/api/platform/v1/auth/*）当前被版本入口刻意跳过，
// 因此本文件中的注册不会出现在 gin.Engine.Routes() 中；`make api-check`
// 会把本模块列入「未挂载模块」清单（不会静默忽略）。
package auth

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"dms-server-api/internal/auth"
	"dms-server-api/internal/middleware"
	"dms-server-api/internal/permission"
	"dms-server-api/modules/identity/service"
	userrepo "dms-server-api/modules/user/repository"
)

// RegisterRoutes 在 parent（/api/platform/v1）上注册平台端 /auth/* 路由。
//
//	POST /auth/login     ← 免认证
//	POST /auth/refresh   ← 免认证
//	POST /auth/logout    ← platform-api 认证
//	GET  /auth/me        ← platform-api 认证
//	GET  /auth/profile   ← platform-api 认证（返回 role / permissions / menus）
//
// db 为 nil 时 repo 也为 nil，Service 各方法返回 ErrServiceUnavailable，不 panic。
func RegisterRoutes(parent *gin.RouterGroup, jwt *auth.Manager, db *gorm.DB, az *permission.Authorizer) {
	var repo *userrepo.Repository
	if db != nil {
		repo = userrepo.New(db)
	}
	svc := service.New(jwt, repo)
	h := New(svc, auth.AudiencePlatform, az)

	authGroup := parent.Group("/auth")

	// 免认证
	authGroup.POST("/login", h.Login)
	authGroup.POST("/refresh", h.Refresh)

	// 需认证（audience 自动匹配）
	authGroup.Use(middleware.Authenticate(jwt, auth.AudiencePlatform))
	authGroup.POST("/logout", h.Logout)
	authGroup.GET("/me", h.Me)
	authGroup.GET("/profile", h.Profile)
}
