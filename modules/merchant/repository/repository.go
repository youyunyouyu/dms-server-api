// Package repository 封装 merchant 模块的 GORM 数据访问。
//
// 设计要点：
//   - Repository 层通过构造函数接收 *gorm.DB
//   - 所有查询都带 merchant_id 数据隔离条件（不能只靠 Handler 过滤）
package repository

import (
	"context"
	"errors"

	"gorm.io/gorm"

	"dms-server-api/modules/merchant/model"
)

var (
	ErrMerchantNotFound = errors.New("merchant not found")
	ErrMemberNotFound   = errors.New("member not found")
	ErrMemberExists     = errors.New("member already belongs to this merchant")
)

// Repository 封装商家 + 商家成员的数据访问。
type Repository struct {
	db *gorm.DB
}

func New(db *gorm.DB) *Repository { return &Repository{db: db} }

// MerchantRepo 子接口风格 —— Profile 查询
func (r *Repository) FindMerchantByID(ctx context.Context, merchantID uint64) (*model.Merchant, error) {
	var m model.Merchant
	err := r.db.WithContext(ctx).Where("id = ?", merchantID).First(&m).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrMerchantNotFound
		}
		return nil, err
	}
	return &m, nil
}

func (r *Repository) UpdateMerchant(ctx context.Context, merchantID uint64, updates map[string]any) (*model.Merchant, error) {
	result := r.db.WithContext(ctx).Model(&model.Merchant{}).Where("id = ?", merchantID).Updates(updates)
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected == 0 {
		return nil, ErrMerchantNotFound
	}
	return r.FindMerchantByID(ctx, merchantID)
}

// FindMemberByUserEmail 通过 user.email 查 member（用于邀请时检查用户是否存在）。
// 内部 join wm_users 表（deleted_at = 0 才是有效用户）。
func (r *Repository) FindMemberByUserEmail(ctx context.Context, merchantID uint64, email string) (*model.MerchantMember, error) {
	var member model.MerchantMember
	err := r.db.WithContext(ctx).
		Table("sys_merchant_members AS mm").
		Joins("JOIN wm_users AS u ON u.id = mm.user_id").
		Where("mm.merchant_id = ? AND u.email = ? AND u.deleted_at = 0", merchantID, email).
		First(&member).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &member, nil
}

// FindUserByEmail 查 wm_users 表（邀请时校验用户是否存在）。
func (r *Repository) FindUserByEmail(ctx context.Context, email string) (uint, string, error) {
	var user struct {
		ID    uint   `gorm:"column:id"`
		Name  string `gorm:"column:name"`
		Email string `gorm:"column:email"`
	}
	err := r.db.WithContext(ctx).Table("wm_users").Select("id, name, email").Where("email = ? AND deleted_at = 0", email).First(&user).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return 0, "", nil
		}
		return 0, "", err
	}
	return user.ID, user.Name, nil
}

// CreateMember 创建成员（必须在同一个事务里做唯一性检查，这里简化）。
func (r *Repository) CreateMember(ctx context.Context, member *model.MerchantMember) error {
	return r.db.WithContext(ctx).Create(member).Error
}

// FindMemberByID 按成员 ID 查，强制 merchant_id 条件（防越权）。
func (r *Repository) FindMemberByID(ctx context.Context, merchantID, memberID uint64) (*model.MerchantMember, error) {
	var m model.MerchantMember
	err := r.db.WithContext(ctx).
		Where("id = ? AND merchant_id = ?", memberID, merchantID).
		First(&m).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrMemberNotFound
		}
		return nil, err
	}
	return &m, nil
}

// UpdateMemberRole 更新成员角色（强制 merchant_id 条件）。
func (r *Repository) UpdateMemberRole(ctx context.Context, merchantID, memberID uint64, role string) error {
	result := r.db.WithContext(ctx).
		Model(&model.MerchantMember{}).
		Where("id = ? AND merchant_id = ?", memberID, merchantID).
		Update("role", role)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrMemberNotFound
	}
	return nil
}

// DeleteMember 删除成员（强制 merchant_id 条件）。
func (r *Repository) DeleteMember(ctx context.Context, merchantID, memberID uint64) error {
	result := r.db.WithContext(ctx).
		Where("id = ? AND merchant_id = ?", memberID, merchantID).
		Delete(&model.MerchantMember{})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrMemberNotFound
	}
	return nil
}

// ListMembers 列出商家所有成员（带 user 名称/邮箱 join）。
func (r *Repository) ListMembers(ctx context.Context, merchantID uint64, page, size int) ([]model.MerchantMemberBrief, int64, error) {
	var items []model.MerchantMemberBrief
	var total int64

	q := r.db.WithContext(ctx).
		Table("sys_merchant_members AS mm").
		Joins("LEFT JOIN wm_users AS u ON u.id = mm.user_id AND u.deleted_at = 0").
		Where("mm.merchant_id = ?", merchantID)

	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	if err := q.Select("mm.*, u.name AS user_name, u.email AS user_email").
		Order("mm.created_at DESC").
		Offset((page - 1) * size).
		Limit(size).
		Scan(&items).Error; err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// FindMerchantByMemberUserID 通过 member user_id 反查 merchant_id（登录时用）。
func (r *Repository) FindMerchantByMemberUserID(ctx context.Context, userID uint) (uint64, string, error) {
	var member model.MerchantMember
	err := r.db.WithContext(ctx).
		Where("user_id = ? AND status = ?", userID, "active").
		First(&member).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return 0, "", nil
		}
		return 0, "", err
	}

	merchant, err := r.FindMerchantByID(ctx, member.MerchantID)
	if err != nil {
		return 0, "", err
	}
	return member.MerchantID, merchant.Name, nil
}
