package auth

import (
	"github.com/gin-gonic/gin"

	"dms-server-api/internal/auth"
)

// PlatformAuth 平台端认证中间件：
// 验证 token → aud = platform-api → 写入 *auth.PlatformClaims。
func PlatformAuth(manager *auth.Manager) gin.HandlerFunc {
	return func(c *gin.Context) {
		token, ok := bearerToken(c)
		if !ok {
			return
		}
		claims, err := manager.VerifyPlatform(token)
		if err != nil {
			fail(c, err)
			return
		}
		auth.SetPlatformClaims(c, claims)
		c.Next()
	}
}
