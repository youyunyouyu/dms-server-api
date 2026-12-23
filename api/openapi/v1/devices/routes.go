package devices

import (
	"github.com/gin-gonic/gin"

	authmw "dms-server-api/internal/middleware/auth"
)

// RegisterRoutes 在 parent（已挂 open-api 认证）上注册开放 API 的设备路由。
//
//	GET  /devices                  ← scope: devices:read
//	GET  /devices/:id              ← scope: devices:read
//	GET  /devices/:id/status       ← scope: devices:read
//	POST /devices/:id/commands     ← scope: commands:send
func RegisterRoutes(parent *gin.RouterGroup) {
	h := New()

	devicesGroup := parent.Group("/devices")
	devicesGroup.Use(authmw.RequireScope("devices:read"))
	devicesGroup.GET("", h.List)
	devicesGroup.GET("/:id", h.Get)
	devicesGroup.GET("/:id/status", h.Status)

	cmdGroup := parent.Group("/devices/:id/commands")
	cmdGroup.Use(authmw.RequireScope("commands:send"))
	cmdGroup.POST("", h.SendCommand)
}
