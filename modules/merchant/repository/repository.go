// Package repository 封装 merchant 模块的 GORM 数据访问。
//
// 设计要点：
//   - Repository 层通过构造函数接收 *gorm.DB
//   - 所有查询都带 merchant_id 数据隔离条件（不能只靠 Handler 过滤）
package repository

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"

	"dms-server-api/modules/merchant/model"
)

var (
	ErrMerchantNotFound = errors.New("merchant not found")
)

// notDeleted 软删过滤条件：deleted_at 为 0 表示有效行。
const notDeleted = "deleted_at = 0"

// Repository 封装商家 + 商家成员的数据访问。
type Repository struct {
	db *gorm.DB
}

func New(db *gorm.DB) *Repository { return &Repository{db: db} }

// Transaction 在单个事务内执行 fn，fn 内应使用 WithTx 得到的 Repository。
func (r *Repository) Transaction(ctx context.Context, fn func(tx *gorm.DB) error) error {
	return r.db.WithContext(ctx).Transaction(fn)
}

// WithTx 返回绑定事务的 Repository 副本。
func (r *Repository) WithTx(tx *gorm.DB) *Repository { return &Repository{db: tx} }

// MerchantRepo 子接口风格 —— Profile 查询
func (r *Repository) FindMerchantByID(ctx context.Context, merchantID uint64) (*model.Merchant, error) {
	var m model.Merchant
	err := r.db.WithContext(ctx).Where("id = ? AND "+notDeleted, merchantID).First(&m).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrMerchantNotFound
		}
		return nil, err
	}
	return &m, nil
}

// FindMerchantByCode 按编码查商户（唯一性检查），不存在返回 nil, nil。
func (r *Repository) FindMerchantByCode(ctx context.Context, code string) (*model.Merchant, error) {
	var m model.Merchant
	err := r.db.WithContext(ctx).Where("code = ? AND "+notDeleted, code).First(&m).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &m, nil
}

// FindMerchantPage 分页查询商户，返回当页数据与总数。
func (r *Repository) FindMerchantPage(ctx context.Context, page, size int) ([]model.Merchant, int64, error) {
	var items []model.Merchant
	var total int64

	if err := r.db.WithContext(ctx).Model(&model.Merchant{}).Where(notDeleted).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if err := r.db.WithContext(ctx).
		Where(notDeleted).
		Order("id DESC").
		Offset((page - 1) * size).
		Limit(size).
		Find(&items).Error; err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// CreateMerchant 创建商户：code 为空时省略该列，让库按 uk_code(code, deleted_at)
// 的 NULL 语义插入，避免多个未编码商户撞唯一键。
func (r *Repository) CreateMerchant(ctx context.Context, m *model.Merchant) error {
	q := r.db.WithContext(ctx)
	if m.Code == "" {
		q = q.Omit("Code")
	}
	return q.Create(m).Error
}

// DeleteMerchant 软删除商户（写 deleted_at 时间戳），不存在时返回 ErrMerchantNotFound。
func (r *Repository) DeleteMerchant(ctx context.Context, merchantID uint64) error {
	result := r.db.WithContext(ctx).
		Model(&model.Merchant{}).
		Where("id = ? AND "+notDeleted, merchantID).
		Update("deleted_at", time.Now().Unix())
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrMerchantNotFound
	}
	return nil
}

func (r *Repository) UpdateMerchant(ctx context.Context, merchantID uint64, updates map[string]any) (*model.Merchant, error) {
	result := r.db.WithContext(ctx).Model(&model.Merchant{}).Where("id = ? AND "+notDeleted, merchantID).Updates(updates)
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected == 0 {
		return nil, ErrMerchantNotFound
	}
	return r.FindMerchantByID(ctx, merchantID)
}

// FindMerchantByUserID 通过用户所属商户（wm_users.merchant_id）反查商户，登录时用。
// 返回 0 表示该用户未绑定商户，或商户已删除 / 已停用（此时商户端登录被拒）。
func (r *Repository) FindMerchantByUserID(ctx context.Context, userID uint) (uint64, string, error) {
	var user struct {
		MerchantID uint64 `gorm:"column:merchant_id"`
	}
	err := r.db.WithContext(ctx).
		Table("wm_users").
		Select("merchant_id").
		Where("id = ? AND deleted_at = 0", userID).
		Take(&user).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return 0, "", nil
		}
		return 0, "", err
	}
	if user.MerchantID == 0 {
		return 0, "", nil
	}

	merchant, err := r.FindMerchantByID(ctx, user.MerchantID)
	if err != nil {
		if errors.Is(err, ErrMerchantNotFound) {
			return 0, "", nil
		}
		return 0, "", err
	}
	if merchant.Status != "active" {
		return 0, "", nil
	}
	return merchant.ID, merchant.Name, nil
}
