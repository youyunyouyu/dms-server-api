// Package middleware 提供 Gin HTTP 中间件。
//
// 本文件保留向后兼容的入口函数，内部委托到四端独立的认证中间件。
// 新代码请优先使用 internal/middleware/auth 包的类型化入口：
//
//	auth.PlatformAuth / auth.MerchantAuth / auth.DeviceAuth / auth.OpenAPIAuth
package middleware

import (
	"github.com/gin-gonic/gin"

	"dms-server-api/internal/auth"
	authmw "dms-server-api/internal/middleware/auth"
)

// Authenticate 返回一个按 audience 分派的认证中间件。
//
// 已废弃：请改用各端独立的中间件（PlatformAuth / MerchantAuth / DeviceAuth / OpenAPIAuth）。
// 这里仅为兼容现有路由入口保留，内部按 expectedAudience 路由到对应验证逻辑。
func Authenticate(mgr *auth.Manager, expectedAudience string) gin.HandlerFunc {
	switch expectedAudience {
	case auth.AudiencePlatform:
		return authmw.PlatformAuth(mgr)
	case auth.AudienceMerchant:
		return authmw.MerchantAuth(mgr)
	case auth.AudienceDevice:
		return authmw.DeviceAuth(mgr)
	case auth.AudienceOpenAPI:
		return authmw.OpenAPIAuth(mgr)
	default:
		// 未知 audience：永远拒绝，避免静默放行。
		return func(c *gin.Context) { c.Abort() }
	}
}
