// Package deviceidentity 的平台端路由注册。
package deviceidentity

import (
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"

	"dms-server-api/modules/deviceidentity/repository"
	"dms-server-api/modules/deviceidentity/service"
)

// Options 聚合平台端设备身份治理接口需要的依赖。
type Options struct {
	DB     *gorm.DB
	Logger *zap.Logger
}

// newRepository DB 为 nil 时返回 nil（Service 各方法返回 ErrServiceUnavailable）。
func newRepository(db *gorm.DB) *repository.Repository {
	if db == nil {
		return nil
	}
	return repository.New(db)
}

// RegisterRoutes 在 parent（已挂 platform-api 认证）上注册平台端管理接口。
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
func RegisterRoutes(parent *gin.RouterGroup, opts Options) {
	repo := newRepository(opts.DB)

	activationCodeHandler := NewActivationCodeHandler(
		service.NewActivationCodeService(repo, opts.Logger),
	)
	credentialHandler := NewCredentialHandler(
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
