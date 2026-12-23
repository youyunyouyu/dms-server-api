package auth

import (
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	internalauth "dms-server-api/internal/auth"
	"dms-server-api/internal/middleware"
	goredis "dms-server-api/internal/redis"
	devicerepo "dms-server-api/modules/device/repository"
	deviceauthservice "dms-server-api/modules/deviceauth/service"
	identityrepo "dms-server-api/modules/deviceidentity/repository"
	identityservice "dms-server-api/modules/deviceidentity/service"
)

// RegisterRoutes 在 parent（/api/device/v1）上注册本业务模块的路由。
//
//	POST /auth/login      ← 免认证
//	POST /auth/refresh    ← 免认证
//	POST /auth/challenge  ← 免认证
//	POST /auth/verify     ← 免认证
//	POST /auth/sign       ← 免认证（测试用）
//	POST /auth/logout     ← device-api 认证
//
// db 为 nil 时 repo 也为 nil，Service 各方法返回 ErrServiceUnavailable，不 panic。
func RegisterRoutes(
	parent *gin.RouterGroup,
	jwt *internalauth.Manager,
	db *gorm.DB,
	redisClient *goredis.Client,
	challengeTTL time.Duration,
	tokenTTL time.Duration,
) {
	var loginRepo *devicerepo.Repository
	if db != nil {
		loginRepo = devicerepo.New(db)
	}
	var identityRepository *identityrepo.Repository
	if db != nil {
		identityRepository = identityrepo.New(db)
	}

	h := New(
		deviceauthservice.New(jwt, loginRepo),
		identityservice.NewAuthService(
			identityRepository,
			goredis.NewChallengeStore(redisClient),
			jwt,
			challengeTTL,
			tokenTTL,
		),
		identityservice.NewKeyPairService(),
	)

	g := parent.Group("/auth")

	// 免认证
	g.POST("/login", h.Login)
	g.POST("/refresh", h.Refresh)
	g.POST("/challenge", h.Challenge)
	g.POST("/verify", h.Verify)
	g.POST("/sign", h.Sign)

	// 需 device-api 认证
	g.Use(middleware.Authenticate(jwt, internalauth.AudienceDevice))
	g.POST("/logout", h.Logout)
}
