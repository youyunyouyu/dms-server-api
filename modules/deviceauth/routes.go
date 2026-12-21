// Package deviceauth 是设备认证业务模块。
//
// 职责：设备登录 / 刷新 / 登出。
// 被 Device API（/api/device/v1）的 auth 子组调用。
//
// 设计要点：
//   - 设备使用独立身份体系（Principal.Type = "device"）
//   - Token Audience = "device-api"
//   - 验密码直接查 wm_device 表的 device_password_hash
package deviceauth

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/youyun/dms-server-api/internal/auth"
	"github.com/youyun/dms-server-api/internal/middleware"
	"github.com/youyun/dms-server-api/modules/deviceauth/handler"
	"github.com/youyun/dms-server-api/modules/deviceauth/service"
	devicerepo "github.com/youyun/dms-server-api/modules/device/repository"
)

// RegisterRoutes 在 parent group 上注册 /auth/* 路由。
// parent 必须已挂在 /api/device/v1 下。
func RegisterRoutes(parent *gin.RouterGroup, jwt *auth.Manager, db *gorm.DB) {
	var repo *devicerepo.Repository
	if db != nil {
		repo = devicerepo.New(db)
	}
	svc := service.New(jwt, repo)
	h := handler.New(svc)

	g := parent.Group("/auth")
	// 免认证
	g.POST("/login", h.Login)
	g.POST("/refresh", h.Refresh)

	// 需 device-api 认证
	g.Use(middleware.Authenticate(jwt, auth.AudienceDevice))
	g.POST("/logout", h.Logout)
}
