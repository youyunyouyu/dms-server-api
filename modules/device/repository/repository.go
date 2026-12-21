// Package repository 封装 device 模块的 GORM 数据访问。
//
// 设计要点：
//   - Repository 层通过构造函数接收 `*gorm.DB`，不持有全局实例。
//   - Repository 方法参数只接收普通 Go struct，不接收 `*gin.Context`。
//   - 错误返回为 error（不做 HTTP 状态码映射），让 Service / Handler 层负责映射。
package repository

import (
	"context"
	"errors"

	"gorm.io/gorm"

	"github.com/youyun/dms-server-api/modules/device/model"
)

// ErrDeviceNotFound Repository 层返回的哨兵错误，Service / Handler 层用 `errors.Is` 判断。
var ErrDeviceNotFound = errors.New("device not found")

// Repository 封装 Device 表的数据访问。
type Repository struct {
	db *gorm.DB
}

// New 通过构造函数注入 `*gorm.DB`。
// 调用方（Service）应传入已开启的连接，Repository 不管理 DB 生命周期。
func New(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

// Create 创建 device 并返回持久化后的完整 Device（含 ID 和时间戳）。
func (r *Repository) Create(ctx context.Context, device *model.Device) (*model.Device, error) {
	if err := r.db.WithContext(ctx).Create(device).Error; err != nil {
		return nil, err
	}
	return device, nil
}

// FindByID 根据主键查询，不存在时返回 ErrDeviceNotFound。
func (r *Repository) FindByID(ctx context.Context, id uint64) (*model.Device, error) {
	var device model.Device
	err := r.db.WithContext(ctx).Where("id = ?", id).First(&device).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrDeviceNotFound
		}
		return nil, err
	}
	return &device, nil
}

// FindByMid 根据 mid 查询，不存在返回 nil, nil。
func (r *Repository) FindByMid(ctx context.Context, mid string) (*model.Device, error) {
	var device model.Device
	err := r.db.WithContext(ctx).Where("mid = ?", mid).First(&device).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &device, nil
}

// FindPage 分页查询 wm_device 表。
// 返回 items 列表和符合条件的总数（用于前端计算总页数）。
func (r *Repository) FindPage(ctx context.Context, page, size int) ([]model.Device, int64, error) {
	var items []model.Device
	var total int64

	// 先 count 再分页查询
	if err := r.db.WithContext(ctx).Model(&model.Device{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}

	if err := r.db.WithContext(ctx).
		Order("id DESC").
		Offset((page - 1) * size).
		Limit(size).
		Find(&items).Error; err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// Update 按 ID 选择性更新。
// 不存在时返回 ErrDeviceNotFound。
func (r *Repository) Update(ctx context.Context, id uint64, updates map[string]any) (*model.Device, error) {
	result := r.db.WithContext(ctx).Model(&model.Device{}).Where("id = ?", id).Updates(updates)
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected == 0 {
		return nil, ErrDeviceNotFound
	}
	return r.FindByID(ctx, id)
}

// Delete 按 ID 删除，不存在时返回 ErrDeviceNotFound。
func (r *Repository) Delete(ctx context.Context, id uint64) error {
	result := r.db.WithContext(ctx).Delete(&model.Device{}, id)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrDeviceNotFound
	}
	return nil
}
