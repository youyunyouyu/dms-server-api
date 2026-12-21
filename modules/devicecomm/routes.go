// Package devicecomm 是设备通信业务模块。
//
// 职责：心跳 / 配置 / 状态 / 事件 / 日志上报。
// 所有接口按幂等设计（同一份数据重复上报不应产生副作用）。
//
// Centrifugo 职责边界（文档 §7.3）：
//   - 指令下发走 Centrifugo WebSocket，不走 HTTP API
//   - HTTP API 只负责：认证 / 心跳 / 配置拉取 / 状态上报 / 事件上报 / 日志上报
package devicecomm

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/youyun/dms-server-api/modules/devicecomm/handler"
	"github.com/youyun/dms-server-api/modules/devicecomm/service"
)

// RegisterRoutes 在 parent group 上注册设备通信路由。
// parent 必须已挂 Authenticate(jwt, "device-api") 中间件。
func RegisterRoutes(parent *gin.RouterGroup, db *gorm.DB) {
	svc := service.New(db)
	h := handler.New(svc)

	parent.POST("/heartbeat", h.Heartbeat)
	parent.GET("/config", h.GetConfig)
	parent.POST("/config/ack", h.AckConfig)
	parent.POST("/status", h.ReportStatus)
	parent.POST("/events", h.ReportEvent)
	parent.POST("/logs", h.ReportLog)
}
