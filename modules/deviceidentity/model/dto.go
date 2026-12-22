package model

import "time"

// EnrollRequest 是设备注册请求 DTO。
type EnrollRequest struct {
	ActivationCode  string         `json:"activation_code" binding:"required"`
	PublicKey       string         `json:"public_key" binding:"required"`
	Fingerprint     string         `json:"fingerprint" binding:"required"`
	FingerprintType string         `json:"fingerprint_type"`
	DeviceInfo      map[string]any `json:"device_info"`
	// DeviceType 仅用于一致性校验，不能覆盖激活码绑定的设备类型。
	DeviceType string `json:"device_type"`
	// 以下为可选的设备建档信息，不参与身份判定。
	ShopID        int64  `json:"shop_id"`
	DeviceName    string `json:"device_name"`
	DeviceMAC     string `json:"device_mac"`
	ClientVersion string `json:"client_version"`
}

// EnrollResponse 是设备注册成功响应 DTO（不返回长期访问凭证）。
type EnrollResponse struct {
	Mid        string `json:"mid"`
	KeyID      string `json:"key_id"`
	DeviceType string `json:"device_type"`
	Status     string `json:"status"`
}

// ChallengeRequest 是获取认证 Challenge 的请求 DTO。
type ChallengeRequest struct {
	Mid   string `json:"mid" binding:"required"`
	KeyID string `json:"key_id" binding:"required"`
}

// ChallengeResponse 是 Challenge 下发响应 DTO。
type ChallengeResponse struct {
	Nonce     string `json:"nonce"`
	ExpiresIn int64  `json:"expires_in"`
	Algorithm string `json:"algorithm"`
}

// VerifyRequest 是提交签名换取 JWT 的请求 DTO。
type VerifyRequest struct {
	Mid       string `json:"mid" binding:"required"`
	KeyID     string `json:"key_id" binding:"required"`
	Nonce     string `json:"nonce" binding:"required"`
	Signature string `json:"signature" binding:"required"`
}

// VerifyResponse 是认证成功后的令牌响应 DTO。
type VerifyResponse struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type"`
	ExpiresIn   int64  `json:"expires_in"`
}

// GenerateActivationCodesRequest 是批量生成激活码的请求 DTO。
//
// ExpiresAt 同时接受 "2006-01-02 15:04:05" 与 RFC3339 两种格式。
type GenerateActivationCodesRequest struct {
	DeviceType string  `json:"device_type" binding:"required"`
	Quantity   int     `json:"quantity" binding:"required"`
	ExpiresAt  string  `json:"expires_at" binding:"required"`
	Mid        *string `json:"mid,omitempty"`
}

// ActivationCodePlain 是生成响应中的单个激活码（明文只在此处返回一次）。
type ActivationCodePlain struct {
	ID             uint64    `json:"id"`
	ActivationCode string    `json:"activation_code"`
	DeviceType     string    `json:"device_type"`
	Mid            *string   `json:"mid,omitempty"`
	ExpiresAt      time.Time `json:"expires_at"`
}

// GeneratedActivationCodesResponse 是批量生成响应 DTO。
type GeneratedActivationCodesResponse struct {
	Items []ActivationCodePlain `json:"items"`
	Total int                   `json:"total"`
}

// ListActivationCodesQuery 是激活码列表查询参数。
type ListActivationCodesQuery struct {
	Status     string
	DeviceType string
	Page       int
	Size       int
}

// ActivationCodeListItem 是激活码列表/详情项（不含任何明文信息）。
type ActivationCodeListItem struct {
	ID           uint64     `json:"id"`
	CodeHashHint string     `json:"code_hash_hint"`
	DeviceType   string     `json:"device_type"`
	Mid          *string    `json:"mid,omitempty"`
	Status       uint8      `json:"status"`
	StatusText   string     `json:"status_text"`
	ExpiresAt    time.Time  `json:"expires_at"`
	UsedAt       *time.Time `json:"used_at,omitempty"`
	UsedMid      *string    `json:"used_mid,omitempty"`
	UsedKeyID    *string    `json:"used_key_id,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
}

// ListActivationCodesResponse 是激活码分页列表响应 DTO。
type ListActivationCodesResponse struct {
	Items []ActivationCodeListItem `json:"items"`
	Total int64                    `json:"total"`
	Page  int                      `json:"page"`
	Size  int                      `json:"size"`
}

// CredentialItem 是设备凭证列表项。
type CredentialItem struct {
	KeyID     string    `json:"key_id"`
	Mid       string    `json:"mid"`
	Algorithm string    `json:"algorithm"`
	PublicKey string    `json:"public_key"`
	Status    uint8     `json:"status"`
	CreatedAt time.Time `json:"created_at"`
}

// FingerprintItem 是设备指纹历史项。
type FingerprintItem struct {
	ID          uint64    `json:"id"`
	Mid         string    `json:"mid"`
	Fingerprint string    `json:"fingerprint"`
	Type        string    `json:"type"`
	Detail      *string   `json:"detail,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
}
