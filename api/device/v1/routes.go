// Package v1 是 Device API v1 入口。
//
// URL 前缀：/api/device/v1
//
// 职责：
//   - 设备认证（mid + device_password_hash → device-api audience token）
//   - 设备通信接口：heartbeat / config / status / events / logs
//   - 全部按幂等设计（同一份数据重复上报不应产生副作用）
//
// Centrifugo 职责边界（文档 §7.3）：
//   - 指令下发走 Centrifugo WebSocket，不走 HTTP API
//   - HTTP 只负责认证 + 上报 + 拉配置
//
// 兼容性（文档 §7.4）：
//   - 保留旧设备仍在使用的请求字段
//   - 不随意修改字段类型 / 响应结构 / 认证语义 / 通信流程
//   - 新增字段必须可选（向后兼容）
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
	"github.com/youyun/dms-server-api/modules/deviceauth"
	"github.com/youyun/dms-server-api/modules/devicecomm"
	"github.com/youyun/dms-server-api/modules/deviceidentity"
)

// RegisterRoutes 将 Device API v1 路由注册到 engine 上。
//
// 路由结构：
//
//	/api/device/v1/enroll           ← 免认证（激活码注册）
//	/api/device/v1/auth/login      ← 免认证（mid + password 换 token）
//	/api/device/v1/auth/refresh    ← 免认证
//	/api/device/v1/auth/challenge  ← 免认证（Ed25519 挑战应答）
//	/api/device/v1/auth/verify     ← 免认证（验签换 token）
//	/api/device/v1/auth/logout     ← device-api 认证
//	/api/device/v1/heartbeat       ← device-api 认证（幂等）
//	/api/device/v1/config          ← device-api 认证（幂等）
//	/api/device/v1/config/ack      ← device-api 认证（幂等）
//	/api/device/v1/status          ← device-api 认证（幂等）
//	/api/device/v1/events          ← device-api 认证（幂等，event_id 去重）
//	/api/device/v1/logs            ← device-api 认证
//
// 认证链路：
//   - 设备用 mid + device_password_hash 登录
//   - 或通过激活码注册后用 Ed25519 挑战应答换取 Token
//   - Token Audience = "device-api"（与 platform/merchant 完全隔离）
//   - Principal.Type = "device"
func RegisterRoutes(
	engine *gin.Engine,
	database *db.DB,
	jwt *auth.Manager,
	redisClient *goredis.Client,
	logger *zap.Logger,
	deviceAuth config.DeviceAuthOptions,
) {
	gormDB := safeGormDB(database)

	// Device API 顶层 group
	deviceGroup := engine.Group("/api/device/v1")

	// 1. 设备身份模块 —— 注册 / 挑战应答（全部免认证）
	deviceidentity.RegisterDeviceRoutes(deviceGroup, deviceidentity.Options{
		DB:           gormDB,
		JWT:          jwt,
		Redis:        redisClient,
		Logger:       logger,
		ChallengeTTL: deviceAuth.ChallengeTTL,
		TokenTTL:     deviceAuth.TokenTTL,
	})

	// 2. 认证模块 —— 自己内部拆分免认证/受保护子组
	deviceauth.RegisterRoutes(deviceGroup, jwt, gormDB)

	// 3. 通信接口 —— 全部要求 device-api 认证
	protected := deviceGroup.Group("")
	protected.Use(middleware.Authenticate(jwt, auth.AudienceDevice))
	devicecomm.RegisterRoutes(protected, gormDB)
}

// safeGormDB 从 *db.DB 中提取 *gorm.DB，nil 安全。
func safeGormDB(database *db.DB) *gorm.DB {
	if database == nil {
		return nil
	}
	return database.DB
}
