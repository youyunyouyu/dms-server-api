// Package accesslog 提供四端统一 HTTP API 访问日志的采集与异步落库。
//
// 设计要点：
//   - 采集在中间件里完成，业务 Handler 不写任何日志代码。
//   - 采集失败、队列满、MySQL 故障都不得影响业务请求。
//   - audience 由各端路由组注册时显式传入，不通过 URL 猜测。
package accesslog

import "time"

// audience 取值：四端路由组注册时显式指定。
const (
	AudiencePlatform = "platform"
	AudienceMerchant = "merchant"
	AudienceDevice   = "device"
	AudienceOpen     = "open"
)

// actor_type 取值：来自各端现有认证 Claims。
const (
	ActorTypePlatformUser = "platform_user"
	ActorTypeMerchantUser = "merchant_user"
	ActorTypeDevice       = "device"
	ActorTypeApplication  = "application"
)

// AccessLog 对应 sys_api_access_logs 表（表由 migrations/000012 创建）。
// 可空列用指针，保证未认证请求能写入 NULL。
type AccessLog struct {
	ID                   uint64    `gorm:"primarykey;column:id"`
	RequestID            string    `gorm:"column:request_id;size:64;not null"`
	Audience             string    `gorm:"column:audience;size:32;not null"`
	ActorType            *string   `gorm:"column:actor_type;size:32"`
	ActorID              *string   `gorm:"column:actor_id;size:64"`
	MerchantID           *uint64   `gorm:"column:merchant_id"`
	Method               string    `gorm:"column:method;size:10;not null"`
	URL                  string    `gorm:"column:url;size:2048;not null"`
	Route                *string   `gorm:"column:route;size:255"`
	RequestBody          *string   `gorm:"column:request_body;type:mediumtext"`
	Response             *string   `gorm:"column:response;type:mediumtext"`
	RequestBodyTruncated bool      `gorm:"column:request_body_truncated;not null;default:0"`
	ResponseTruncated    bool      `gorm:"column:response_truncated;not null;default:0"`
	StatusCode           uint16    `gorm:"column:status_code;not null"`
	DurationMS           uint32    `gorm:"column:duration_ms;not null;default:0"`
	ClientIP             *string   `gorm:"column:client_ip;size:45"`
	UserAgent            *string   `gorm:"column:user_agent;size:512"`
	ErrorMessage         *string   `gorm:"column:error_message;size:512"`
	CreatedAt            time.Time `gorm:"column:created_at;autoCreateTime:milli"`
}

// TableName 指定表名。
func (AccessLog) TableName() string { return "sys_api_access_logs" }
