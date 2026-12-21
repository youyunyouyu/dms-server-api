// Package model 定义 merchant 模块的 GORM Model 和 DTO。
//
// 当前为 scaffold 阶段，实际表结构应以 golang-migrate 为准（migrations/ 目录）。
// WIP：Phase 4 完成后应补 migrations 创建 sys_merchants / sys_merchant_members 表。
package model

import "time"

// Merchant 是 GORM 对应的 sys_merchants 表。
type Merchant struct {
	ID          uint64    `gorm:"primarykey;column:id" json:"id"`
	Name        string    `gorm:"column:name;not null;size:200" json:"name"`
	Code        string    `gorm:"column:code;not null;uniqueIndex;size:64" json:"code"`
	ContactName string    `gorm:"column:contact_name;size:100" json:"contact_name"`
	ContactPhone string   `gorm:"column:contact_phone;size:50" json:"contact_phone"`
	ContactEmail string   `gorm:"column:contact_email;size:200" json:"contact_email"`
	Address     string    `gorm:"column:address;size:500" json:"address"`
	Status      string    `gorm:"column:status;not null;size:20;default:'active'" json:"status"`
	CreatedAt   time.Time `gorm:"column:created_at" json:"created_at"`
	UpdatedAt   time.Time `gorm:"column:updated_at" json:"updated_at"`
}

// TableName 强制表名为 sys_merchants。
func (Merchant) TableName() string { return "sys_merchants" }

// MerchantMember 是 GORM 对应的 sys_merchant_members 表。
// 关联商家 + 平台用户（modules/user 的 User 表）。
type MerchantMember struct {
	ID         uint64    `gorm:"primarykey;column:id" json:"id"`
	MerchantID uint64    `gorm:"column:merchant_id;not null;index" json:"merchant_id"`
	UserID     uint      `gorm:"column:user_id;not null;index" json:"user_id"`
	Role       string    `gorm:"column:role;not null;size:32;default:'member'" json:"role"`
	Status     string    `gorm:"column:status;not null;size:20;default:'active'" json:"status"`
	CreatedAt  time.Time `gorm:"column:created_at" json:"created_at"`
	UpdatedAt  time.Time `gorm:"column:updated_at" json:"updated_at"`
}

// TableName 强制表名为 sys_merchant_members。
func (MerchantMember) TableName() string { return "sys_merchant_members" }

// MerchantWithMembers 聚合商家信息 + 成员列表，用于 Profile 响应。
type MerchantWithMembers struct {
	Merchant Merchant                `json:"merchant"`
	Members  []MerchantMemberBrief   `json:"members"`
}

// MerchantMemberBrief 成员简要信息（含用户 name/email）。
type MerchantMemberBrief struct {
	MerchantMember
	UserName  string `json:"user_name,omitempty"`
	UserEmail string `json:"user_email,omitempty"`
}

// UpdateProfileRequest 更新商家资料。
type UpdateProfileRequest struct {
	Name         *string `json:"name,omitempty"`
	ContactName  *string `json:"contact_name,omitempty"`
	ContactPhone *string `json:"contact_phone,omitempty"`
	ContactEmail *string `json:"contact_email,omitempty"`
	Address      *string `json:"address,omitempty"`
}

// AddMemberRequest 邀请成员加入商家。
type AddMemberRequest struct {
	Email string `json:"email" binding:"required,email"`
	Role  string `json:"role" binding:"required,oneof=owner admin member"`
}

// UpdateMemberRequest 更新成员角色。
type UpdateMemberRequest struct {
	Role string `json:"role" binding:"required,oneof=owner admin member"`
}

// ListMerchantMembersResponse 成员列表分页响应。
type ListMerchantMembersResponse struct {
	Items []MerchantMemberBrief `json:"items"`
	Total int64                 `json:"total"`
}
