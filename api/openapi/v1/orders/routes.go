package orders

import (
	"github.com/gin-gonic/gin"

	authmw "dms-server-api/internal/middleware/auth"
)

// RegisterRoutes 在 parent（已挂 open-api 认证）上注册开放 API 的订单路由。
//
//	GET /orders      ← scope: orders:read
//	GET /orders/:id  ← scope: orders:read
func RegisterRoutes(parent *gin.RouterGroup) {
	h := New()

	ordersGroup := parent.Group("/orders")
	ordersGroup.Use(authmw.RequireScope("orders:read"))
	ordersGroup.GET("", h.List)
	ordersGroup.GET("/:id", h.Get)
}
