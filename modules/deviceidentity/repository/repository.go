// Package repository 封装设备身份模块的 GORM 数据访问。
//
// 设计要点：
//   - 通过构造函数接收 *gorm.DB，不持有全局实例。
//   - 方法参数只接收 context.Context 与普通 struct，不接收 *gin.Context。
//   - 错误返回 error，HTTP 状态码映射由 Service / Handler 负责。
//   - 行锁（SELECT ... FOR UPDATE）仅在 MySQL 下生效，便于用 sqlite 跑单测。
package repository

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/youyun/dms-server-api/modules/deviceidentity/model"
)

// 本包哨兵错误，Service / Handler 层用 errors.Is 判断。
var (
	// ErrRepositoryUnavailable DB 未初始化。
	ErrRepositoryUnavailable = errors.New("device identity repository is unavailable")

	// ErrDeviceNotFound 设备（wm_device）不存在。
	ErrDeviceNotFound = errors.New("device not found")

	// ErrDeviceTypeNotFound 设备类型未在 wm_device_type 中登记。
	ErrDeviceTypeNotFound = errors.New("device type not found")

	// ErrActivationCodeNotFound 激活码不存在或状态已不可用。
	ErrActivationCodeNotFound = errors.New("activation code not found")

	// ErrActivationCodeNotRevocable 激活码当前状态不可撤销。
	ErrActivationCodeNotRevocable = errors.New("activation code is not revocable")

	// ErrCredentialNotFound 设备凭证不存在。
	ErrCredentialNotFound = errors.New("device credential not found")

	// ErrMIDSequenceExhausted 全局 MID 序号已达上限。
	ErrMIDSequenceExhausted = errors.New("mid sequence exhausted")

	// ErrMIDSequenceUnavailable 全局 MID 序号记录缺失。
	ErrMIDSequenceUnavailable = errors.New("mid sequence not initialized")
)

// MaxMIDSequence 是全局序号允许的最大值（5 位）。
const MaxMIDSequence = 99999

// Repository 封装设备身份相关表的数据访问。
type Repository struct {
	db *gorm.DB
}

// New 通过构造函数注入 *gorm.DB。
func New(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

// Transaction 在同一个数据库事务中执行 fn。
// 回调内拿到的是绑定 tx 的新 Repository 实例，抛出的错误会触发回滚。
func (r *Repository) Transaction(ctx context.Context, fn func(*Repository) error) error {
	if r == nil || r.db == nil {
		return ErrRepositoryUnavailable
	}
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return fn(&Repository{db: tx})
	})
}

// locking 在 MySQL 下追加 FOR UPDATE 行锁。
// sqlite（单测）不支持该语法，跳过即可。
func locking(db *gorm.DB) *gorm.DB {
	if db.Dialector != nil && db.Dialector.Name() == "mysql" {
		return db.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	return db
}

// ============================================================================
// 设备类型 / MID 序号
// ============================================================================

// FindDeviceType 按设备类型标识查询类型编码，不存在返回 ErrDeviceTypeNotFound。
func (r *Repository) FindDeviceType(ctx context.Context, deviceType string) (*model.DeviceType, error) {
	if r == nil || r.db == nil {
		return nil, ErrRepositoryUnavailable
	}
	var dt model.DeviceType
	if err := r.db.WithContext(ctx).Where("device_type = ?", deviceType).First(&dt).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrDeviceTypeNotFound
		}
		return nil, err
	}
	return &dt, nil
}

// NextMIDSequence 锁定全局序号行并返回下一个可用序号。
//
// 必须在事务内调用；序号达到上限返回 ErrMIDSequenceExhausted。
func (r *Repository) NextMIDSequence(ctx context.Context) (int, error) {
	if r == nil || r.db == nil {
		return 0, ErrRepositoryUnavailable
	}

	var seq model.MidSequence
	err := locking(r.db.WithContext(ctx)).Where("id = ?", 1).First(&seq).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return 0, ErrMIDSequenceUnavailable
		}
		return 0, err
	}
	if seq.CurrentValue >= MaxMIDSequence {
		return 0, ErrMIDSequenceExhausted
	}

	next := seq.CurrentValue + 1
	if err := r.db.WithContext(ctx).Model(&model.MidSequence{}).
		Where("id = ?", 1).
		Update("current_value", next).Error; err != nil {
		return 0, err
	}
	return next, nil
}

// ============================================================================
// 激活码
// ============================================================================

// CreateActivationCodes 批量写入激活码。
func (r *Repository) CreateActivationCodes(ctx context.Context, codes []*model.ActivationCode) error {
	if r == nil || r.db == nil {
		return ErrRepositoryUnavailable
	}
	if len(codes) == 0 {
		return nil
	}
	return r.db.WithContext(ctx).Create(&codes).Error
}

// FindActivationCodeByHashForUpdate 按摘要查询激活码并加行锁。
func (r *Repository) FindActivationCodeByHashForUpdate(ctx context.Context, codeHash string) (*model.ActivationCode, error) {
	if r == nil || r.db == nil {
		return nil, ErrRepositoryUnavailable
	}
	var ac model.ActivationCode
	err := locking(r.db.WithContext(ctx)).Where("code_hash = ?", codeHash).First(&ac).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrActivationCodeNotFound
		}
		return nil, err
	}
	return &ac, nil
}

// FindActivationCodeByID 按主键查询激活码。
func (r *Repository) FindActivationCodeByID(ctx context.Context, id uint64) (*model.ActivationCode, error) {
	if r == nil || r.db == nil {
		return nil, ErrRepositoryUnavailable
	}
	var ac model.ActivationCode
	if err := r.db.WithContext(ctx).Where("id = ?", id).First(&ac).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrActivationCodeNotFound
		}
		return nil, err
	}
	return &ac, nil
}

// ListActivationCodes 分页查询激活码，支持按状态与设备类型过滤。
func (r *Repository) ListActivationCodes(ctx context.Context, status, deviceType string, page, size int) ([]model.ActivationCode, int64, error) {
	if r == nil || r.db == nil {
		return nil, 0, ErrRepositoryUnavailable
	}

	q := r.db.WithContext(ctx).Model(&model.ActivationCode{})
	if status != "" {
		q = q.Where("status = ?", status)
	}
	if deviceType != "" {
		q = q.Where("device_type = ?", deviceType)
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var items []model.ActivationCode
	if err := q.Order("id DESC").Offset((page - 1) * size).Limit(size).Find(&items).Error; err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// RevokeActivationCode 把待使用的激活码置为已撤销。
func (r *Repository) RevokeActivationCode(ctx context.Context, id uint64) error {
	if r == nil || r.db == nil {
		return ErrRepositoryUnavailable
	}
	res := r.db.WithContext(ctx).Model(&model.ActivationCode{}).
		Where("id = ? AND status = ?", id, model.ActivationCodeStatusPending).
		Update("status", model.ActivationCodeStatusRevoked)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected != 1 {
		return ErrActivationCodeNotRevocable
	}
	return nil
}

// ConsumeActivationCode 原子消费激活码，并发下只有一个调用能成功。
func (r *Repository) ConsumeActivationCode(ctx context.Context, id uint64, mid, keyID string) error {
	if r == nil || r.db == nil {
		return ErrRepositoryUnavailable
	}
	res := r.db.WithContext(ctx).Model(&model.ActivationCode{}).
		Where("id = ? AND status = ?", id, model.ActivationCodeStatusPending).
		Updates(map[string]any{
			"status":      model.ActivationCodeStatusUsed,
			"used_at":     time.Now(),
			"used_mid":    mid,
			"used_key_id": keyID,
		})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected != 1 {
		// 已被并发请求抢先消费
		return ErrActivationCodeNotFound
	}
	return nil
}

// ============================================================================
// 设备凭证
// ============================================================================

// CreateCredential 保存设备认证凭证。
func (r *Repository) CreateCredential(ctx context.Context, c *model.Credential) error {
	if r == nil || r.db == nil {
		return ErrRepositoryUnavailable
	}
	return r.db.WithContext(ctx).Create(c).Error
}

// FindCredentialByKeyID 按 key_id 查询凭证，不存在返回 nil, nil。
func (r *Repository) FindCredentialByKeyID(ctx context.Context, keyID string) (*model.Credential, error) {
	if r == nil || r.db == nil {
		return nil, ErrRepositoryUnavailable
	}
	var c model.Credential
	if err := r.db.WithContext(ctx).Where("key_id = ?", keyID).First(&c).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &c, nil
}

// ListCredentialsByMid 查询某设备全部凭证（含已吊销），按创建时间倒序。
func (r *Repository) ListCredentialsByMid(ctx context.Context, mid string) ([]model.Credential, error) {
	if r == nil || r.db == nil {
		return nil, ErrRepositoryUnavailable
	}
	var items []model.Credential
	if err := r.db.WithContext(ctx).Where("mid = ?", mid).Order("id DESC").Find(&items).Error; err != nil {
		return nil, err
	}
	return items, nil
}

// RevokeCredential 吊销指定 key_id 的凭证。
// 已吊销时返回 ErrCredentialNotFound，由 Service 做幂等判断。
func (r *Repository) RevokeCredential(ctx context.Context, keyID string) error {
	if r == nil || r.db == nil {
		return ErrRepositoryUnavailable
	}
	res := r.db.WithContext(ctx).Model(&model.Credential{}).
		Where("key_id = ? AND status = ?", keyID, model.CredentialStatusActive).
		Update("status", model.CredentialStatusRevoked)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected != 1 {
		return ErrCredentialNotFound
	}
	return nil
}

// HasActiveCredential 判断设备是否已有有效凭证。
func (r *Repository) HasActiveCredential(ctx context.Context, mid string) (bool, error) {
	if r == nil || r.db == nil {
		return false, ErrRepositoryUnavailable
	}
	var count int64
	if err := r.db.WithContext(ctx).Model(&model.Credential{}).
		Where("mid = ? AND status = ?", mid, model.CredentialStatusActive).
		Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

// ============================================================================
// 设备指纹
// ============================================================================

// CreateFingerprint 追加一条设备指纹记录。
func (r *Repository) CreateFingerprint(ctx context.Context, f *model.Fingerprint) error {
	if r == nil || r.db == nil {
		return ErrRepositoryUnavailable
	}
	return r.db.WithContext(ctx).Create(f).Error
}

// ListFingerprintsByMid 查询设备指纹历史，按时间倒序。
func (r *Repository) ListFingerprintsByMid(ctx context.Context, mid string) ([]model.Fingerprint, error) {
	if r == nil || r.db == nil {
		return nil, ErrRepositoryUnavailable
	}
	var items []model.Fingerprint
	if err := r.db.WithContext(ctx).Where("mid = ?", mid).Order("id DESC").Find(&items).Error; err != nil {
		return nil, err
	}
	return items, nil
}

// ============================================================================
// 设备主体（存量表 wm_device）
// ============================================================================

func (r *Repository) findDevice(ctx context.Context, query string, arg any) (*model.DeviceRow, error) {
	var d model.DeviceRow
	err := r.db.WithContext(ctx).
		Select("id", "mid", "device_type", "shop_id", "status").
		Where(query, arg).
		First(&d).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &d, nil
}

// FindDeviceByMid 按 MID 查询设备最小信息，不存在返回 nil, nil。
func (r *Repository) FindDeviceByMid(ctx context.Context, mid string) (*model.DeviceRow, error) {
	if r == nil || r.db == nil {
		return nil, ErrRepositoryUnavailable
	}
	return r.findDevice(ctx, "mid = ?", mid)
}

// FindDeviceByID 按主键查询设备最小信息，不存在返回 nil, nil。
func (r *Repository) FindDeviceByID(ctx context.Context, id uint64) (*model.DeviceRow, error) {
	if r == nil || r.db == nil {
		return nil, ErrRepositoryUnavailable
	}
	return r.findDevice(ctx, "id = ?", id)
}

// CreateDevice 在 wm_device 中创建新设备，成功后回填自增 ID。
func (r *Repository) CreateDevice(ctx context.Context, d *model.DeviceInsert) error {
	if r == nil || r.db == nil {
		return ErrRepositoryUnavailable
	}
	return r.db.WithContext(ctx).Create(d).Error
}

// UpdateDeviceStatus 更新设备状态，设备不存在返回 ErrDeviceNotFound。
func (r *Repository) UpdateDeviceStatus(ctx context.Context, mid, status string) error {
	if r == nil || r.db == nil {
		return ErrRepositoryUnavailable
	}
	res := r.db.WithContext(ctx).Model(&model.DeviceRow{}).
		Where("mid = ?", mid).
		Update("status", status)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected != 1 {
		return ErrDeviceNotFound
	}
	return nil
}
