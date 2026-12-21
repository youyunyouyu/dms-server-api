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
// Phase 6 当前版本：骨架注册 + scope 中间件链。
// 具体业务 Handler 在后续增量接入。
package v1

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/youyun/dms-server-api/internal/auth"
	"github.com/youyun/dms-server-api/internal/middleware"
	"github.com/youyun/dms-server-api/pkg/response"
)

// RegisterRoutes 将 Open API v1 路由注册到 engine 上。
//
// 路由结构：
//
//	/open/v1/devices            ← open-api 认证 + scope:devices:read
//	/open/v1/devices/:id        ← open-api 认证 + scope:devices:read
//	/open/v1/devices/:id/status ← open-api 认证 + scope:devices:read
//	/open/v1/devices/:id/commands ← open-api 认证 + scope:commands:send
//	/open/v1/orders             ← open-api 认证 + scope:orders:read
//	/open/v1/orders/:id         ← open-api 认证 + scope:orders:read
func RegisterRoutes(engine *gin.Engine, jwt *auth.Manager) {
	g := engine.Group("/open/v1")
	g.Use(middleware.Authenticate(jwt, auth.AudienceOpenAPI))

	// /devices — devices:read scope
	devicesGroup := g.Group("/devices")
	devicesGroup.Use(middleware.RequireScope("devices:read"))
	{
		devicesGroup.GET("", stubDevicesList)
		devicesGroup.GET("/:id", stubDeviceGet)
		devicesGroup.GET("/:id/status", stubDeviceStatus)
	}

	// /devices/:id/commands — commands:send scope
	cmdGroup := g.Group("/devices/:id/commands")
	cmdGroup.Use(middleware.RequireScope("commands:send"))
	{
		cmdGroup.POST("", stubDeviceCommand)
	}

	// /orders — orders:read scope
	ordersGroup := g.Group("/orders")
	ordersGroup.Use(middleware.RequireScope("orders:read"))
	{
		ordersGroup.GET("", stubOrdersList)
		ordersGroup.GET("/:id", stubOrderGet)
	}
}

// ============================================================================
// Stub handlers — 正式实现时替换为真实业务逻辑
// ============================================================================

// stubDevicesList 处理 GET /open/v1/devices。
//
//	@Summary		查询设备列表
//	@Description	第三方应用查询自己授权范围内的设备列表（需 scope: devices:read）。
//	@Tags			open-devices
//	@Produce		json
//	@Success		200	{object}	response.Response{data=[]any}
//	@Failure		401	{object}	response.Response
//	@Failure		403	{object}	response.Response
//	@Router			/open/v1/devices [get]
func stubDevicesList(c *gin.Context) {
	response.OK(c, []any{}) // scaffold 返回空列表
}
// stubDeviceGet 处理 GET /open/v1/devices/:id。
//
//	@Summary		查询设备详情
//	@Description	第三方应用查询单个设备详情（需 scope: devices:read）。
//	@Tags			open-devices
//	@Produce		json
//	@Param			id	path		int	true	"设备 ID"
//	@Success		200	{object}	response.Response{data=any}
//	@Failure		401	{object}	response.Response
//	@Failure		403	{object}	response.Response
//	@Failure		404	{object}	response.Response
//	@Router			/open/v1/devices/{id} [get]
func stubDeviceGet(c *gin.Context) {
	response.Error(c, http.StatusNotImplemented, http.StatusNotImplemented, "device detail not implemented")
}
// stubDeviceStatus 处理 GET /open/v1/devices/:id/status。
//
//	@Summary		查询设备状态
//	@Description	第三方应用查询设备当前在线状态（需 scope: devices:read）。
//	@Tags			open-devices
//	@Produce		json
//	@Param			id	path		int	true	"设备 ID"
//	@Success		200	{object}	response.Response{data=any}
//	@Failure		401	{object}	response.Response
//	@Failure		403	{object}	response.Response
//	@Router			/open/v1/devices/{id}/status [get]
func stubDeviceStatus(c *gin.Context) {
	response.Error(c, http.StatusNotImplemented, http.StatusNotImplemented, "device status not implemented")
}
// stubDeviceCommand 处理 POST /open/v1/devices/:id/commands。
//
//	@Summary		下发设备指令
//	@Description	第三方应用向指定设备下发指令（需 scope: commands:send）。
//	@Tags			open-devices
//	@Accept			json
//	@Produce		json
//	@Param			id	path		int	true	"设备 ID"
//	@Success		200	{object}	response.Response{data=any}
//	@Failure		400	{object}	response.Response
//	@Failure		401	{object}	response.Response
//	@Failure		403	{object}	response.Response
//	@Router			/open/v1/devices/{id}/commands [post]
func stubDeviceCommand(c *gin.Context) {
	response.Error(c, http.StatusNotImplemented, http.StatusNotImplemented, "device command not implemented")
}
// stubOrdersList 处理 GET /open/v1/orders。
//
//	@Summary		查询订单列表
//	@Description	第三方应用查询自己授权范围内的订单列表（需 scope: orders:read）。
//	@Tags			open-orders
//	@Produce		json
//	@Success		200	{object}	response.Response{data=[]any}
//	@Failure		401	{object}	response.Response
//	@Failure		403	{object}	response.Response
//	@Router			/open/v1/orders [get]
func stubOrdersList(c *gin.Context) {
	response.OK(c, []any{})
}
// stubOrderGet 处理 GET /open/v1/orders/:id。
//
//	@Summary		查询订单详情
//	@Description	第三方应用查询单个订单详情（需 scope: orders:read）。
//	@Tags			open-orders
//	@Produce		json
//	@Param			id	path		int	true	"订单 ID"
//	@Success		200	{object}	response.Response{data=any}
//	@Failure		401	{object}	response.Response
//	@Failure		403	{object}	response.Response
//	@Failure		404	{object}	response.Response
//	@Router			/open/v1/orders/{id} [get]
func stubOrderGet(c *gin.Context) {
	response.Error(c, http.StatusNotImplemented, http.StatusNotImplemented, "order detail not implemented")
}
