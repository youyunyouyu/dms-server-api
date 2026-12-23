// Package auth 提供 JWT 签发/验证 + 四端独立身份模型。
//
// 架构（见 docs/JWT 四端身份模型重构开发规范.md）：
//
//	一个 JWT Manager + 一套公共 Claims + 四套独立端 Claims + 四套独立验证入口。
//
// 四端通过 Audience 严格隔离 Token：
//
//	platform-api → 平台端用户
//	merchant-api → 商家端用户
//	device-api   → 设备身份
//	open-api     → 第三方应用
//
// 核心约束：任意一端的 Token 都不能用于访问其它端的 API。
package auth

import (
	"errors"
)

// Audience 常量：四端 API 的 Token Audience 值。
// Token 中的 aud claim 必须等于被访问 API 的 audience，否则拒绝。
const (
	AudiencePlatform = "platform-api"
	AudienceMerchant = "merchant-api"
	AudienceDevice   = "device-api"
	AudienceOpenAPI  = "open-api"
)

// RefreshAudienceSuffix refresh token 的 audience 追加后缀，
// 防止拿 refresh token 当 access token 用。
const RefreshAudienceSuffix = ":refresh"

// 公共错误定义，便于中间件统一转换为 HTTP 401/403。
var (
	ErrTokenMalformed  = errors.New("token malformed")
	ErrTokenExpired    = errors.New("token expired")
	ErrTokenSignature  = errors.New("token signature invalid")
	ErrAudienceMismatch = errors.New("token audience does not match expected API")
	ErrIssuerMismatch  = errors.New("token issuer does not match expected issuer")
	ErrInvalidClaims   = errors.New("token claims are invalid")
	ErrPrincipalNotFound = errors.New("principal not found in context")
)

// BaseClaims 是四端共享的 JWT 通用声明（标准 RFC 7519 字段）。
//
// 所有时间字段均为 Unix 秒级数字（JWT NumericDate 标准），
// 禁止使用 time.Time 序列化成 RFC3339 字符串。
type BaseClaims struct {
	Subject   string `json:"sub"`            // Token 主体标识（用户ID / 设备ID / 应用ID）
	Audience  string `json:"aud"`            // Token 允许访问的 API 端
	ExpiresAt int64  `json:"exp"`            // Unix 秒级过期时间
	IssuedAt  int64  `json:"iat"`            // Unix 秒级签发时间
	Issuer    string `json:"iss,omitempty"`  // Token 签发方
}

// TokenPair 是 access token + refresh token 的组合。
type TokenPair struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token,omitempty"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int64  `json:"expires_in"`
}

// BaseClaims 也实现 Claims 接口，专供 refresh token 签发使用
// （refresh token 只承载 sub，不需要端特有字段）。
func (b *BaseClaims) base() BaseClaims    { return *b }
func (b *BaseClaims) setBase(base BaseClaims) { *b = base }
func (b *BaseClaims) requiredOK() error { return nil }

// Claims 是四端 Claims 的公共行为约束（编译期断言在各端文件中）。
//
// 通过接口约束四端结构必须提供读取/回填 BaseClaims 的能力，
// 便于 Manager 复用签发与验证的底层逻辑。
type Claims interface {
	// base 返回内嵌的 BaseClaims（读）。
	base() BaseClaims
	// setBase 由 Manager 在签发时统一回填 aud / iss / iat / exp。
	setBase(BaseClaims)
	// requiredOK 验证当前端特有的必需字段，失败返回 ErrInvalidClaims。
	requiredOK() error
}
