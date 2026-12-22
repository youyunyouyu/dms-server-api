// Package v1 是 Platform API v1 入口。
//
// URL 前缀：/api/platform/v1
//
// 职责：
//   - 平台端管理接口（用户、商家、门店、设备、权限等）
//   - 认证中间件：platform-api audience（四端隔离核心）
//   - 调用 modules/* 共享业务模块
//
// Phase 3 完成：认证体系接入 + identity 模块注册 + 业务路由挂认证保护。
package v1

import (
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"

	"github.com/youyun/dms-server-api/internal/auth"
	"github.com/youyun/dms-server-api/internal/config"
	"github.com/youyun/dms-server-api/internal/db"
	"github.com/youyun/dms-server-api/internal/middleware"
	goredis "github.com/youyun/dms-server-api/internal/redis"
	"github.com/youyun/dms-server-api/modules/device"
	"github.com/youyun/dms-server-api/modules/deviceidentity"
	"github.com/youyun/dms-server-api/modules/identity"
	"github.com/youyun/dms-server-api/modules/system"
	"github.com/youyun/dms-server-api/modules/user"
)

// RegisterRoutes 将 Platform API v1 的所有路由注册到 engine 上。
//
// 路由结构：
//
//	/api/platform/v1/auth/login     ← 免认证
//	/api/platform/v1/auth/refresh   ← 免认证
//	/api/platform/v1/auth/logout     ← platform-api 认证
//	/api/platform/v1/auth/me         ← platform-api 认证
//	/api/platform/v1/users/*         ← platform-api 认证
//	/api/platform/v1/devices/*       ← platform-api 认证
//	/api/platform/v1/device-activation-codes/* ← platform-api 认证
//	/api/platform/v1/system/info     ← platform-api 认证
func RegisterRoutes(
	engine *gin.Engine,
	database *db.DB,
	jwt *auth.Manager,
	redisClient *goredis.Client,
	logger *zap.Logger,
	deviceAuth config.DeviceAuthOptions,
) {
	gormDB := safeGormDB(database)

	// Platform API 顶层 group
	platformGroup := engine.Group("/api/platform/v1")

	// 1. 认证模块 —— identity 内部自己拆分免认证路由（login/refresh）和受保护路由（me/logout）
	identity.RegisterRoutes(platformGroup, jwt, gormDB, auth.AudiencePlatform)

	// 2. 受保护的业务模块 —— 同一路径前缀但挂 platform-api 认证中间件
	protected := platformGroup.Group("")
	protected.Use(middleware.Authenticate(jwt, auth.AudiencePlatform))

	system.RegisterRoutes(protected, database, "")
	user.RegisterRoutes(protected, gormDB)
	device.RegisterRoutes(protected, gormDB)

	// 3. 设备身份治理 —— 激活码 / 凭证 / 指纹 / 设备启停
	deviceidentity.RegisterPlatformRoutes(protected, deviceidentity.Options{
		DB:           gormDB,
		JWT:          jwt,
		Redis:        redisClient,
		Logger:       logger,
		ChallengeTTL: deviceAuth.ChallengeTTL,
		TokenTTL:     deviceAuth.TokenTTL,
	})
}

// safeGormDB 从 *db.DB 中提取 *gorm.DB，nil 安全。
func safeGormDB(database *db.DB) *gorm.DB {
	if database == nil {
		return nil
	}
	return database.DB
}
