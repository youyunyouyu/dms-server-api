package auth

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"dms-server-api/internal/auth"
	"dms-server-api/internal/permission"
	"dms-server-api/pkg/response"
)

// RequirePlatformPermission 返回平台端权限检查中间件。
//
// permissionCode 形如 "device:list"，内部拆成 resource / action 交给统一 Authorizer。
// Subject / Domain 一律由认证上下文构造，客户端无法覆盖。
// Authorizer 未启用或判定异常时一律拒绝（fail closed）。
func RequirePlatformPermission(az *permission.Authorizer, permissionCode string) gin.HandlerFunc {
	resource, action := splitPermission(permissionCode)
	return func(c *gin.Context) {
		claims, ok := auth.GetPlatformClaims(c)
		if !ok {
			response.Error(c, http.StatusUnauthorized, http.StatusUnauthorized, "unauthenticated")
			c.Abort()
			return
		}
		userID, err := strconv.ParseUint(claims.Subject, 10, 64)
		if err != nil {
			deny(c)
			return
		}
		allowed, err := az.Enforce(c.Request.Context(), permission.PlatformSubject(userID), permission.PlatformDomain, resource, action)
		if err != nil || !allowed {
			deny(c)
			return
		}
		c.Next()
	}
}

// RequireMerchantPermission 返回商家端权限检查中间件。
//
// Domain 取自 Token 中的 merchant_id（由 MerchantAuth 解析），不从请求参数读取。
func RequireMerchantPermission(az *permission.Authorizer, permissionCode string) gin.HandlerFunc {
	resource, action := splitPermission(permissionCode)
	return func(c *gin.Context) {
		claims, ok := auth.GetMerchantClaims(c)
		if !ok {
			response.Error(c, http.StatusUnauthorized, http.StatusUnauthorized, "unauthenticated")
			c.Abort()
			return
		}
		userID, err := strconv.ParseUint(claims.Subject, 10, 64)
		if err != nil {
			deny(c)
			return
		}
		merchantID, err := strconv.ParseUint(claims.MerchantID, 10, 64)
		if err != nil || merchantID == 0 {
			deny(c)
			return
		}
		allowed, err := az.Enforce(c.Request.Context(), permission.MerchantSubject(userID), permission.MerchantDomain(merchantID), resource, action)
		if err != nil || !allowed {
			deny(c)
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

// splitPermission 把 "resource:action" 拆开；格式非法时 action 为空，Enforce 必然拒绝。
func splitPermission(code string) (string, string) {
	resource, action, ok := strings.Cut(code, ":")
	if !ok {
		return code, ""
	}
	return resource, action
}

// deny 输出 403 并终止请求。
func deny(c *gin.Context) {
	response.Error(c, http.StatusForbidden, http.StatusForbidden, "permission denied")
	c.Abort()
}
