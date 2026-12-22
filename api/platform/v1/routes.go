// Package v1 是 Platform API v1 入口。
//
// URL 前缀：/api/platform/v1
//
// 职责：
//   - 平台端管理接口（用户、商家、门店、设备、权限等）
//   - 认证中间件：platform-api audience（四端隔离核心）
//   - 调用 modules/* 共享业务模块
//
// 目录约定：本包只做 URL 前缀分组 + 中间件挂载，各业务模块的 Handler 与路由
// 注册位于 api/platform/v1/{业务模块}。
package v1

import (
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"

	"dms-server-api/api/platform/v1/device"
	"dms-server-api/api/platform/v1/deviceidentity"
	"dms-server-api/api/platform/v1/system"
	"dms-server-api/api/platform/v1/user"
	"dms-server-api/internal/auth"
	"dms-server-api/internal/config"
	"dms-server-api/internal/db"
	goredis "dms-server-api/internal/redis"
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

	// 1. 认证模块 —— 内部自己拆分免认证路由（login/refresh）和受保护路由（me/logout）
	//TODO 临时注释，后续再开启
	//identity.RegisterRoutes(platformGroup, jwt, gormDB)

	// 2. 受保护的业务模块 —— 同一路径前缀但挂 platform-api 认证中间件
	protected := platformGroup.Group("")

	//TODO 临时注释，后续再开启
	//protected.Use(middleware.Authenticate(jwt, auth.AudiencePlatform))

	system.RegisterRoutes(protected, database, "")
	user.RegisterRoutes(protected, gormDB)
	device.RegisterRoutes(protected, gormDB)

	// 3. 设备身份治理 —— 激活码 / 凭证 / 指纹 / 设备启停
	deviceidentity.RegisterRoutes(protected, deviceidentity.Options{
		DB:     gormDB,
		Logger: logger,
	})
}

// safeGormDB 从 *db.DB 中提取 *gorm.DB，nil 安全。
func safeGormDB(database *db.DB) *gorm.DB {
	if database == nil {
		return nil
	}
	return database.DB
}
