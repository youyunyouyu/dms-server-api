// Package middleware — MerchantContext 中间件。
//
// 职责：
//   - 从已认证 *auth.MerchantClaims 中读取 merchant_id
//   - 注入 gin.Context，供 merchant/shop/device 等 Handler 取用
//   - merchant_id 缺失时返回 403（防止静默越权）
//
// 调用链：MerchantAuth(mgr) → MerchantContext() → Handler
//
//	MerchantAuth 把 *auth.MerchantClaims 放入 context
//	MerchantContext 从 Claims.MerchantID 取出 merchant_id，再放入 context
//	Repository 层强制 WHERE merchant_id = ? 做数据隔离（双保险）
package middleware

import (
	"fmt"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"dms-server-api/internal/auth"
	"dms-server-api/pkg/response"
)

// MerchantContext 从 *auth.MerchantClaims 里取出 merchant_id 注入 context。
//
// 要求前置 MerchantAuth(jwt) 已执行，Claims 已存在。
// 若 Claims.MerchantID 为空或不是合法数字 → 403（用户未绑定任何商家）。
func MerchantContext() gin.HandlerFunc {
	return func(c *gin.Context) {
		claims, ok := auth.GetMerchantClaims(c)
		if !ok {
			response.Error(c, http.StatusUnauthorized, http.StatusUnauthorized, "unauthenticated")
			c.Abort()
			return
		}
		if claims.MerchantID == "" {
			response.Error(c, http.StatusForbidden, http.StatusForbidden, "user is not bound to any merchant")
			c.Abort()
			return
		}
		merchantID, err := strconv.ParseUint(claims.MerchantID, 10, 64)
		if err != nil {
			response.Error(c, http.StatusForbidden, http.StatusForbidden, fmt.Sprintf("invalid merchant_id in token: %v", err))
			c.Abort()
			return
		}
		c.Set("merchant_id", merchantID)
		c.Next()
	}
}
