// Package model 定义 openauth 模块的 DTO。
package model

// TokenRequest OAuth2 Client Credentials 令牌请求。
// 严格遵循 RFC 6749 §4.4 的字段命名：grant_type / client_id / client_secret / scope。
type TokenRequest struct {
	GrantType    string `json:"grant_type" binding:"required,oneof=client_credentials"`
	ClientID     string `json:"client_id" binding:"required"`
	ClientSecret string `json:"client_secret" binding:"required"`
	Scope        string `json:"scope"` // 空格分隔，可选
}

// TokenResponse OAuth2 令牌响应。
type TokenResponse struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type"`
	ExpiresIn   int64  `json:"expires_in"`
	Scope       string `json:"scope,omitempty"`
}
