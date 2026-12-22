package service

import (
	"context"
	"errors"
	"fmt"

	"go.uber.org/zap"

	"github.com/youyun/dms-server-api/modules/deviceidentity/model"
	"github.com/youyun/dms-server-api/modules/deviceidentity/repository"
)

// CredentialService 负责平台端的设备治理：凭证、指纹、设备启停。
type CredentialService struct {
	repo *repository.Repository
	log  *zap.Logger
}

// NewCredentialService 通过构造函数注入依赖。
func NewCredentialService(repo *repository.Repository, log *zap.Logger) *CredentialService {
	return &CredentialService{repo: repo, log: log}
}

// ListCredentials 查询某设备的全部凭证（含已吊销）。
func (s *CredentialService) ListCredentials(ctx context.Context, mid string) ([]model.CredentialItem, error) {
	if s.repo == nil {
		return nil, ErrServiceUnavailable
	}
	if err := s.ensureDevice(ctx, mid); err != nil {
		return nil, err
	}

	rows, err := s.repo.ListCredentialsByMid(ctx, mid)
	if err != nil {
		return nil, fmt.Errorf("list credentials: %w", err)
	}
	items := make([]model.CredentialItem, 0, len(rows))
	for _, c := range rows {
		items = append(items, model.CredentialItem{
			KeyID:     c.KeyID,
			Mid:       c.Mid,
			Algorithm: c.Algorithm,
			PublicKey: c.PublicKey,
			Status:    c.Status,
			CreatedAt: c.CreatedAt,
		})
	}
	return items, nil
}

// RevokeCredential 吊销某设备的指定凭证。
// 已吊销时幂等返回 nil；凭证不属于该 MID 时返回 ErrCredentialNotFound。
func (s *CredentialService) RevokeCredential(ctx context.Context, mid, keyID string) error {
	if s.repo == nil {
		return ErrServiceUnavailable
	}
	cred, err := s.repo.FindCredentialByKeyID(ctx, keyID)
	if err != nil {
		return fmt.Errorf("find credential: %w", err)
	}
	if cred == nil || cred.Mid != mid {
		return ErrCredentialNotFound
	}
	if cred.Status == model.CredentialStatusRevoked {
		return nil
	}

	if err := s.repo.RevokeCredential(ctx, keyID); err != nil {
		if errors.Is(err, repository.ErrCredentialNotFound) {
			// 并发吊销：幂等失败
			return nil
		}
		return fmt.Errorf("revoke credential: %w", err)
	}

	audit(s.log, auditCredentialRevoke,
		zap.String("mid", mid),
		zap.String("key_id", keyID),
	)
	return nil
}

// ListFingerprints 查询设备的指纹历史（按时间倒序）。
func (s *CredentialService) ListFingerprints(ctx context.Context, mid string) ([]model.FingerprintItem, error) {
	if s.repo == nil {
		return nil, ErrServiceUnavailable
	}
	if err := s.ensureDevice(ctx, mid); err != nil {
		return nil, err
	}

	rows, err := s.repo.ListFingerprintsByMid(ctx, mid)
	if err != nil {
		return nil, fmt.Errorf("list fingerprints: %w", err)
	}
	items := make([]model.FingerprintItem, 0, len(rows))
	for _, f := range rows {
		items = append(items, model.FingerprintItem{
			ID:          f.ID,
			Mid:         f.Mid,
			Fingerprint: f.Fingerprint,
			Type:        f.Type,
			Detail:      f.Detail,
			CreatedAt:   f.CreatedAt,
		})
	}
	return items, nil
}

// DisableDevice 禁用设备：禁用后不能签发新的设备 Token。
func (s *CredentialService) DisableDevice(ctx context.Context, mid string) error {
	return s.setDeviceStatus(ctx, mid, model.DeviceStatusDisabled, auditDeviceDisable)
}

// EnableDevice 启用设备。
func (s *CredentialService) EnableDevice(ctx context.Context, mid string) error {
	return s.setDeviceStatus(ctx, mid, model.DeviceStatusActive, auditDeviceEnable)
}

func (s *CredentialService) setDeviceStatus(ctx context.Context, mid, status, action string) error {
	if s.repo == nil {
		return ErrServiceUnavailable
	}
	if err := s.repo.UpdateDeviceStatus(ctx, mid, status); err != nil {
		if errors.Is(err, repository.ErrDeviceNotFound) {
			return ErrDeviceNotFound
		}
		return fmt.Errorf("update device status: %w", err)
	}
	audit(s.log, action, zap.String("mid", mid), zap.String("status", status))
	return nil
}

// ensureDevice 校验设备存在。
func (s *CredentialService) ensureDevice(ctx context.Context, mid string) error {
	device, err := s.repo.FindDeviceByMid(ctx, mid)
	if err != nil {
		return fmt.Errorf("find device: %w", err)
	}
	if device == nil {
		return ErrDeviceNotFound
	}
	return nil
}
