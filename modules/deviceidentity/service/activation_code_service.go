package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.uber.org/zap"

	"github.com/youyun/dms-server-api/modules/deviceidentity/crypto"
	"github.com/youyun/dms-server-api/modules/deviceidentity/model"
	"github.com/youyun/dms-server-api/modules/deviceidentity/repository"
)

// maxGenerateQuantity 是单次批量生成激活码的数量上限。
const maxGenerateQuantity = 500

// activationCodeLayouts 是 expires_at 允许的输入格式。
var activationCodeLayouts = []string{
	"2006-01-02 15:04:05",
	time.RFC3339,
	"2006-01-02T15:04:05",
	"2006-01-02",
}

// ActivationCodeService 负责平台端激活码的生成、查询与撤销。
type ActivationCodeService struct {
	repo *repository.Repository
	log  *zap.Logger
}

// NewActivationCodeService 通过构造函数注入依赖。
func NewActivationCodeService(repo *repository.Repository, log *zap.Logger) *ActivationCodeService {
	return &ActivationCodeService{repo: repo, log: log}
}

// Generate 批量生成激活码。
//
// 明文激活码只在本方法的返回值中出现一次，数据库只保存 SHA-256 摘要。
func (s *ActivationCodeService) Generate(ctx context.Context, req model.GenerateActivationCodesRequest, createdBy *uint64) (*model.GeneratedActivationCodesResponse, error) {
	if s.repo == nil {
		return nil, ErrServiceUnavailable
	}
	if req.Quantity <= 0 || req.Quantity > maxGenerateQuantity {
		return nil, ErrInvalidQuantity
	}

	dt, err := s.repo.FindDeviceType(ctx, req.DeviceType)
	if err != nil {
		if errors.Is(err, repository.ErrDeviceTypeNotFound) {
			return nil, ErrDeviceTypeNotFound
		}
		return nil, fmt.Errorf("find device type: %w", err)
	}

	expiresAt, ok := parseExpiresAt(req.ExpiresAt)
	if !ok || !expiresAt.After(time.Now()) {
		return nil, ErrInvalidExpiresAt
	}

	var preboundMid *string
	if req.Mid != nil && *req.Mid != "" {
		device, err := s.repo.FindDeviceByMid(ctx, *req.Mid)
		if err != nil {
			return nil, fmt.Errorf("find prebound device: %w", err)
		}
		if device == nil || device.DeviceType != dt.DeviceType {
			return nil, ErrPreboundDeviceUnavailable
		}
		mid := *req.Mid
		preboundMid = &mid
	}

	codes := make([]*model.ActivationCode, 0, req.Quantity)
	plains := make([]string, 0, req.Quantity)
	seen := make(map[string]struct{}, req.Quantity)
	for len(codes) < req.Quantity {
		plain, err := crypto.GenerateActivationCode()
		if err != nil {
			return nil, fmt.Errorf("generate activation code: %w", err)
		}
		hash := crypto.HashActivationCode(plain)
		if _, dup := seen[hash]; dup {
			continue
		}
		seen[hash] = struct{}{}
		plains = append(plains, plain)
		codes = append(codes, &model.ActivationCode{
			CodeHash:   hash,
			DeviceType: dt.DeviceType,
			Mid:        preboundMid,
			Status:     model.ActivationCodeStatusPending,
			ExpiresAt:  expiresAt,
			CreatedBy:  createdBy,
		})
	}

	if err := s.repo.CreateActivationCodes(ctx, codes); err != nil {
		return nil, fmt.Errorf("create activation codes: %w", err)
	}

	items := make([]model.ActivationCodePlain, 0, req.Quantity)
	for i, c := range codes {
		items = append(items, model.ActivationCodePlain{
			ID:             c.ID,
			ActivationCode: plains[i],
			DeviceType:     c.DeviceType,
			Mid:            c.Mid,
			ExpiresAt:      c.ExpiresAt,
		})
	}

	audit(s.log, auditActivationCodeGenerate,
		zap.String("device_type", dt.DeviceType),
		zap.Int("quantity", req.Quantity),
		zap.Time("expires_at", expiresAt),
		zap.Bool("prebound", preboundMid != nil),
	)

	return &model.GeneratedActivationCodesResponse{Items: items, Total: len(items)}, nil
}

// List 分页查询激活码（不含明文）。
func (s *ActivationCodeService) List(ctx context.Context, q model.ListActivationCodesQuery) (*model.ListActivationCodesResponse, error) {
	if q.Page <= 0 {
		return nil, ErrInvalidPaginationPage
	}
	if q.Size <= 0 || q.Size > 100 {
		return nil, ErrInvalidPaginationSize
	}
	if s.repo == nil {
		return nil, ErrServiceUnavailable
	}

	rows, total, err := s.repo.ListActivationCodes(ctx, q.Status, q.DeviceType, q.Page, q.Size)
	if err != nil {
		return nil, fmt.Errorf("list activation codes: %w", err)
	}

	items := make([]model.ActivationCodeListItem, 0, len(rows))
	for i := range rows {
		items = append(items, toActivationCodeItem(&rows[i]))
	}
	return &model.ListActivationCodesResponse{Items: items, Total: total, Page: q.Page, Size: q.Size}, nil
}

// Get 查询单个激活码详情（不含明文）。
func (s *ActivationCodeService) Get(ctx context.Context, id uint64) (*model.ActivationCodeListItem, error) {
	if s.repo == nil {
		return nil, ErrServiceUnavailable
	}
	ac, err := s.repo.FindActivationCodeByID(ctx, id)
	if err != nil {
		if errors.Is(err, repository.ErrActivationCodeNotFound) {
			return nil, ErrActivationCodeNotFound
		}
		return nil, fmt.Errorf("find activation code: %w", err)
	}
	item := toActivationCodeItem(ac)
	return &item, nil
}

// Revoke 撤销激活码。已撤销时幂等返回，已使用时拒绝。
func (s *ActivationCodeService) Revoke(ctx context.Context, id uint64) (*model.ActivationCodeListItem, error) {
	if s.repo == nil {
		return nil, ErrServiceUnavailable
	}
	ac, err := s.repo.FindActivationCodeByID(ctx, id)
	if err != nil {
		if errors.Is(err, repository.ErrActivationCodeNotFound) {
			return nil, ErrActivationCodeNotFound
		}
		return nil, fmt.Errorf("find activation code: %w", err)
	}
	if ac.Status == model.ActivationCodeStatusUsed {
		return nil, ErrActivationCodeNotRevocable
	}

	if err := s.repo.RevokeActivationCode(ctx, id); err != nil {
		if errors.Is(err, repository.ErrActivationCodeNotRevocable) {
			// 并发撤销 / 刚刚被使用：重新读取当前状态
			latest, findErr := s.repo.FindActivationCodeByID(ctx, id)
			if findErr != nil {
				return nil, fmt.Errorf("reload activation code: %w", findErr)
			}
			if latest.Status == model.ActivationCodeStatusUsed {
				return nil, ErrActivationCodeNotRevocable
			}
			item := toActivationCodeItem(latest)
			return &item, nil
		}
		return nil, fmt.Errorf("revoke activation code: %w", err)
	}

	latest, err := s.repo.FindActivationCodeByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("reload activation code: %w", err)
	}

	audit(s.log, auditActivationCodeRevoke,
		zap.Uint64("activation_code_id", id),
		zap.String("device_type", latest.DeviceType),
	)

	item := toActivationCodeItem(latest)
	return &item, nil
}

// parseExpiresAt 依次尝试支持的格式解析有效期。
func parseExpiresAt(raw string) (time.Time, bool) {
	for _, layout := range activationCodeLayouts {
		if t, err := time.ParseInLocation(layout, raw, time.Local); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// toActivationCodeItem 把 Model 转换为脱敏的列表项（不含明文激活码）。
func toActivationCodeItem(ac *model.ActivationCode) model.ActivationCodeListItem {
	return model.ActivationCodeListItem{
		ID:           ac.ID,
		CodeHashHint: codeHashHint(ac.CodeHash),
		DeviceType:   ac.DeviceType,
		Mid:          ac.Mid,
		Status:       ac.Status,
		StatusText:   activationCodeStatusText(ac.Status),
		ExpiresAt:    ac.ExpiresAt,
		UsedAt:       ac.UsedAt,
		UsedMid:      ac.UsedMid,
		UsedKeyID:    ac.UsedKeyID,
		CreatedAt:    ac.CreatedAt,
	}
}

// codeHashHint 返回摘要前缀，仅用于人工核对，无法还原明文。
func codeHashHint(hash string) string {
	const hintLen = 12
	if len(hash) <= hintLen {
		return hash
	}
	return hash[:hintLen]
}

// activationCodeStatusText 把状态码转为可读文案。
func activationCodeStatusText(status uint8) string {
	switch status {
	case model.ActivationCodeStatusPending:
		return "pending"
	case model.ActivationCodeStatusUsed:
		return "used"
	case model.ActivationCodeStatusRevoked:
		return "revoked"
	case model.ActivationCodeStatusExpired:
		return "expired"
	default:
		return "unknown"
	}
}
