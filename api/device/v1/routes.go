// Package v1 是 Device API v1 入口。
//
// URL 前缀：/api/device/v1
//
// 目录约定：本包只做 URL 前缀分组 + 中间件挂载 + 业务模块组装，
// 各业务模块的 routes.go / handler.go 位于 api/device/v1/{业务资源}：
//
//	enroll     POST /enroll
//	keypair    POST /keypair
//	auth       POST /auth/{login,refresh,challenge,verify,sign,logout}
//	heartbeat  POST /heartbeat
//	config     GET  /config、POST /config/ack
//	status     POST /status
//	events     POST /events
//	logs       POST /logs
//
// 认证链路：
//   - 设备用 mid + device_password_hash 登录，或激活码注册后用 Ed25519 挑战应答换 Token
//   - Token Audience = "device-api"（与 platform/merchant 完全隔离）
//   - Principal.Type = "device"
//
// 兼容性（文档 §7.4）：保留旧设备仍在使用的请求字段，不随意修改字段类型 /
// 响应结构 / 认证语义 / 通信流程；新增字段必须可选（向后兼容）。
package v1

import (
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"

	authapi "dms-server-api/api/device/v1/auth"
	deviceconfig "dms-server-api/api/device/v1/config"
	"dms-server-api/api/device/v1/enroll"
	"dms-server-api/api/device/v1/events"
	"dms-server-api/api/device/v1/heartbeat"
	"dms-server-api/api/device/v1/keypair"
	"dms-server-api/api/device/v1/logs"
	"dms-server-api/api/device/v1/status"
	"dms-server-api/internal/auth"
	"dms-server-api/internal/config"
	"dms-server-api/internal/db"
	authmw "dms-server-api/internal/middleware/auth"
	goredis "dms-server-api/internal/redis"
)

// RegisterRoutes 将 Device API v1 路由注册到 engine 上。
// accessMW 为访问日志中间件（由 bootstrap 按 audience=device 构造），nil 表示不启用。
func RegisterRoutes(
	engine *gin.Engine,
	database *db.DB,
	jwt *auth.Manager,
	redisClient *goredis.Client,
	logger *zap.Logger,
	deviceAuth config.DeviceAuthOptions,
	accessMW gin.HandlerFunc,
) {
	gormDB := safeGormDB(database)

	// Device API 顶层 group
	deviceGroup := engine.Group("/api/device/v1")
	if accessMW != nil {
		deviceGroup.Use(accessMW)
	}

	// 1. 免认证业务模块
	enroll.RegisterRoutes(deviceGroup, gormDB, logger)
	keypair.RegisterRoutes(deviceGroup)
	authapi.RegisterRoutes(deviceGroup, jwt, gormDB, redisClient, deviceAuth.ChallengeTTL, deviceAuth.TokenTTL)

	// 2. 需 device-api 认证的上报模块
	protected := deviceGroup.Group("")
	protected.Use(authmw.DeviceAuth(jwt))

	heartbeat.RegisterRoutes(protected, gormDB)
	deviceconfig.RegisterRoutes(protected, gormDB)
	status.RegisterRoutes(protected, gormDB)
	events.RegisterRoutes(protected, gormDB)
	logs.RegisterRoutes(protected, gormDB)
}

// safeGormDB 从 *db.DB 中提取 *gorm.DB，nil 安全。
func safeGormDB(database *db.DB) *gorm.DB {
	if database == nil {
		return nil
	}
	return database.DB
}
