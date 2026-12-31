// Package v1 是 Platform API v1 入口。
//
// URL 前缀：/api/platform/v1
//
// 目录约定：本包只做 URL 前缀分组 + 中间件挂载 + 业务模块组装，
// 各业务模块的 routes.go / handler.go 位于 api/platform/v1/{业务资源}：
//
//	users                    /users
//	merchants                /merchants
//	devices                  /devices（含 credentials / fingerprints / disable / enable）
//	device-activation-codes  /device-activation-codes
//	system                   /system/info
//	auth                     /auth/*（当前未挂载，见下方 TODO）
package v1

import (
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"

	auths "dms-server-api/api/platform/v1/auth"
	deviceactivationcodes "dms-server-api/api/platform/v1/device-activation-codes"
	"dms-server-api/api/platform/v1/devices"
	"dms-server-api/api/platform/v1/merchants"
	"dms-server-api/api/platform/v1/roles"
	"dms-server-api/api/platform/v1/system"
	"dms-server-api/api/platform/v1/users"
	"dms-server-api/internal/auth"
	"dms-server-api/internal/config"
	"dms-server-api/internal/db"
	"dms-server-api/internal/middleware"
	"dms-server-api/internal/permission"
	goredis "dms-server-api/internal/redis"
)

// RegisterRoutes 将 Platform API v1 的所有路由注册到 engine 上。
//
// accessMW 为访问日志中间件（由 bootstrap 按 audience=platform 构造），nil 表示不启用。
func RegisterRoutes(
	engine *gin.Engine,
	database *db.DB,
	jwt *auth.Manager,
	redisClient *goredis.Client,
	logger *zap.Logger,
	deviceAuth config.DeviceAuthOptions,
	permissions *permission.Authorizer,
	accessMW gin.HandlerFunc,
) {
	gormDB := safeGormDB(database)

	// Platform API 顶层 group
	platformGroup := engine.Group("/api/platform/v1")
	if accessMW != nil {
		platformGroup.Use(accessMW)
	}

	// 1. 认证模块 —— 平台端认证中间件尚未开启（需业务方确认），路由保持未挂载。
	//    权限系统已就绪：启用时取消下一行注释，并恢复下方 protected 组的 Authenticate，
	//    平台端 /auth/profile 与 /roles 才能被实际使用。
	auths.RegisterRoutes(platformGroup, jwt, gormDB, permissions)

	// 2. 受保护的业务模块 —— 同一路径前缀但挂 platform-api 认证中间件
	protected := platformGroup.Group("")

	//TODO 临时注释，后续再开启（启用时改用 authmw.PlatformAuth(jwt)）
	protected.Use(middleware.Authenticate(jwt, auth.AudiencePlatform))

	system.RegisterRoutes(protected, database, "")
	users.RegisterRoutes(protected, gormDB, permissions)
	merchants.RegisterRoutes(protected, gormDB, permissions)
	roles.RegisterRoutes(protected, permissions)
	devices.RegisterRoutes(protected, gormDB, logger)
	deviceactivationcodes.RegisterRoutes(protected, gormDB, logger)
}

// safeGormDB 从 *db.DB 中提取 *gorm.DB，nil 安全。
func safeGormDB(database *db.DB) *gorm.DB {
	if database == nil {
		return nil
	}
	return database.DB
}
