// Package repository 封装 shop 模块的 GORM 数据访问。
//
// 所有查询强制带 merchant_id 条件 —— 数据隔离在 Repository 层生效。
package repository

import (
	"context"
	"errors"

	"gorm.io/gorm"

	"github.com/youyun/dms-server-api/modules/shop/model"
)

var (
	ErrShopNotFound = errors.New("shop not found")
)

// Repository 封装门店数据访问。
type Repository struct {
	db *gorm.DB
}

func New(db *gorm.DB) *Repository { return &Repository{db: db} }

// Create 创建设备（强制 merchant_id）。
func (r *Repository) Create(ctx context.Context, shop *model.Shop) error {
	return r.db.WithContext(ctx).Create(shop).Error
}

// FindByID 按 ID 查，强制 merchant_id（防越权）。
func (r *Repository) FindByID(ctx context.Context, merchantID, shopID uint64) (*model.Shop, error) {
	var s model.Shop
	err := r.db.WithContext(ctx).
		Where("id = ? AND merchant_id = ?", shopID, merchantID).
		First(&s).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrShopNotFound
		}
		return nil, err
	}
	return &s, nil
}

// FindPage 分页（强制 merchant_id）。
func (r *Repository) FindPage(ctx context.Context, merchantID uint64, page, size int) ([]model.Shop, int64, error) {
	var items []model.Shop
	var total int64

	q := r.db.WithContext(ctx).Model(&model.Shop{}).Where("merchant_id = ?", merchantID)
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if err := r.db.WithContext(ctx).Model(&model.Shop{}).
		Where("merchant_id = ?", merchantID).
		Order("id DESC").
		Offset((page - 1) * size).
		Limit(size).
		Find(&items).Error; err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// Update 按 ID 更新（强制 merchant_id）。
func (r *Repository) Update(ctx context.Context, merchantID, shopID uint64, updates map[string]any) (*model.Shop, error) {
	result := r.db.WithContext(ctx).Model(&model.Shop{}).
		Where("id = ? AND merchant_id = ?", shopID, merchantID).
		Updates(updates)
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected == 0 {
		return nil, ErrShopNotFound
	}
	return r.FindByID(ctx, merchantID, shopID)
}

// Delete 按 ID 删除（强制 merchant_id）。
func (r *Repository) Delete(ctx context.Context, merchantID, shopID uint64) error {
	result := r.db.WithContext(ctx).Where("id = ? AND merchant_id = ?", shopID, merchantID).Delete(&model.Shop{})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrShopNotFound
	}
	return nil
}
