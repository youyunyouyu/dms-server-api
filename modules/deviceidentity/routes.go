// Package deviceidentity 是设备身份注册与认证模块。
//
// 目录结构：
//
//	model/       GORM Model 与请求/响应 DTO
//	crypto/      激活码 / Ed25519 / nonce / 签名内容 纯函数
//	repository/  GORM 数据访问（含事务与行锁）
//	service/     业务逻辑与哨兵错误
//	handler/     HTTP Handler
//	routes.go    设备端与平台端路由注册
//
// 依赖方向：handler → service → repository → gorm.DB。
// 设备端接口免认证；平台端接口由调用方挂 platform-api 认证中间件。
package deviceidentity

import (
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"

	"github.com/youyun/dms-server-api/internal/auth"
	goredis "github.com/youyun/dms-server-api/internal/redis"
	"github.com/youyun/dms-server-api/modules/deviceidentity/handler"
	"github.com/youyun/dms-server-api/modules/deviceidentity/repository"
	"github.com/youyun/dms-server-api/modules/deviceidentity/service"
)

// Options 聚合设备身份模块需要的依赖。
type Options struct {
	DB           *gorm.DB
	JWT          *auth.Manager
	Redis        *goredis.Client
	Logger       *zap.Logger
	ChallengeTTL time.Duration
	TokenTTL     time.Duration
}

// newRepository DB 为 nil 时返回 nil（Service 各方法返回 ErrServiceUnavailable）。
func newRepository(db *gorm.DB) *repository.Repository {
	if db == nil {
		return nil
	}
	return repository.New(db)
}

// RegisterDeviceRoutes 在 parent（/api/device/v1）上注册设备端接口。
//
//	POST /enroll
//	POST /auth/challenge
//	POST /auth/verify
//
// 三个接口均免认证；使用独立 /auth 子组，不受其他模块中间件影响。
func RegisterDeviceRoutes(parent *gin.RouterGroup, opts Options) {
	repo := newRepository(opts.DB)

	enrollmentHandler := handler.NewEnrollmentHandler(
		service.NewEnrollmentService(repo, opts.Logger),
	)
	authHandler := handler.NewAuthHandler(
		service.NewAuthService(repo, goredis.NewChallengeStore(opts.Redis), opts.JWT, opts.ChallengeTTL, opts.TokenTTL),
	)

	parent.POST("/enroll", enrollmentHandler.Enroll)

	authGroup := parent.Group("/auth")
	{
		authGroup.POST("/challenge", authHandler.Challenge)
		authGroup.POST("/verify", authHandler.Verify)
	}
}

// RegisterPlatformRoutes 在 parent（已挂 platform-api 认证）上注册平台端管理接口。
//
//	POST /device-activation-codes
//	GET  /device-activation-codes
//	GET  /device-activation-codes/:id
//	POST /device-activation-codes/:id/revoke
//	GET  /devices/:id/credentials
//	POST /devices/:id/credentials/:key_id/revoke
//	GET  /devices/:id/fingerprints
//	POST /devices/:id/disable
//	POST /devices/:id/enable
//
// 注意：devices 下的路径参数统一用 :id（避免与既有 /devices/:id 的 gin wildcard 冲突），
// Handler 内按设备 MID 语义处理。
func RegisterPlatformRoutes(parent *gin.RouterGroup, opts Options) {
	repo := newRepository(opts.DB)

	activationCodeHandler := handler.NewActivationCodeHandler(
		service.NewActivationCodeService(repo, opts.Logger),
	)
	credentialHandler := handler.NewCredentialHandler(
		service.NewCredentialService(repo, opts.Logger),
	)

	acGroup := parent.Group("/device-activation-codes")
	{
		acGroup.POST("", activationCodeHandler.Generate)
		acGroup.GET("", activationCodeHandler.List)
		acGroup.GET("/:id", activationCodeHandler.Get)
		acGroup.POST("/:id/revoke", activationCodeHandler.Revoke)
	}

	deviceGroup := parent.Group("/devices")
	{
		deviceGroup.GET("/:id/credentials", credentialHandler.ListCredentials)
		deviceGroup.POST("/:id/credentials/:key_id/revoke", credentialHandler.RevokeCredential)
		deviceGroup.GET("/:id/fingerprints", credentialHandler.ListFingerprints)
		deviceGroup.POST("/:id/disable", credentialHandler.DisableDevice)
		deviceGroup.POST("/:id/enable", credentialHandler.EnableDevice)
	}
}
