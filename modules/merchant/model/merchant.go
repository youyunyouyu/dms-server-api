// Package model 定义 merchant 模块的 GORM Model 和 DTO。
//
// 表结构以 golang-migrate 为准（migrations/ 目录）：商家主档为 wm_merchant。
package model

import "time"

// Merchant 是 GORM 对应的 wm_merchant 表。
type Merchant struct {
	ID           uint64    `gorm:"primarykey;column:id" json:"id"`
	UserID       uint64    `gorm:"column:user_id;not null" json:"user_id"`
	Name         string    `gorm:"column:name;not null;size:200" json:"name"`
	Code         string    `gorm:"column:code;size:64" json:"code"`
	ContactName  string    `gorm:"column:contact_name;size:100" json:"contact_name"`
	ContactPhone string    `gorm:"column:contact_phone;size:50" json:"contact_phone"`
	ContactEmail string    `gorm:"column:contact_email;size:200" json:"contact_email"`
	Address      string    `gorm:"column:address;size:500" json:"address"`
	Status       string    `gorm:"column:status;not null;size:20;default:'active'" json:"status"`
	CreatedAt    time.Time `gorm:"column:created_at" json:"created_at"`
	UpdatedAt    time.Time `gorm:"column:updated_at" json:"updated_at"`
	DeletedAt    int64     `gorm:"column:deleted_at;not null" json:"deleted_at"`
}

// TableName 强制表名为 wm_merchant。
func (Merchant) TableName() string { return "wm_merchant" }

// UpdateProfileRequest 更新商家资料。
type UpdateProfileRequest struct {
	Name         *string `json:"name,omitempty"`
	ContactName  *string `json:"contact_name,omitempty"`
	ContactPhone *string `json:"contact_phone,omitempty"`
	ContactEmail *string `json:"contact_email,omitempty"`
	Address      *string `json:"address,omitempty"`
}

// CreateMerchantRequest 平台端创建商户。
// 店主账号由 contact_name / contact_phone / contact_email 推导，
// password 可选，缺省时服务端生成并通过 InitialPassword 回传一次。
type CreateMerchantRequest struct {
	Name         string `json:"name" binding:"required"`
	Code         string `json:"code"`
	ContactName  string `json:"contact_name"`
	ContactPhone string `json:"contact_phone"`
	ContactEmail string `json:"contact_email"`
	Address      string `json:"address"`
	Status       string `json:"status"`
	Password     string `json:"password"`
}

// CreateMerchantResponse 创建商户返回：商户信息（含店主 user_id）+ 一次性初始密码。
type CreateMerchantResponse struct {
	Merchant
	InitialPassword string `json:"initial_password,omitempty"`
}

// UpdateMerchantRequest 平台端更新商户，nil 字段保持不变。
type UpdateMerchantRequest struct {
	Name         *string `json:"name,omitempty"`
	Code         *string `json:"code,omitempty"`
	ContactName  *string `json:"contact_name,omitempty"`
	ContactPhone *string `json:"contact_phone,omitempty"`
	ContactEmail *string `json:"contact_email,omitempty"`
	Address      *string `json:"address,omitempty"`
	Status       *string `json:"status,omitempty"`
}

// ListMerchantResponse 商户列表分页响应。
type ListMerchantResponse struct {
	Items []Merchant `json:"items"`
	Total int64      `json:"total"`
	Page  int        `json:"page"`
	Size  int        `json:"size"`
}
