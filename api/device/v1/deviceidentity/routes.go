package deviceidentity

import (
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"

	"dms-server-api/internal/auth"
	goredis "dms-server-api/internal/redis"
	"dms-server-api/modules/deviceidentity/repository"
	"dms-server-api/modules/deviceidentity/service"
)

// Options 聚合设备端设备身份接口需要的依赖。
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

// RegisterRoutes 在 parent（/api/device/v1）上注册设备端身份接口。
//
//	POST /enroll
//	POST /keypair
//	POST /auth/challenge
//	POST /auth/verify
//	POST /auth/sign
//
// 以上接口均免认证；使用独立 /auth 子组，不受其他模块中间件影响。
func RegisterRoutes(parent *gin.RouterGroup, opts Options) {
	repo := newRepository(opts.DB)

	enrollmentHandler := NewEnrollmentHandler(
		service.NewEnrollmentService(repo, opts.Logger),
	)
	authHandler := NewAuthHandler(
		service.NewAuthService(repo, goredis.NewChallengeStore(opts.Redis), opts.JWT, opts.ChallengeTTL, opts.TokenTTL),
	)
	keyPairHandler := NewKeyPairHandler(service.NewKeyPairService())

	parent.POST("/enroll", enrollmentHandler.Enroll)
	parent.POST("/keypair", keyPairHandler.Generate)

	authGroup := parent.Group("/auth")
	{
		authGroup.POST("/challenge", authHandler.Challenge)
		authGroup.POST("/verify", authHandler.Verify)
		authGroup.POST("/sign", keyPairHandler.Sign)
	}
}
