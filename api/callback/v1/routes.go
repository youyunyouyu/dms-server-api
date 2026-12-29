// Package v1 是第三方回调端的版本入口。
//
// 回调端由厂商直连后端、免认证，因此不挂 JWT / MerchantContext 中间件，
// 只在包含 Merchant/Platform 的部署模式下注册（见 internal/bootstrap）。
package v1

import (
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"dms-server-api/api/callback/v1/output"
	"dms-server-api/modules/integration/service"
)

// RegisterRoutes 注册第三方回调端全部路由。
func RegisterRoutes(engine *gin.Engine, svc *service.Service, log *zap.Logger) {
	output.RegisterRoutes(engine, svc, log)
}
