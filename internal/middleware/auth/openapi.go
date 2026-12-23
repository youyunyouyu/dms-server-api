package auth

import (
	"github.com/gin-gonic/gin"

	"dms-server-api/internal/auth"
)

// OpenAPIAuth 开放平台认证中间件：
// 验证 token → aud = open-api → 写入 *auth.OpenAPIClaims。
func OpenAPIAuth(manager *auth.Manager) gin.HandlerFunc {
	return func(c *gin.Context) {
		token, ok := bearerToken(c)
		if !ok {
			return
		}
		claims, err := manager.VerifyOpenAPI(token)
		if err != nil {
			fail(c, err)
			return
		}
		auth.SetOpenAPIClaims(c, claims)
		c.Next()
	}
}
