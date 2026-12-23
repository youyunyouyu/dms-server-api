package enroll

import (
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"

	"dms-server-api/modules/deviceidentity/repository"
	"dms-server-api/modules/deviceidentity/service"
)

// RegisterRoutes 在 parent（/api/device/v1）上注册本业务模块的路由。
//
//	POST /enroll  ← 免认证
//
// db 为 nil 时 repo 也为 nil，Service 各方法返回 ErrServiceUnavailable，不 panic。
func RegisterRoutes(parent *gin.RouterGroup, db *gorm.DB, logger *zap.Logger) {
	var repo *repository.Repository
	if db != nil {
		repo = repository.New(db)
	}
	h := New(service.NewEnrollmentService(repo, logger))

	parent.POST("/enroll", h.Enroll)
}
