// Package model 定义 shop 模块的 GORM Model 和 DTO。
package model

import "time"

// Shop 是 GORM 对应的 sys_shops 表。
type Shop struct {
	ID          uint64    `gorm:"primarykey;column:id" json:"id"`
	MerchantID  uint64    `gorm:"column:merchant_id;not null;index" json:"merchant_id"`
	Name        string    `gorm:"column:name;not null;size:200" json:"name"`
	Code        string    `gorm:"column:code;size:64" json:"code"`
	Address     string    `gorm:"column:address;size:500" json:"address"`
	Phone       string    `gorm:"column:phone;size:50" json:"phone"`
	Status      string    `gorm:"column:status;not null;size:20;default:'active'" json:"status"`
	CreatedAt   time.Time `gorm:"column:created_at" json:"created_at"`
	UpdatedAt   time.Time `gorm:"column:updated_at" json:"updated_at"`
}

func (Shop) TableName() string { return "sys_shops" }

// CreateShopRequest 创建门店。
type CreateShopRequest struct {
	Name    string `json:"name" binding:"required"`
	Code    string `json:"code"`
	Address string `json:"address"`
	Phone   string `json:"phone"`
}

// UpdateShopRequest 更新门店。
type UpdateShopRequest struct {
	Name    *string `json:"name,omitempty"`
	Code    *string `json:"code,omitempty"`
	Address *string `json:"address,omitempty"`
	Phone   *string `json:"phone,omitempty"`
}

// ListShopsResponse 门店列表分页响应。
type ListShopsResponse struct {
	Items []Shop `json:"items"`
	Total int64  `json:"total"`
}
