// Package v1 是 Open API v1 入口。
//
// URL 前缀：/open/v1（注意：不带 /api 前缀，文档 §2.2 明确）
//
// 职责：
//   - 第三方业务接口：设备查询 / 指令下发 / 订单查询
//   - 认证：OAuth2 Client Credentials（/open/oauth/token，独立端点）
//   - Scope 校验：devices:read / devices:write / commands:send / orders:read
//
// Open API 与 Platform/Merchant/Device 的差异：
//   - 主体类型是 application（不是 user / device）
//   - Scope 校验替代 RBAC 权限校验
//   - 数据范围由 token 中的 scope + 授权数据范围决定
//
// 目录约定：本包只做 URL 前缀分组 + 中间件挂载，各业务模块的 Handler 与路由
// 注册位于 api/openapi/v1/{业务模块}。
package v1

import (
	"github.com/gin-gonic/gin"

	"dms-server-api/api/openapi/v1/device"
	"dms-server-api/api/openapi/v1/openauth"
	"dms-server-api/api/openapi/v1/order"
	"dms-server-api/internal/auth"
	"dms-server-api/internal/middleware"
)

// RegisterRoutes 将 Open API v1 路由注册到 engine 上。
//
// 路由结构：
//
//	/open/oauth/token             ← OAuth2 Client Credentials（无版本号）
//	/open/v1/devices            ← open-api 认证 + scope:devices:read
//	/open/v1/devices/:id        ← open-api 认证 + scope:devices:read
//	/open/v1/devices/:id/status ← open-api 认证 + scope:devices:read
//	/open/v1/devices/:id/commands ← open-api 认证 + scope:commands:send
//	/open/v1/orders             ← open-api 认证 + scope:orders:read
//	/open/v1/orders/:id         ← open-api 认证 + scope:orders:read
func RegisterRoutes(engine *gin.Engine, jwt *auth.Manager) {
	// OAuth2 token 端点独立于版本号，注册在 engine 根组上
	openauth.RegisterRoutes(engine, jwt)

	g := engine.Group("/open/v1")
	g.Use(middleware.Authenticate(jwt, auth.AudienceOpenAPI))

	deviceHandler := device.New()

	// /devices — devices:read scope
	devicesGroup := g.Group("/devices")
	devicesGroup.Use(middleware.RequireScope("devices:read"))
	{
		devicesGroup.GET("", deviceHandler.List)
		devicesGroup.GET("/:id", deviceHandler.Get)
		devicesGroup.GET("/:id/status", deviceHandler.Status)
	}

	// /devices/:id/commands — commands:send scope
	cmdGroup := g.Group("/devices/:id/commands")
	cmdGroup.Use(middleware.RequireScope("commands:send"))
	{
		cmdGroup.POST("", deviceHandler.SendCommand)
	}

	orderHandler := order.New()

	// /orders — orders:read scope
	ordersGroup := g.Group("/orders")
	ordersGroup.Use(middleware.RequireScope("orders:read"))
	{
		ordersGroup.GET("", orderHandler.List)
		ordersGroup.GET("/:id", orderHandler.Get)
	}
}
