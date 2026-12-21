// Package model 定义 device 模块的 GORM Model 和 DTO。
//
// 设计要点：
//   - Model 层只负责数据结构定义，不包含业务逻辑。
//   - CreateRequest / UpdateRequest 定义在本包（DTO 与 Model 同包，
//     Handler 构造 body 绑定）。
package model

import "time"

// Device 是 GORM 对应的 wm_device 表。
type Device struct {
	ID uint64 `gorm:"primarykey;column:id;autoIncrement" json:"id"`
	ShopID int64 `gorm:"column:shop_id;not null" json:"shop_id"`
	Mid string `gorm:"column:mid;not null;size:32" json:"mid"`
	DeviceName string `gorm:"column:device_name;not null;size:100" json:"device_name"`
	DeviceType string `gorm:"column:device_type;not null;size:20" json:"device_type"`
	DeviceMAC string `gorm:"column:device_mac;not null;size:64" json:"device_mac"`
	DevicePasswordHash string `gorm:"column:device_password_hash;not null;size:255" json:"device_password_hash"`
	ProductionDate time.Time `gorm:"column:production_date" json:"production_date"`
	InstallDate time.Time `gorm:"column:install_date" json:"install_date"`
	WarrantyEndDate time.Time `gorm:"column:warranty_end_date" json:"warranty_end_date"`
	OnlineStatus string `gorm:"column:online_status;not null;size:20" json:"online_status"`
	ClientVersion string `gorm:"column:client_version;not null;size:100" json:"client_version"`
	LastHeartbeatAt time.Time `gorm:"column:last_heartbeat_at" json:"last_heartbeat_at"`
	LastLoginIP string `gorm:"column:last_login_ip;not null;size:64" json:"last_login_ip"`
	Latitude float64 `gorm:"column:latitude;not null" json:"latitude"`
	Longitude float64 `gorm:"column:longitude;not null" json:"longitude"`
	Address string `gorm:"column:address;not null;size:500" json:"address"`
	ContactName string `gorm:"column:contact_name;not null;size:100" json:"contact_name"`
	ContactPhone string `gorm:"column:contact_phone;not null;size:50" json:"contact_phone"`
	ContactEmail string `gorm:"column:contact_email;not null;size:200" json:"contact_email"`
	ContactURL string `gorm:"column:contact_url;not null;size:500" json:"contact_url"`
	Status string `gorm:"column:status;not null;size:20" json:"status"`
	CreatedAt time.Time `gorm:"column:created_at" json:"created_at"`
	UpdatedAt time.Time `gorm:"column:updated_at" json:"updated_at"`
	DeletedAt int64 `gorm:"column:deleted_at;not null" json:"deleted_at"`
}

// TableName 强制表名为 wm_device。
func (Device) TableName() string { return "wm_device" }

// CreateDeviceRequest 是创建 device 时 Handler 解析的请求体 DTO。
type CreateDeviceRequest struct {
	ShopID int64 `json:"shop_id" binding:"required"`
	Mid string `json:"mid" binding:"required"`
	DeviceName string `json:"device_name" binding:"required"`
	DeviceType string `json:"device_type" binding:"required"`
	DeviceMAC string `json:"device_mac" binding:"required"`
	DevicePasswordHash string `json:"device_password_hash" binding:"required"`
	ProductionDate time.Time `json:"production_date"`
	InstallDate time.Time `json:"install_date"`
	WarrantyEndDate time.Time `json:"warranty_end_date"`
	OnlineStatus string `json:"online_status" binding:"required"`
	ClientVersion string `json:"client_version" binding:"required"`
	LastHeartbeatAt time.Time `json:"last_heartbeat_at"`
	LastLoginIP string `json:"last_login_ip" binding:"required"`
	Latitude float64 `json:"latitude" binding:"required"`
	Longitude float64 `json:"longitude" binding:"required"`
	Address string `json:"address" binding:"required"`
	ContactName string `json:"contact_name" binding:"required"`
	ContactPhone string `json:"contact_phone" binding:"required"`
	ContactEmail string `json:"contact_email" binding:"required"`
	ContactURL string `json:"contact_url" binding:"required"`
	Status string `json:"status" binding:"required"`
	DeletedAt int64 `json:"deleted_at" binding:"required"`
}

// UpdateDeviceRequest 是更新 device 时 Handler 解析的请求体 DTO。
type UpdateDeviceRequest struct {
	ShopID *int64 `json:"shop_id,omitempty"`
	Mid *string `json:"mid,omitempty"`
	DeviceName *string `json:"device_name,omitempty"`
	DeviceType *string `json:"device_type,omitempty"`
	DeviceMAC *string `json:"device_mac,omitempty"`
	DevicePasswordHash *string `json:"device_password_hash,omitempty"`
	ProductionDate *time.Time `json:"production_date,omitempty"`
	InstallDate *time.Time `json:"install_date,omitempty"`
	WarrantyEndDate *time.Time `json:"warranty_end_date,omitempty"`
	OnlineStatus *string `json:"online_status,omitempty"`
	ClientVersion *string `json:"client_version,omitempty"`
	LastHeartbeatAt *time.Time `json:"last_heartbeat_at,omitempty"`
	LastLoginIP *string `json:"last_login_ip,omitempty"`
	Latitude *float64 `json:"latitude,omitempty"`
	Longitude *float64 `json:"longitude,omitempty"`
	Address *string `json:"address,omitempty"`
	ContactName *string `json:"contact_name,omitempty"`
	ContactPhone *string `json:"contact_phone,omitempty"`
	ContactEmail *string `json:"contact_email,omitempty"`
	ContactURL *string `json:"contact_url,omitempty"`
	Status *string `json:"status,omitempty"`
	DeletedAt *int64 `json:"deleted_at,omitempty"`
}

// ListDeviceResponse 是分页列表的返回 DTO。
type ListDeviceResponse struct {
	Items []Device `json:"items"`
	Total int64 `json:"total"`
	Page int `json:"page"`
	Size int `json:"size"`
}
