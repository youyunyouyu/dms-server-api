// Package service 实现第三方设备接入的业务逻辑。
//
// 边界：
//   - 所有对外查询/操作先解析商家绑定账号，再做数据访问；
//   - 命令一律「先落库、后调厂商」，厂商调用结果只影响命令状态；
//   - machine_num 仅在本层内部使用，不出现在响应中。
package service

import (
	"context"
	"errors"
	"time"

	goredis "github.com/redis/go-redis/v9"
	"go.uber.org/zap"

	"dms-server-api/integrations/device"
	"dms-server-api/integrations/device/caiyunjuan"
	identityrepo "dms-server-api/modules/deviceidentity/repository"
	"dms-server-api/modules/integration/model"
	"dms-server-api/modules/integration/repository"
	"dms-server-api/modules/integration/secret"
)

// 业务哨兵错误，Handler 据此映射 HTTP 状态码。
var (
	ErrProviderNotConfigured = errors.New("integration provider is not configured")
	ErrAccountNotFound       = errors.New("integration account not found")
	ErrAccountAlreadyBound   = errors.New("merchant already bound an integration account")
	ErrAccountBoundByOther   = errors.New("integration account is bound by another merchant")
	ErrInvalidCredentials    = errors.New("invalid integration credentials")
	ErrForbidden             = errors.New("forbidden")
	ErrDeviceNotFound        = errors.New("device not found")
	ErrCallbackNotConfigured = errors.New("integration callback url is not configured")
	ErrInvalidCallback       = errors.New("invalid callback payload")
)

// Options 构造依赖。
type Options struct {
	Repo        *repository.Repository
	Identity    *identityrepo.Repository
	Redis       *goredis.Client
	Logger      *zap.Logger
	SecretKey   string
	BaseURL     string
	CallbackURL string
	Timeout     time.Duration
	SyncEnabled bool
	Now         func() time.Time
}

// Service 第三方设备接入服务。
type Service struct {
	repo        *repository.Repository
	identity    *identityrepo.Repository
	redis       *goredis.Client
	log         *zap.Logger
	secretKey   string
	baseURL     string
	callbackURL string
	timeout     time.Duration
	syncEnabled bool
	now         func() time.Time
}

// New 构造服务。
func New(opts Options) *Service {
	log := opts.Logger
	if log == nil {
		log = zap.NewNop()
	}
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	return &Service{
		repo:        opts.Repo,
		identity:    opts.Identity,
		redis:       opts.Redis,
		log:         log,
		secretKey:   opts.SecretKey,
		baseURL:     opts.BaseURL,
		callbackURL: opts.CallbackURL,
		timeout:     timeout,
		syncEnabled: opts.SyncEnabled,
		now:         now,
	}
}

// clientFor 按账号凭证构造厂商客户端。
func (s *Service) clientFor(a *model.Account) (device.Provider, error) {
	if s.baseURL == "" {
		return nil, ErrProviderNotConfigured
	}
	appSecret, err := secret.Open(s.secretKey, a.AppSecretCipher)
	if err != nil {
		return nil, err
	}
	return caiyunjuan.New(caiyunjuan.Config{
		BaseURL: s.baseURL,
		Timeout: s.timeout,
		Redis:   s.redis,
		Logger:  s.log,
	}, caiyunjuan.Credentials{
		AppID:     a.AppID,
		AppSecret: appSecret,
		Timezone:  a.Timezone,
	})
}

// activeAccount 解析商家当前生效的账号；accountID=0 时取唯一有效绑定。
func (s *Service) activeAccount(ctx context.Context, merchantID, accountID uint64) (*model.Account, error) {
	if s.repo == nil {
		return nil, repository.ErrUnavailable
	}
	provider, err := s.repo.ProviderByCode(ctx, model.ProviderCodeCaiyunjuan)
	if err != nil {
		return nil, err
	}
	if provider == nil {
		return nil, ErrProviderNotConfigured
	}
	if accountID > 0 {
		a, err := s.repo.AccountByID(ctx, accountID)
		if err != nil {
			return nil, err
		}
		if a == nil || a.ProviderID != provider.ID {
			return nil, ErrAccountNotFound
		}
		if a.MerchantID != merchantID {
			return nil, ErrForbidden
		}
		return a, nil
	}
	a, err := s.repo.ActiveAccountByMerchant(ctx, provider.ID, merchantID)
	if err != nil {
		return nil, err
	}
	if a == nil {
		return nil, ErrAccountNotFound
	}
	return a, nil
}

// mappingOf 解析设备映射，确保设备属于该账号。
func (s *Service) mappingOf(ctx context.Context, accountID, deviceID uint64) (*model.DeviceMapping, error) {
	m, err := s.repo.MappingByDevice(ctx, accountID, deviceID)
	if err != nil {
		return nil, err
	}
	if m == nil {
		return nil, ErrDeviceNotFound
	}
	return m, nil
}
