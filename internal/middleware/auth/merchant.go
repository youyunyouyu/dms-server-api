package auth

import (
	"github.com/gin-gonic/gin"

	"dms-server-api/internal/auth"
)

// MerchantAuth 商家端认证中间件：
// 验证 token → aud = merchant-api → 写入 *auth.MerchantClaims。
func MerchantAuth(manager *auth.Manager) gin.HandlerFunc {
	return func(c *gin.Context) {
		token, ok := bearerToken(c)
		if !ok {
			return
		}
		claims, err := manager.VerifyMerchant(token)
		if err != nil {
			fail(c, err)
			return
		}
		auth.SetMerchantClaims(c, claims)
		c.Next()
	}
}
