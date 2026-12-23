package keypair

import (
	"github.com/gin-gonic/gin"

	"dms-server-api/modules/deviceidentity/service"
)

// RegisterRoutes 在 parent（/api/device/v1）上注册本业务模块的路由。
//
//	POST /keypair  ← 免认证（测试用，服务端不存储私钥）
func RegisterRoutes(parent *gin.RouterGroup) {
	h := New(service.NewKeyPairService())

	parent.POST("/keypair", h.Generate)
}
