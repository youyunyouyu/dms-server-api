// Package bootstrap 的路由注册入口。
//
// 四端 API 按独立 URL 前缀注册：
//
//	/api/platform/v1  → Platform API
//	/api/merchant/v1  → Merchant API
//	/api/device/v1    → Device API
//	/open/v1          → Open API
//
// 以及独立的第三方回调端点（厂商直连，免认证）：
//
//	/api/callback/v1   → 第三方回调
//
// 以及独立 OAuth2 端点：
//
//	/open/oauth/token → OAuth2 Client Credentials（无版本号，文档 §8.1 明确）
package bootstrap

import (
	"strings"

	redisv9 "github.com/redis/go-redis/v9"
	"go.uber.org/zap"
	"gorm.io/gorm"

	callbackv1 "dms-server-api/api/callback/v1"
	devicev1 "dms-server-api/api/device/v1"
	merchantv1 "dms-server-api/api/merchant/v1"
	openapi "dms-server-api/api/openapi/v1"
	platformv1 "dms-server-api/api/platform/v1"
	"dms-server-api/internal/accesslog"
	"dms-server-api/internal/observability"
	identityrepo "dms-server-api/modules/deviceidentity/repository"
	integrationrepo "dms-server-api/modules/integration/repository"
	integrationsvc "dms-server-api/modules/integration/service"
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
	integrationSvc := newIntegrationService(deps)

	switch mode {
	case "platform":
		platformv1.RegisterRoutes(engine, deps.DB, deps.JWT, deps.Redis, deps.Logger, deps.Cfg.DeviceAuth, deps.Permissions, deps.accessLogMiddleware(accesslog.AudiencePlatform))
	case "merchant":
		merchantv1.RegisterRoutes(engine, deps.DB, deps.JWT, integrationSvc, deps.Permissions, deps.accessLogMiddleware(accesslog.AudienceMerchant))
	case "device":
		devicev1.RegisterRoutes(engine, deps.DB, deps.JWT, deps.Redis, deps.Logger, deps.Cfg.DeviceAuth, deps.accessLogMiddleware(accesslog.AudienceDevice))
	case "openapi":
		openapi.RegisterRoutes(engine, deps.JWT, deps.accessLogMiddleware(accesslog.AudienceOpen))
	case "backend":
		platformv1.RegisterRoutes(engine, deps.DB, deps.JWT, deps.Redis, deps.Logger, deps.Cfg.DeviceAuth, deps.Permissions, deps.accessLogMiddleware(accesslog.AudiencePlatform))
		merchantv1.RegisterRoutes(engine, deps.DB, deps.JWT, integrationSvc, deps.Permissions, deps.accessLogMiddleware(accesslog.AudienceMerchant))
	default: // "all" 或未知值
		platformv1.RegisterRoutes(engine, deps.DB, deps.JWT, deps.Redis, deps.Logger, deps.Cfg.DeviceAuth, deps.Permissions, deps.accessLogMiddleware(accesslog.AudiencePlatform))
		merchantv1.RegisterRoutes(engine, deps.DB, deps.JWT, integrationSvc, deps.Permissions, deps.accessLogMiddleware(accesslog.AudienceMerchant))
		devicev1.RegisterRoutes(engine, deps.DB, deps.JWT, deps.Redis, deps.Logger, deps.Cfg.DeviceAuth, deps.accessLogMiddleware(accesslog.AudienceDevice))
		openapi.RegisterRoutes(engine, deps.JWT, deps.accessLogMiddleware(accesslog.AudienceOpen))
	}

	// 第三方回调由厂商直连后端，只在包含 Merchant/Platform 的部署模式注册
	if mode != "device" && mode != "openapi" {
		callbackv1.RegisterRoutes(engine, integrationSvc, deps.Logger)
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

// newIntegrationService 组装第三方设备接入服务。
//
// DB/Redis 关闭时依赖为 nil，服务方法返回 ErrUnavailable/ErrProviderNotConfigured，
// 不影响其它路由注册。
func newIntegrationService(deps *Dependencies) *integrationsvc.Service {
	var gormDB *gorm.DB
	var redisClient *redisv9.Client
	if deps.DB != nil {
		gormDB = deps.DB.DB
	}
	if deps.Redis != nil {
		redisClient = deps.Redis.Client
	}
	cfg := deps.Cfg.Integration
	return integrationsvc.New(integrationsvc.Options{
		Repo:        integrationrepo.New(gormDB),
		Identity:    identityrepo.New(gormDB),
		Redis:       redisClient,
		Logger:      deps.Logger,
		SecretKey:   cfg.SecretKey,
		BaseURL:     cfg.Caiyunjuan.BaseURL,
		CallbackURL: cfg.Caiyunjuan.CallbackURL,
		Timeout:     cfg.Caiyunjuan.Timeout,
		SyncEnabled: cfg.Caiyunjuan.SyncEnabled,
	})
}
