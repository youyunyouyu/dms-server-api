package order

import (
	"github.com/gin-gonic/gin"

	"dms-server-api/internal/middleware"
)

// RegisterRoutes 在 parent（已挂 open-api 认证）上注册开放 API 的订单路由。
//
//	GET /orders      ← scope: orders:read
//	GET /orders/:id  ← scope: orders:read
func RegisterRoutes(parent *gin.RouterGroup) {
	h := New()

	ordersGroup := parent.Group("/orders")
	ordersGroup.Use(middleware.RequireScope("orders:read"))
	{
		ordersGroup.GET("", h.List)
		ordersGroup.GET("/:id", h.Get)
	}
}
