package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"dms-server-api/internal/auth"
	goredis "dms-server-api/internal/redis"
	"dms-server-api/modules/deviceidentity/crypto"
	"dms-server-api/modules/deviceidentity/model"
	"dms-server-api/modules/deviceidentity/repository"
)

// AuthService 负责设备 Challenge-Response 认证与设备 JWT 签发。
type AuthService struct {
	repo         *repository.Repository
	store        *goredis.ChallengeStore
	jwt          *auth.Manager
	challengeTTL time.Duration
	tokenTTL     time.Duration
}

// NewAuthService 通过构造函数注入依赖。
// challengeTTL / tokenTTL 非法时回退到 60s / 1h。
func NewAuthService(
	repo *repository.Repository,
	store *goredis.ChallengeStore,
	jwt *auth.Manager,
	challengeTTL, tokenTTL time.Duration,
) *AuthService {
	if store == nil {
		store = goredis.NewChallengeStore(nil)
	}
	if challengeTTL <= 0 {
		challengeTTL = 60 * time.Second
	}
	if tokenTTL <= 0 {
		tokenTTL = time.Hour
	}
	return &AuthService{
		repo:         repo,
		store:        store,
		jwt:          jwt,
		challengeTTL: challengeTTL,
		tokenTTL:     tokenTTL,
	}
}

// CreateChallenge 为设备下发一次性 nonce。
//
// Redis 不可用时返回 ErrChallengeStoreUnavailable（fail-closed）。
func (s *AuthService) CreateChallenge(ctx context.Context, req model.ChallengeRequest) (*model.ChallengeResponse, error) {
	if s.repo == nil || s.jwt == nil {
		return nil, ErrServiceUnavailable
	}
	if _, _, err := s.loadActiveCredential(ctx, req.Mid, req.KeyID); err != nil {
		return nil, err
	}
	if !s.store.Available() {
		return nil, ErrChallengeStoreUnavailable
	}

	nonce, err := crypto.NewNonce()
	if err != nil {
		return nil, fmt.Errorf("generate nonce: %w", err)
	}
	ch := goredis.Challenge{
		Mid:     req.Mid,
		KeyID:   req.KeyID,
		Purpose: model.ChallengePurposeDeviceAuth,
	}
	if err := s.store.Save(ctx, crypto.HashNonce(nonce), ch, s.challengeTTL); err != nil {
		return nil, ErrChallengeStoreUnavailable
	}

	return &model.ChallengeResponse{
		Nonce:     nonce,
		ExpiresIn: int64(s.challengeTTL.Seconds()),
		Algorithm: "Ed25519",
	}, nil
}

// VerifyChallenge 验证设备签名，成功后原子消费 Challenge 并签发设备 JWT。
//
// 顺序约束：先验签，再消费 Challenge。错误签名不会消耗合法 Challenge。
func (s *AuthService) VerifyChallenge(ctx context.Context, req model.VerifyRequest) (*auth.TokenPair, error) {
	if s.repo == nil || s.jwt == nil {
		return nil, ErrServiceUnavailable
	}
	if !s.store.Available() {
		return nil, ErrChallengeStoreUnavailable
	}

	device, cred, err := s.loadActiveCredential(ctx, req.Mid, req.KeyID)
	if err != nil {
		return nil, err
	}

	// 1. 验签（失败不消费 Challenge）
	pub, err := crypto.ParsePublicKey(cred.PublicKey)
	if err != nil {
		return nil, ErrAuthFailed
	}
	payload := crypto.BuildAuthPayload(req.Mid, req.KeyID, req.Nonce)
	if !crypto.VerifySignature(pub, payload, req.Signature) {
		return nil, ErrAuthFailed
	}

	// 2. 原子消费 Challenge（绑定 mid / key_id / purpose）
	ch := goredis.Challenge{
		Mid:     req.Mid,
		KeyID:   req.KeyID,
		Purpose: model.ChallengePurposeDeviceAuth,
	}
	if err := s.store.Consume(ctx, crypto.HashNonce(req.Nonce), ch); err != nil {
		if errors.Is(err, goredis.ErrChallengeStoreUnavailable) {
			return nil, ErrChallengeStoreUnavailable
		}
		return nil, ErrAuthFailed
	}

	// 3. 签发设备专用 JWT（sub 保持数字设备 ID，兼容 devicecomm）
	//    DeviceClaims 仅承载 MID（规范 §3.4 明确：不放 KeyID / ShopIDs / Permissions）。
	// 4. 签发设备专用 JWT（sub 保持数字设备 ID，兼容 devicecomm）
	channels := []string{"$device:" + req.Mid + ":cmd"}
	info := map[string]string{
		"mid": req.Mid,
	}
	infoB, _ := json.Marshal(info)
	claims := auth.DeviceClaims{
		BaseClaims: auth.BaseClaims{Subject: strconv.FormatUint(device.ID, 10)},
		MID:        req.Mid,
		Info:       json.RawMessage(infoB),
		Channels:   channels,
	}

	token, err := s.jwt.SignDeviceWithTTL(claims, s.tokenTTL)
	if err != nil {
		return nil, fmt.Errorf("sign device token: %w", err)
	}

	return &auth.TokenPair{
		AccessToken: token,
		TokenType:   "Bearer",
		ExpiresIn:   int64(s.tokenTTL.Seconds()),
	}, nil
}

// loadActiveCredential 校验设备状态与凭证归属/有效性。
// 任何不可用情况统一返回 ErrAuthFailed，不区分具体原因。
func (s *AuthService) loadActiveCredential(ctx context.Context, mid, keyID string) (*model.DeviceRow, *model.Credential, error) {
	device, err := s.repo.FindDeviceByMid(ctx, mid)
	if err != nil {
		return nil, nil, fmt.Errorf("find device: %w", err)
	}
	if device == nil || device.Status != model.DeviceStatusActive {
		return nil, nil, ErrAuthFailed
	}

	cred, err := s.repo.FindCredentialByKeyID(ctx, keyID)
	if err != nil {
		return nil, nil, fmt.Errorf("find credential: %w", err)
	}
	if cred == nil || cred.Mid != mid || cred.Status != model.CredentialStatusActive {
		return nil, nil, ErrAuthFailed
	}
	if cred.Algorithm != "Ed25519" {
		return nil, nil, ErrAuthFailed
	}
	return device, cred, nil
}
