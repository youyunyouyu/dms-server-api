// Package middleware — MerchantContext 中间件。
//
// 职责：
//   - 从已认证 Principal 中读取 merchant_id
//   - 注入 gin.Context，供 merchant/shop/device 等 Handler 取用
//   - merchant_id 缺失时返回 403（防止静默越权）
//
// 调用链：Authenticate(mgr, "merchant-api") → MerchantContext() → Handler
//   Authenticate 把 Principal 放入 context
//   MerchantContext 从 Principal.MerchantID 取出 merchant_id，再放入 context
//   Repository 层强制 WHERE merchant_id = ? 做数据隔离（双保险）
package middleware

import (
	"fmt"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/youyun/dms-server-api/internal/auth"
	"github.com/youyun/dms-server-api/pkg/response"
)

// MerchantContext 从 Principal 里取出 merchant_id 注入 context。
//
// 要求前置 Authenticate(jwt, "merchant-api") 已执行，Principal 已存在。
// 若 Principal.MerchantID 为空或不是合法数字 → 403（用户未绑定任何商家）。
func MerchantContext() gin.HandlerFunc {
	return func(c *gin.Context) {
		p, err := auth.GetPrincipal(c)
		if err != nil {
			response.Error(c, http.StatusUnauthorized, http.StatusUnauthorized, "unauthenticated")
			c.Abort()
			return
		}
		if p.MerchantID == "" {
			response.Error(c, http.StatusForbidden, http.StatusForbidden, "user is not bound to any merchant")
			c.Abort()
			return
		}
		merchantID, err := strconv.ParseUint(p.MerchantID, 10, 64)
		if err != nil {
			response.Error(c, http.StatusForbidden, http.StatusForbidden, fmt.Sprintf("invalid merchant_id in token: %v", err))
			c.Abort()
			return
		}
		c.Set("merchant_id", merchantID)
		c.Next()
	}
}
