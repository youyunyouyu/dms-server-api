// Package bootstrap 的路由注册入口。
//
// 四端 API 按独立 URL 前缀注册：
//
//	/api/platform/v1  → Platform API
//	/api/merchant/v1  → Merchant API
//	/api/device/v1    → Device API
//	/open/v1          → Open API
//
// 以及独立 OAuth2 端点：
//
//	/open/oauth/token → OAuth2 Client Credentials（无版本号，文档 §8.1 明确）
package bootstrap

import (
	"strings"

	"go.uber.org/zap"

	devicev1 "github.com/youyun/dms-server-api/api/device/v1"
	merchantv1 "github.com/youyun/dms-server-api/api/merchant/v1"
	openapi "github.com/youyun/dms-server-api/api/openapi/v1"
	platformv1 "github.com/youyun/dms-server-api/api/platform/v1"
	"github.com/youyun/dms-server-api/internal/observability"
	"github.com/youyun/dms-server-api/modules/openauth"
)

// RegisterRoutes 按 mode 选择性注册路由。
//
// mode 取值（文档 §12）：
//
//	all      — 全部四端 API（默认）
//	backend  — Platform + Merchant
//	platform — 仅 Platform
//	merchant — 仅 Merchant
//	device   — 仅 Device
//	openapi  — 仅 Open API（含 OAuth2 token 端点）
//
// 任何未知值回退为 all。
func RegisterRoutes(deps *Dependencies, mode string) {
	engine := deps.Server.Engine()

	switch mode {
	case "platform":
		platformv1.RegisterRoutes(engine, deps.DB, deps.JWT, deps.Redis, deps.Logger, deps.Cfg.DeviceAuth)
	case "merchant":
		merchantv1.RegisterRoutes(engine, deps.DB, deps.JWT)
	case "device":
		devicev1.RegisterRoutes(engine, deps.DB, deps.JWT, deps.Redis, deps.Logger, deps.Cfg.DeviceAuth)
	case "openapi":
		openapi.RegisterRoutes(engine, deps.JWT)
		openauth.RegisterRoutes(engine, deps.JWT)
	case "backend":
		platformv1.RegisterRoutes(engine, deps.DB, deps.JWT, deps.Redis, deps.Logger, deps.Cfg.DeviceAuth)
		merchantv1.RegisterRoutes(engine, deps.DB, deps.JWT)
	default: // "all" 或未知值
		platformv1.RegisterRoutes(engine, deps.DB, deps.JWT, deps.Redis, deps.Logger, deps.Cfg.DeviceAuth)
		merchantv1.RegisterRoutes(engine, deps.DB, deps.JWT)
		devicev1.RegisterRoutes(engine, deps.DB, deps.JWT, deps.Redis, deps.Logger, deps.Cfg.DeviceAuth)
		openapi.RegisterRoutes(engine, deps.JWT)
		openauth.RegisterRoutes(engine, deps.JWT)
	}

	// Swagger 在业务路由后注册，避免与业务前缀冲突
	if deps.Cfg.Observability.Swagger.Enabled {
		observability.RegisterSwaggerRoutes(engine, deps.Logger)
		observability.RegisterSplitSwaggerRoutes(engine, observability.SwaggerDocsDir, deps.Logger)

		// 打印实际注册成功的 Swagger 相关路由，便于排查 404。
		var swaggerRoutes []string
		for _, r := range engine.Routes() {
			if strings.HasPrefix(r.Path, "/docs") {
				swaggerRoutes = append(swaggerRoutes, r.Method+" "+r.Path)
			}
		}
	}

	deps.Logger.Info("API routes registered", zap.String("mode", mode))
}
