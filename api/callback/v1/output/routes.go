package output

import (
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"dms-server-api/modules/integration/service"
)

// RegisterRoutes 注册第三方出货回调路由（免认证）。
func RegisterRoutes(engine *gin.Engine, svc *service.Service, log *zap.Logger) {
	h := New(svc, log)
	engine.POST("/api/callback/v1/output", h.Receive)
}
