package deviceauth

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"dms-server-api/internal/auth"
	"dms-server-api/internal/middleware"
	devicerepo "dms-server-api/modules/device/repository"
	"dms-server-api/modules/deviceauth/service"
)

// RegisterRoutes 在 parent（/api/device/v1）上注册设备端 /auth/* 中密码登录相关路由。
//
//	POST /auth/login    ← 免认证
//	POST /auth/refresh  ← 免认证
//	POST /auth/logout   ← device-api 认证
//
// db 为 nil 时 repo 也为 nil，Service 各方法返回 ErrServiceUnavailable，不 panic。
func RegisterRoutes(parent *gin.RouterGroup, jwt *auth.Manager, db *gorm.DB) {
	var repo *devicerepo.Repository
	if db != nil {
		repo = devicerepo.New(db)
	}
	svc := service.New(jwt, repo)
	h := New(svc)

	g := parent.Group("/auth")
	// 免认证
	g.POST("/login", h.Login)
	g.POST("/refresh", h.Refresh)

	// 需 device-api 认证
	g.Use(middleware.Authenticate(jwt, auth.AudienceDevice))
	g.POST("/logout", h.Logout)
}
