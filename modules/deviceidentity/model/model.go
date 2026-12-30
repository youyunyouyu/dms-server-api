// Package model 定义设备身份模块的 GORM Model 与请求/响应 DTO。
//
// 设计要点：
//   - 只定义数据结构，不包含业务逻辑。
//   - DTO 与 Model 同包，沿用项目现有模块约定。
//   - wm_device 为存量表，这里只定义最小读取结构与插入结构，
//     不使用完整结构体，避免 NULL 时间列扫描到 time.Time 失败。
package model

import "time"

// 设备类型编码（MID 前缀），由平台维护。
const (
	DeviceTypeMobileCaseMachine = "mobile_case_machine"
	DeviceTypePuzzleMachine     = "puzzle_machine"
)

// 激活码状态。
const (
	ActivationCodeStatusPending uint8 = 1
	ActivationCodeStatusUsed    uint8 = 2
	ActivationCodeStatusRevoked uint8 = 3
	ActivationCodeStatusExpired uint8 = 4
)

// 凭证状态。
const (
	CredentialStatusActive  uint8 = 1
	CredentialStatusRevoked uint8 = 2
)

// 设备状态（复用 wm_device 现有语义）。
const (
	DeviceStatusActive   = "active"
	DeviceStatusDisabled = "disabled"
)

// 设备认证 Challenge 的用途标识。
const ChallengePurposeDeviceAuth = "device_auth"

// DeviceType 对应 wm_device_type 表：设备类型 → 类型编码。
type DeviceType struct {
	ID         uint64    `gorm:"primarykey;column:id;autoIncrement" json:"id"`
	DeviceType string    `gorm:"column:device_type;not null;size:50;uniqueIndex:uk_device_type" json:"device_type"`
	Name       string    `gorm:"column:name;not null;size:50;default:''" json:"name"`
	TypeCode   string    `gorm:"column:type_code;not null;size:10;uniqueIndex:uk_type_code" json:"type_code"`
	CreatedAt  time.Time `gorm:"column:created_at;autoCreateTime" json:"created_at"`
	UpdatedAt  time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updated_at"`
}

// TableName 强制表名为 wm_device_type。
func (DeviceType) TableName() string { return "wm_device_type" }

// MidSequence 对应 wm_device_mid_sequence 表：全局 MID 递增序号（单行，id=1）。
type MidSequence struct {
	ID           uint64    `gorm:"primarykey;column:id" json:"id"`
	CurrentValue int       `gorm:"column:current_value;not null;default:0" json:"current_value"`
	CreatedAt    time.Time `gorm:"column:created_at;autoCreateTime" json:"created_at"`
	UpdatedAt    time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updated_at"`
}

// TableName 强制表名为 wm_device_mid_sequence。
func (MidSequence) TableName() string { return "wm_device_mid_sequence" }

// ActivationCode 对应 wm_device_activation_code 表。
type ActivationCode struct {
	ID uint64 `gorm:"primarykey;column:id;autoIncrement" json:"id"`
	// CodeHash 是明文激活码的 SHA-256 摘要，注册时按它索引校验。
	CodeHash string `gorm:"column:code_hash;not null;size:64;uniqueIndex:uk_code_hash" json:"-"`
	// CodePlain 是激活码明文，供平台端随时回查；改造前生成的历史数据为空串。
	CodePlain  string     `gorm:"column:code_plain;not null;size:64" json:"-"`
	DeviceType string     `gorm:"column:device_type;not null;size:50;index:idx_device_type" json:"device_type"`
	Mid        *string    `gorm:"column:mid;size:32;index:idx_activation_code_mid" json:"mid,omitempty"`
	Status     uint8      `gorm:"column:status;not null;default:1" json:"status"`
	ExpiresAt  time.Time  `gorm:"column:expires_at;not null" json:"expires_at"`
	UsedAt     *time.Time `gorm:"column:used_at" json:"used_at,omitempty"`
	UsedMid    *string    `gorm:"column:used_mid;size:32" json:"used_mid,omitempty"`
	UsedKeyID  *string    `gorm:"column:used_key_id;size:64" json:"used_key_id,omitempty"`
	CreatedBy  *uint64    `gorm:"column:created_by" json:"created_by,omitempty"`
	CreatedAt  time.Time  `gorm:"column:created_at;autoCreateTime" json:"created_at"`
	UpdatedAt  time.Time  `gorm:"column:updated_at;autoUpdateTime" json:"updated_at"`
}

// TableName 强制表名为 wm_device_activation_code。
func (ActivationCode) TableName() string { return "wm_device_activation_code" }

// Credential 对应 wm_device_credential 表：设备认证凭证。
type Credential struct {
	ID        uint64    `gorm:"primarykey;column:id;autoIncrement" json:"id"`
	Mid       string    `gorm:"column:mid;not null;size:32;index:idx_credential_mid;index:idx_credential_mid_status,priority:1" json:"mid"`
	KeyID     string    `gorm:"column:key_id;not null;size:64;uniqueIndex:uk_key_id" json:"key_id"`
	Algorithm string    `gorm:"column:algorithm;not null;size:20;default:'Ed25519'" json:"algorithm"`
	PublicKey string    `gorm:"column:public_key;not null;size:128" json:"public_key"`
	Status    uint8     `gorm:"column:status;not null;default:1;index:idx_credential_mid_status,priority:2" json:"status"`
	CreatedAt time.Time `gorm:"column:created_at;autoCreateTime" json:"created_at"`
	UpdatedAt time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updated_at"`
}

// TableName 强制表名为 wm_device_credential。
func (Credential) TableName() string { return "wm_device_credential" }

// Fingerprint 对应 wm_device_fingerprint 表：设备指纹历史。
type Fingerprint struct {
	ID          uint64    `gorm:"primarykey;column:id;autoIncrement" json:"id"`
	Mid         string    `gorm:"column:mid;not null;size:32;index:idx_fingerprint_mid" json:"mid"`
	Fingerprint string    `gorm:"column:fingerprint;not null;size:128;index:idx_fingerprint_value" json:"fingerprint"`
	Type        string    `gorm:"column:type;not null;size:30;default:''" json:"type"`
	Detail      *string   `gorm:"column:detail" json:"detail,omitempty"`
	CreatedAt   time.Time `gorm:"column:created_at;autoCreateTime" json:"created_at"`
	UpdatedAt   time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updated_at"`
}

// TableName 强制表名为 wm_device_fingerprint。
func (Fingerprint) TableName() string { return "wm_device_fingerprint" }

// DeviceRow 是 wm_device 的最小读取结构。
//
// 只用最基本的列，避免存量表的 NULL 时间列扫描到 time.Time 失败。
type DeviceRow struct {
	ID         uint64 `gorm:"column:id;primarykey"`
	Mid        string `gorm:"column:mid"`
	DeviceType string `gorm:"column:device_type"`
	ShopID     int64  `gorm:"column:shop_id"`
	Status     string `gorm:"column:status"`
}

// TableName 强制表名为 wm_device。
func (DeviceRow) TableName() string { return "wm_device" }

// DeviceInsert 是向存量表 wm_device 插入新设备时使用的结构。
//
// 显式覆盖全部 NOT NULL 列，日期列使用 *time.Time 以写入 NULL。
type DeviceInsert struct {
	ID                 uint64     `gorm:"column:id;primarykey;autoIncrement"`
	MerchantID         uint64     `gorm:"column:merchant_id;not null"`
	ShopID             int64      `gorm:"column:shop_id;not null"`
	Mid                string     `gorm:"column:mid;not null;size:32"`
	DeviceName         string     `gorm:"column:device_name;not null;size:100"`
	DeviceType         string     `gorm:"column:device_type;not null;size:20"`
	ProviderCode       string     `gorm:"column:provider_code;not null;size:32"`
	ProviderMID        string     `gorm:"column:provider_mid;not null;size:64"`
	ProviderDeviceID   string     `gorm:"column:provider_device_id;not null;size:64"`
	DeviceMAC          string     `gorm:"column:device_mac;not null;size:64"`
	DevicePasswordHash string     `gorm:"column:device_password_hash;not null;size:255"`
	ProductionDate     *time.Time `gorm:"column:production_date"`
	InstallDate        *time.Time `gorm:"column:install_date"`
	WarrantyEndDate    *time.Time `gorm:"column:warranty_end_date"`
	OnlineStatus       string     `gorm:"column:online_status;not null;size:20"`
	ClientVersion      string     `gorm:"column:client_version;not null;size:100"`
	LastHeartbeatAt    *time.Time `gorm:"column:last_heartbeat_at"`
	LastLoginIP        string     `gorm:"column:last_login_ip;not null;size:64"`
	Latitude           float64    `gorm:"column:latitude;not null"`
	Longitude          float64    `gorm:"column:longitude;not null"`
	Address            string     `gorm:"column:address;not null;size:500"`
	ContactName        string     `gorm:"column:contact_name;not null;size:100"`
	ContactPhone       string     `gorm:"column:contact_phone;not null;size:50"`
	ContactEmail       string     `gorm:"column:contact_email;not null;size:200"`
	ContactURL         string     `gorm:"column:contact_url;not null;size:500"`
	Status             string     `gorm:"column:status;not null;size:20"`
	CreatedAt          time.Time  `gorm:"column:created_at;autoCreateTime"`
	UpdatedAt          time.Time  `gorm:"column:updated_at;autoUpdateTime"`
	DeletedAt          int64      `gorm:"column:deleted_at;not null;default:0"`
}

// TableName 强制表名为 wm_device。
func (DeviceInsert) TableName() string { return "wm_device" }
