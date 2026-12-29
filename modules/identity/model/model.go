// Package model 定义 identity 模块的请求/响应 DTO。
package model

// LoginRequest 平台端/商家端登录请求。
type LoginRequest struct {
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required"`
}

// RefreshRequest 刷新 Token 请求。
type RefreshRequest struct {
	RefreshToken string `json:"refresh_token" binding:"required"`
}

// MeResponse 当前登录用户信息（字段来自 wm_users）。
type MeResponse struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Email       string   `json:"email"`
	Phone       string   `json:"phone,omitempty"`
	Type        string   `json:"type,omitempty"`
	Role        string   `json:"role,omitempty"`
	Status      string   `json:"status,omitempty"`
	Audience    string   `json:"audience"`
	MerchantID  string   `json:"merchant_id,omitempty"`
	Permissions []string `json:"permissions,omitempty"`
}
