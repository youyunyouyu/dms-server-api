package devicecomm

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"dms-server-api/modules/devicecomm/service"
)

// RegisterRoutes 在 parent group 上注册设备通信路由。
// parent 必须已挂 Authenticate(jwt, AudienceDevice) 中间件。
//
//	POST /heartbeat
//	GET  /config
//	POST /config/ack
//	POST /status
//	POST /events
//	POST /logs
func RegisterRoutes(parent *gin.RouterGroup, db *gorm.DB) {
	svc := service.New(db)
	h := New(svc)

	parent.POST("/heartbeat", h.Heartbeat)
	parent.GET("/config", h.GetConfig)
	parent.POST("/config/ack", h.AckConfig)
	parent.POST("/status", h.ReportStatus)
	parent.POST("/events", h.ReportEvent)
	parent.POST("/logs", h.ReportLog)
}
