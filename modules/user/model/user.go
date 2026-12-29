// Package model 定义 user 模块的 GORM Model 和 DTO。
//
// 设计要点：
//   - Model 层只负责数据结构定义，不包含业务逻辑。
//   - CreateUserRequest / UpdateUserRequest 定义在本包（DTO 与 Model 同包，
//     Handler 构造 body 绑定）。
package model

import "time"

// 用户类型 / 状态枚举，取值与 wm_users 表注释一致。
const (
	UserTypePlatform = "platform"
	UserTypeMerchant = "merchant"

	UserStatusActive   = "active"
	UserStatusDisabled = "disabled"
)

// User 对应线上 wm_users 表（表结构由 DBA 维护，这里只做字段映射）。
//
// 软删除：deleted_at 为 0 表示有效，非 0 为删除时间戳（unix 秒），查询必须显式过滤。
// 唯一索引是 uk_email(email, deleted_at)，所以删除后同邮箱可以重新创建。
type User struct {
	ID           uint       `gorm:"primarykey;column:id" json:"id"`
	Name         string     `gorm:"not null;column:name;size:128" json:"name"`
	Email        string     `gorm:"not null;column:email;size:191" json:"email"`
	Phone        string     `gorm:"not null;column:phone;size:32" json:"phone"`
	PasswordHash string     `gorm:"not null;column:password_hash;size:255" json:"-"` // 不对外输出
	Type         string     `gorm:"not null;column:type;size:32" json:"type"`        // platform / merchant
	Role         string     `gorm:"not null;column:role;size:32" json:"role"`
	MerchantID   uint64     `gorm:"not null;column:merchant_id" json:"merchant_id"` // 平台用户为 0
	Status       string     `gorm:"not null;column:status;size:32" json:"status"`   // active / disabled
	LastLoginAt  *time.Time `gorm:"column:last_login_at" json:"last_login_at,omitempty"`
	CreatedAt    time.Time  `gorm:"column:created_at" json:"created_at"`
	UpdatedAt    time.Time  `gorm:"column:updated_at" json:"updated_at"`
	DeletedAt    int64      `gorm:"not null;column:deleted_at" json:"-"`
}

// TableName 指向线上表 wm_users（GORM 默认复数化成 users）。
func (User) TableName() string { return "wm_users" }

// CreateUserRequest 是创建用户时 Handler 解析的请求体 DTO。
// role / password_hash 在表中 NOT NULL 且无默认值，所以 role 必填；
// password 可选，不传时由服务端生成随机初始密码。
type CreateUserRequest struct {
	Name       string `json:"name" binding:"required"`
	Email      string `json:"email" binding:"required"`
	Password   string `json:"password"` // 可选，缺省时服务端生成
	Phone      string `json:"phone"`
	Type       string `json:"type"` // 缺省 platform
	Role       string `json:"role" binding:"required"`
	MerchantID uint64 `json:"merchant_id"` // 平台用户传 0
	Status     string `json:"status"`      // 缺省 active
}

// CreateUserResponse 是创建用户的返回 DTO。
// 内嵌 User 保持原有字段展平；initial_password 仅在服务端生成初始密码时返回一次。
type CreateUserResponse struct {
	User
	InitialPassword string `json:"initial_password,omitempty"`
}

// UpdateUserRequest 是更新用户时 Handler 解析的请求体 DTO。
type UpdateUserRequest struct {
	Name       *string `json:"name,omitempty"`
	Email      *string `json:"email,omitempty"`
	Phone      *string `json:"phone,omitempty"`
	Type       *string `json:"type,omitempty" binding:"omitempty,min=1"`
	Role       *string `json:"role,omitempty" binding:"omitempty,min=1"`
	MerchantID *uint64 `json:"merchant_id,omitempty"`
	Status     *string `json:"status,omitempty" binding:"omitempty,min=1"`
}

// ListUserResponse 是分页列表的返回 DTO，纯数据结构不依赖 Gin Context。
type ListUserResponse struct {
	Items []User `json:"items"`
	Total int64  `json:"total"`
	Page  int    `json:"page"`
	Size  int    `json:"size"`
}
