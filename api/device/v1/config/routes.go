package config

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"dms-server-api/modules/devicecomm/service"
)

// RegisterRoutes 在 parent（已挂 device-api 认证）上注册本业务模块的路由。
//
//	GET  /config      ← device-api 认证（幂等）
//	POST /config/ack  ← device-api 认证（幂等）
func RegisterRoutes(parent *gin.RouterGroup, db *gorm.DB) {
	h := New(service.New(db))

	g := parent.Group("/config")
	g.GET("", h.GetConfig)
	g.POST("/ack", h.AckConfig)
}
