package devices

import (
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"

	devicerepo "dms-server-api/modules/device/repository"
	devicesvc "dms-server-api/modules/device/service"
	identityrepo "dms-server-api/modules/deviceidentity/repository"
	identitysvc "dms-server-api/modules/deviceidentity/service"
)

// RegisterRoutes 在 parent（已挂平台端认证）上注册本业务模块的路由。
//
// 设备 CRUD：
//
//	POST   /devices
//	GET    /devices
//	GET    /devices/:id
//	PUT    /devices/:id
//	DELETE /devices/:id
//
// 设备治理（同一 /devices 资源下的子能力）：
//
//	GET  /devices/:id/credentials
//	POST /devices/:id/credentials/:key_id/revoke
//	GET  /devices/:id/fingerprints
//	POST /devices/:id/disable
//	POST /devices/:id/enable
//
// db 为 nil 时 repo 也为 nil → Service 各方法返回 ErrServiceUnavailable
// → Handler 映射为 503，不 panic。
func RegisterRoutes(parent *gin.RouterGroup, db *gorm.DB, logger *zap.Logger) {
	var repo *devicerepo.Repository
	if db != nil {
		repo = devicerepo.New(db)
	}
	h := New(devicesvc.New(repo))

	var identityRepository *identityrepo.Repository
	if db != nil {
		identityRepository = identityrepo.New(db)
	}
	credentialHandler := NewCredentialHandler(identitysvc.NewCredentialService(identityRepository, logger))

	g := parent.Group("/devices")

	g.POST("", h.Create)
	g.GET("", h.List)
	g.GET("/:id", h.Get)
	g.PUT("/:id", h.Update)
	g.DELETE("/:id", h.Delete)

	g.GET("/:id/credentials", credentialHandler.ListCredentials)
	g.POST("/:id/credentials/:key_id/revoke", credentialHandler.RevokeCredential)
	g.GET("/:id/fingerprints", credentialHandler.ListFingerprints)
	g.POST("/:id/disable", credentialHandler.DisableDevice)
	g.POST("/:id/enable", credentialHandler.EnableDevice)
}
