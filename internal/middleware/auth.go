// Package middleware 提供 Gin HTTP 中间件。
package middleware

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/youyun/dms-server-api/internal/auth"
	"github.com/youyun/dms-server-api/pkg/response"
)

// Authenticate 返回一个认证中间件：
//
//  1. 从 Authorization: Bearer xxx 提取 token
//  2. 验证签名 + 过期 + Audience
//  3. 把 Principal 存入 gin.Context
//
// expectedAudience 必须匹配目标 API 端的 Audience（platform-api / merchant-api / device-api / open-api）。
// 这是四端 Token 隔离的核心 —— Platform Token 不能访问 Merchant API。
func Authenticate(mgr *auth.Manager, expectedAudience string) gin.HandlerFunc {
	return func(c *gin.Context) {
		// 提取 token
		h := c.GetHeader("Authorization")
		if h == "" {
			response.Error(c, http.StatusUnauthorized, http.StatusUnauthorized, "missing authorization header")
			c.Abort()
			return
		}
		parts := strings.SplitN(h, " ", 2)
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
			response.Error(c, http.StatusUnauthorized, http.StatusUnauthorized, "invalid authorization format")
			c.Abort()
			return
		}
		tokenStr := strings.TrimSpace(parts[1])

		// 验证
		p, err := mgr.Verify(tokenStr, expectedAudience)
		if err != nil {
			var code int
			var msg string
			switch {
			case errors.Is(err, auth.ErrTokenExpired):
				code = http.StatusUnauthorized
				msg = "token expired"
			case errors.Is(err, auth.ErrTokenSignature),
				errors.Is(err, auth.ErrTokenMalformed):
				code = http.StatusUnauthorized
				msg = "invalid token"
			case errors.Is(err, auth.ErrAudienceMismatch):
				code = http.StatusForbidden
				msg = "token audience does not match this API"
			default:
				code = http.StatusUnauthorized
				msg = "authentication failed"
			}
			response.Error(c, code, code, msg)
			c.Abort()
			return
		}

		auth.SetPrincipal(c, p)
		c.Next()
	}
}

// RequirePermission 返回一个权限检查中间件。
// 要求 Principal 的 Permissions 包含指定的 permission，否则返回 403。
// 仅适用于 user 类型主体（platform / merchant）。
func RequirePermission(permission string) gin.HandlerFunc {
	return func(c *gin.Context) {
		p, err := auth.GetPrincipal(c)
		if err != nil {
			response.Error(c, http.StatusUnauthorized, http.StatusUnauthorized, "unauthenticated")
			c.Abort()
			return
		}
		if !p.HasPermission(permission) {
			response.Error(c, http.StatusForbidden, http.StatusForbidden, "permission denied")
			c.Abort()
			return
		}
		c.Next()
	}
}

// RequireScope 返回一个 scope 检查中间件。
// 适用于 OAuth2 application 主体（Open API）。
func RequireScope(scope string) gin.HandlerFunc {
	return func(c *gin.Context) {
		p, err := auth.GetPrincipal(c)
		if err != nil {
			response.Error(c, http.StatusUnauthorized, http.StatusUnauthorized, "unauthenticated")
			c.Abort()
			return
		}
		if !p.HasScope(scope) {
			response.Error(c, http.StatusForbidden, http.StatusForbidden, "scope denied")
			c.Abort()
			return
		}
		c.Next()
	}
}
