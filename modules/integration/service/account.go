package service

import (
	"context"
	"errors"
	"strings"

	"go.uber.org/zap"

	"dms-server-api/integrations/device"
	"dms-server-api/integrations/device/caiyunjuan"
	"dms-server-api/modules/integration/model"
	"dms-server-api/modules/integration/secret"
)

// BindAccount 绑定厂商账号：先用凭证换 token 验证，成功后才落库。
func (s *Service) BindAccount(ctx context.Context, merchantID uint64, req model.BindAccountRequest) (*model.AccountResponse, error) {
	provider, err := s.repo.ProviderByCode(ctx, model.ProviderCodeCaiyunjuan)
	if err != nil {
		return nil, err
	}
	if provider == nil {
		return nil, ErrProviderNotConfigured
	}
	if s.baseURL == "" {
		return nil, ErrProviderNotConfigured
	}

	existing, err := s.repo.ActiveAccountByMerchant(ctx, provider.ID, merchantID)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return nil, ErrAccountAlreadyBound
	}

	timezone := 8
	if req.Timezone != nil {
		timezone = *req.Timezone
	}
	client, err := caiyunjuan.New(caiyunjuan.Config{
		BaseURL: s.baseURL, Timeout: s.timeout, Redis: s.redis, Logger: s.log,
	}, caiyunjuan.Credentials{
		AppID: strings.TrimSpace(req.AppID), AppSecret: req.AppSecret, Timezone: timezone,
	})
	if err != nil {
		return nil, err
	}
	profile, err := client.Profile(ctx)
	if err != nil {
		var apiErr *device.APIError
		if errors.As(err, &apiErr) {
			return nil, ErrInvalidCredentials
		}
		return nil, err
	}
	if profile.Timezone != 0 {
		timezone = profile.Timezone
	}

	occupied, err := s.repo.AccountByProviderAccountID(ctx, provider.ID, profile.ID)
	if err != nil {
		return nil, err
	}
	if occupied != nil {
		if occupied.MerchantID == merchantID {
			return nil, ErrAccountAlreadyBound
		}
		return nil, ErrAccountBoundByOther
	}

	cipher, err := secret.Seal(s.secretKey, req.AppSecret)
	if err != nil {
		return nil, err
	}
	now := s.now()
	account := &model.Account{
		ProviderID:      provider.ID,
		MerchantID:      merchantID,
		AccountID:       profile.ID,
		AppID:           strings.TrimSpace(req.AppID),
		AppSecretCipher: cipher,
		AccountName:     profile.Name,
		Mobile:          profile.Mobile,
		Email:           profile.Email,
		Timezone:        timezone,
		Status:          model.AccountStatusActive,
		BoundAt:         &now,
	}
	if err := s.repo.CreateAccount(ctx, account); err != nil {
		return nil, err
	}
	if err := s.repo.CreateSyncs(ctx, account.ID); err != nil {
		return nil, err
	}
	// 首次同步由 worker 调度：同步行 next_run_at=now，下一个 tick 即可拉起。
	return accountResponse(account, model.ProviderCodeCaiyunjuan), nil
}

// GetAccount 查询绑定详情。
func (s *Service) GetAccount(ctx context.Context, merchantID, accountID uint64) (*model.AccountResponse, error) {
	a, err := s.activeAccount(ctx, merchantID, accountID)
	if err != nil {
		return nil, err
	}
	return accountResponse(a, model.ProviderCodeCaiyunjuan), nil
}

// UnbindAccount 解绑：尽力撤销厂商 token，随后软删绑定并停止后续同步。
func (s *Service) UnbindAccount(ctx context.Context, merchantID, accountID uint64) error {
	a, err := s.activeAccount(ctx, merchantID, accountID)
	if err != nil {
		return err
	}
	if client, err := s.clientFor(a); err == nil {
		if err := client.Revoke(ctx); err != nil {
			s.log.Warn("revoke provider token failed", zap.Uint64("account_id", a.ID), zap.Error(err))
		}
	}
	return s.repo.UnbindAccount(ctx, a.ID, s.now())
}

func accountResponse(a *model.Account, providerCode string) *model.AccountResponse {
	return &model.AccountResponse{
		ID:           a.ID,
		ProviderCode: providerCode,
		AccountID:    a.AccountID,
		AppID:        a.AppID,
		AccountName:  a.AccountName,
		Mobile:       a.Mobile,
		Email:        a.Email,
		Timezone:     a.Timezone,
		Status:       a.Status,
		BoundAt:      a.BoundAt,
	}
}
