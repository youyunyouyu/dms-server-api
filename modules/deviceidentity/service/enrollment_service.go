package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"go.uber.org/zap"

	"github.com/google/uuid"

	"github.com/youyun/dms-server-api/modules/deviceidentity/crypto"
	"github.com/youyun/dms-server-api/modules/deviceidentity/model"
	"github.com/youyun/dms-server-api/modules/deviceidentity/repository"
)

// EnrollmentService 负责设备首次注册（一次性激活码 + Ed25519 公钥）。
type EnrollmentService struct {
	repo *repository.Repository
	log  *zap.Logger
}

// NewEnrollmentService 通过构造函数注入依赖。
func NewEnrollmentService(repo *repository.Repository, log *zap.Logger) *EnrollmentService {
	return &EnrollmentService{repo: repo, log: log}
}

// Enroll 在单个 MySQL 事务内完成：
// 激活码校验 → MID 分配（或预绑定校验）→ 设备主体创建 → 凭证保存 → 指纹保存 → 激活码消费。
func (s *EnrollmentService) Enroll(ctx context.Context, req model.EnrollRequest) (*model.EnrollResponse, error) {
	if s.repo == nil {
		return nil, ErrServiceUnavailable
	}

	// 1. 预校验：公钥必须合法，失败不做任何数据库写入
	pub, err := crypto.ParsePublicKey(req.PublicKey)
	if err != nil {
		return nil, ErrInvalidPublicKey
	}
	if req.ActivationCode == "" || req.Fingerprint == "" {
		return nil, ErrActivationCodeInvalid
	}
	codeHash := crypto.HashActivationCode(req.ActivationCode)

	// 2. device_info 序列化为 JSON 字符串（无内容时存 NULL）
	var detail *string
	if len(req.DeviceInfo) > 0 {
		raw, err := json.Marshal(req.DeviceInfo)
		if err != nil {
			return nil, fmt.Errorf("marshal device info: %w", err)
		}
		s := string(raw)
		detail = &s
	}

	publicKey := crypto.EncodePublicKey(pub)

	var result *model.EnrollResponse
	prebound := false
	txErr := s.repo.Transaction(ctx, func(tx *repository.Repository) error {
		// 2.1 锁定并校验激活码
		ac, err := tx.FindActivationCodeByHashForUpdate(ctx, codeHash)
		if err != nil {
			if errors.Is(err, repository.ErrActivationCodeNotFound) {
				return ErrActivationCodeInvalid
			}
			return fmt.Errorf("lock activation code: %w", err)
		}
		if ac.Status != model.ActivationCodeStatusPending || !ac.ExpiresAt.After(time.Now()) {
			return ErrActivationCodeInvalid
		}

		// 2.2 设备类型类型编码必须已登记
		dt, err := tx.FindDeviceType(ctx, ac.DeviceType)
		if err != nil {
			if errors.Is(err, repository.ErrDeviceTypeNotFound) {
				return ErrActivationCodeInvalid
			}
			return fmt.Errorf("find device type: %w", err)
		}

		// 2.3 分配 MID：预绑定复用，未预绑定从全局序号分配
		mid, err := s.resolveMid(ctx, tx, ac, dt)
		if err != nil {
			return err
		}

		// 2.4 未预绑定时创建新的设备主体
		newDevice := ac.Mid == nil || *ac.Mid == ""
		prebound = !newDevice
		if newDevice {
			deviceName := req.DeviceName
			if deviceName == "" {
				deviceName = mid
			}
			device := &model.DeviceInsert{
				ShopID:             req.ShopID,
				Mid:                mid,
				DeviceName:         deviceName,
				DeviceType:         ac.DeviceType,
				DeviceMAC:          req.DeviceMAC,
				DevicePasswordHash: "",
				OnlineStatus:       "offline",
				ClientVersion:      req.ClientVersion,
				Status:             model.DeviceStatusActive,
			}
			if err := tx.CreateDevice(ctx, device); err != nil {
				return fmt.Errorf("create device: %w", err)
			}
		}

		// 2.5 保存凭证
		keyID := uuid.NewString()
		cred := &model.Credential{
			Mid:       mid,
			KeyID:     keyID,
			Algorithm: "Ed25519",
			PublicKey: publicKey,
			Status:    model.CredentialStatusActive,
		}
		if err := tx.CreateCredential(ctx, cred); err != nil {
			return fmt.Errorf("create credential: %w", err)
		}

		// 2.6 保存指纹
		fingerprint := &model.Fingerprint{
			Mid:         mid,
			Fingerprint: req.Fingerprint,
			Type:        req.FingerprintType,
			Detail:      detail,
		}
		if err := tx.CreateFingerprint(ctx, fingerprint); err != nil {
			return fmt.Errorf("create fingerprint: %w", err)
		}

		// 2.7 原子消费激活码（并发下只有一个事务能成功）
		if err := tx.ConsumeActivationCode(ctx, ac.ID, mid, keyID); err != nil {
			if errors.Is(err, repository.ErrActivationCodeNotFound) {
				return ErrActivationCodeInvalid
			}
			return fmt.Errorf("consume activation code: %w", err)
		}

		result = &model.EnrollResponse{
			Mid:        mid,
			KeyID:      keyID,
			DeviceType: ac.DeviceType,
			Status:     "registered",
		}
		return nil
	})
	if txErr != nil {
		if errors.Is(txErr, ErrMIDSequenceExhausted) {
			return nil, ErrMIDSequenceExhausted
		}
		if errors.Is(txErr, repository.ErrMIDSequenceUnavailable) {
			return nil, ErrServiceUnavailable
		}
		return nil, txErr
	}

	audit(s.log, auditDeviceEnroll,
		zap.String("mid", result.Mid),
		zap.String("key_id", result.KeyID),
		zap.String("device_type", result.DeviceType),
		zap.Bool("prebound", prebound),
	)

	return result, nil
}

// resolveMid 计算本次注册使用的 MID。
//
// 预绑定：校验设备存在、类型匹配、无有效凭证，不消耗全局序号。
// 未预绑定：锁定全局序号行并分配下一个序号。
func (s *EnrollmentService) resolveMid(ctx context.Context, tx *repository.Repository, ac *model.ActivationCode, dt *model.DeviceType) (string, error) {
	if ac.Mid != nil && *ac.Mid != "" {
		device, err := tx.FindDeviceByMid(ctx, *ac.Mid)
		if err != nil {
			return "", fmt.Errorf("find prebound device: %w", err)
		}
		if device == nil || device.DeviceType != ac.DeviceType {
			return "", ErrPreboundDeviceUnavailable
		}
		hasCredential, err := tx.HasActiveCredential(ctx, *ac.Mid)
		if err != nil {
			return "", fmt.Errorf("check active credential: %w", err)
		}
		if hasCredential {
			return "", ErrPreboundDeviceUnavailable
		}
		return *ac.Mid, nil
	}

	seq, err := tx.NextMIDSequence(ctx)
	if err != nil {
		if errors.Is(err, repository.ErrMIDSequenceExhausted) {
			return "", ErrMIDSequenceExhausted
		}
		return "", fmt.Errorf("next mid sequence: %w", err)
	}
	return fmt.Sprintf("%s6%05d", dt.TypeCode, seq), nil
}
