// Package auth 提供四端独立的 Gin 认证中间件。
//
// 每端中间件只验证本端 Audience，成功后把本端 *XxxClaims 写入 gin.Context。
// Handler 通过 internal/middleware/auth 下的 Get*Claims 取出本端 Claims，
// 不再需要通过 Type 字段判断身份类型。
package auth

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"dms-server-api/internal/auth"
	"dms-server-api/pkg/response"
)

// bearerToken 从 Authorization: Bearer xxx 提取 token。
// 缺失 / 格式错误时写 401 响应并返回 ok=false。
func bearerToken(c *gin.Context) (string, bool) {
	h := c.GetHeader("Authorization")
	if h == "" {
		response.Error(c, http.StatusUnauthorized, http.StatusUnauthorized, "missing authorization header")
		c.Abort()
		return "", false
	}
	parts := strings.SplitN(h, " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		response.Error(c, http.StatusUnauthorized, http.StatusUnauthorized, "invalid authorization format")
		c.Abort()
		return "", false
	}
	return strings.TrimSpace(parts[1]), true
}

// fail 把 auth 包错误统一映射为 HTTP 响应。
// audience / issuer / claims 类错误 → 403；其它 → 401。
func fail(c *gin.Context, err error) {
	switch {
	case errors.Is(err, auth.ErrTokenExpired):
		response.Error(c, http.StatusUnauthorized, http.StatusUnauthorized, "token expired")
	case errors.Is(err, auth.ErrAudienceMismatch):
		response.Error(c, http.StatusForbidden, http.StatusForbidden, "token audience does not match this API")
	case errors.Is(err, auth.ErrIssuerMismatch):
		response.Error(c, http.StatusForbidden, http.StatusForbidden, "token issuer does not match")
	case errors.Is(err, auth.ErrInvalidClaims):
		response.Error(c, http.StatusUnauthorized, http.StatusUnauthorized, "invalid token claims")
	case errors.Is(err, auth.ErrTokenSignature),
		errors.Is(err, auth.ErrTokenMalformed):
		response.Error(c, http.StatusUnauthorized, http.StatusUnauthorized, "invalid token")
	default:
		response.Error(c, http.StatusUnauthorized, http.StatusUnauthorized, "authentication failed")
	}
	c.Abort()
}
