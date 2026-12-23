package deviceactivationcodes

import (
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"

	"dms-server-api/modules/deviceidentity/repository"
	"dms-server-api/modules/deviceidentity/service"
)

// RegisterRoutes 在 parent（已挂平台端认证）上注册本业务模块的路由。
//
//	POST /device-activation-codes
//	GET  /device-activation-codes
//	GET  /device-activation-codes/:id
//	POST /device-activation-codes/:id/revoke
//
// db 为 nil 时 repo 也为 nil → Service 各方法返回 ErrServiceUnavailable，不 panic。
func RegisterRoutes(parent *gin.RouterGroup, db *gorm.DB, logger *zap.Logger) {
	var repo *repository.Repository
	if db != nil {
		repo = repository.New(db)
	}
	h := New(service.NewActivationCodeService(repo, logger))

	g := parent.Group("/device-activation-codes")
	g.POST("", h.Generate)
	g.GET("", h.List)
	g.GET("/:id", h.Get)
	g.POST("/:id/revoke", h.Revoke)
}
