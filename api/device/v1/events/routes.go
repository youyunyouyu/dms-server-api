package events

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"dms-server-api/modules/devicecomm/service"
)

// RegisterRoutes 在 parent（已挂 device-api 认证）上注册本业务模块的路由。
//
//	POST /events  ← device-api 认证（按 event_id 去重）
func RegisterRoutes(parent *gin.RouterGroup, db *gorm.DB) {
	h := New(service.New(db))

	parent.POST("/events", h.ReportEvent)
}
