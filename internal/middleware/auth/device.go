package auth

import (
	"github.com/gin-gonic/gin"

	"dms-server-api/internal/auth"
)

// DeviceAuth 设备端认证中间件：
// 验证 token → aud = device-api → 写入 *auth.DeviceClaims。
func DeviceAuth(manager *auth.Manager) gin.HandlerFunc {
	return func(c *gin.Context) {
		token, ok := bearerToken(c)
		if !ok {
			return
		}
		claims, err := manager.VerifyDevice(token)
		if err != nil {
			fail(c, err)
			return
		}
		auth.SetDeviceClaims(c, claims)
		c.Next()
	}
}
