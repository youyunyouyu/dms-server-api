package auth

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"dms-server-api/internal/auth"
	"dms-server-api/pkg/response"
)

// RequirePlatformPermission 返回平台端权限检查中间件。
// 要求 *auth.PlatformClaims.Permissions 包含指定 permission，否则返回 403。
func RequirePlatformPermission(permission string) gin.HandlerFunc {
	return func(c *gin.Context) {
		claims, ok := auth.GetPlatformClaims(c)
		if !ok {
			response.Error(c, http.StatusUnauthorized, http.StatusUnauthorized, "unauthenticated")
			c.Abort()
			return
		}
		if !claims.HasPermission(permission) {
			response.Error(c, http.StatusForbidden, http.StatusForbidden, "permission denied")
			c.Abort()
			return
		}
		c.Next()
	}
}

// RequireMerchantPermission 返回商家端权限检查中间件。
func RequireMerchantPermission(permission string) gin.HandlerFunc {
	return func(c *gin.Context) {
		claims, ok := auth.GetMerchantClaims(c)
		if !ok {
			response.Error(c, http.StatusUnauthorized, http.StatusUnauthorized, "unauthenticated")
			c.Abort()
			return
		}
		if !claims.HasPermission(permission) {
			response.Error(c, http.StatusForbidden, http.StatusForbidden, "permission denied")
			c.Abort()
			return
		}
		c.Next()
	}
}

// RequireScope 返回开放平台 scope 检查中间件。
// 适用于 OAuth2 application 主体（Open API）。
func RequireScope(scope string) gin.HandlerFunc {
	return func(c *gin.Context) {
		claims, ok := auth.GetOpenAPIClaims(c)
		if !ok {
			response.Error(c, http.StatusUnauthorized, http.StatusUnauthorized, "unauthenticated")
			c.Abort()
			return
		}
		if !claims.HasScope(scope) {
			response.Error(c, http.StatusForbidden, http.StatusForbidden, "scope denied")
			c.Abort()
			return
		}
		c.Next()
	}
}
