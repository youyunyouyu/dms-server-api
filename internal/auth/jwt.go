// Package auth 提供 JWT 签发/验证 + Principal 身份模型。
//
// 四端 API 通过 Audience 隔离 Token：
//
//	platform-api → 平台端用户
//	merchant-api → 商家端用户
//	device-api   → 设备身份
//	open-api     → 第三方应用
//
// 核心约束：Platform Token 不能访问 Merchant API，反之亦然。
package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Audience 常量：四端 API 的 Token Audience 值。
// Token 中的 aud claim 必须等于被访问 API 的 audience，否则拒绝。
const (
	AudiencePlatform = "platform-api"
	AudienceMerchant = "merchant-api"
	AudienceDevice   = "device-api"
	AudienceOpenAPI  = "open-api"
)

// Principal 是四端 API 统一的身份承载结构。
//
// 在 Gin 中间件验证后写入 gin.Context，Handler 通过 GetPrincipal(c) 取出。
type Principal struct {
	ID          string   `json:"sub"`                     // 主体 ID（用户ID / 设备ID / 应用ID）
	Type        string   `json:"type"`                    // "user" | "device" | "application"
	Audience    string   `json:"aud"`                     // "platform-api" | "merchant-api" | "device-api" | "open-api"
	MerchantID  string   `json:"merchant_id,omitempty"`   // 商家端时填充
	ShopIDs     []string `json:"shop_ids,omitempty"`      // 数据权限范围内的门店 ID
	Permissions []string `json:"permissions,omitempty"`   // user 主体的权限点
	Scopes      []string `json:"scopes,omitempty"`        // application 主体的 OAuth scope
	Mid         string   `json:"mid,omitempty"`           // 设备主体：设备 MID
	KeyID       string   `json:"key_id,omitempty"`        // 设备主体：认证凭证编号
	ExpiresAt   time.Time `json:"exp"`                    // 过期时间（Unix）
}

// HasPermission 检查 user 主体是否拥有指定权限。
// 非 user 主体总是返回 false。
func (p *Principal) HasPermission(perm string) bool {
	if p.Type != "user" {
		return false
	}
	for _, s := range p.Permissions {
		if s == perm {
			return true
		}
	}
	return false
}

// HasScope 检查 application 主体是否拥有指定 scope。
// 非 application 主体总是返回 false。
func (p *Principal) HasScope(scope string) bool {
	if p.Type != "application" {
		return false
	}
	for _, s := range p.Scopes {
		if s == scope {
			return true
		}
	}
	return false
}

// TokenPair 是 access token + refresh token 的组合。
type TokenPair struct {
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token,omitempty"`
	TokenType    string    `json:"token_type"`
	ExpiresIn    int64     `json:"expires_in"`
}

// 错误
var (
	ErrTokenMalformed  = errors.New("token malformed")
	ErrTokenExpired    = errors.New("token expired")
	ErrTokenSignature  = errors.New("token signature invalid")
	ErrAudienceMismatch = errors.New("token audience does not match expected API")
	ErrPrincipalNotFound = errors.New("principal not found in context")
)

// Manager 封装 JWT 签发和验证，一个实例对应一个密钥。
// 建议每个 API 端共享同一个 Manager，但用不同的 Audience。
type Manager struct {
	secret      []byte
	issuer      string
	accessTTL   time.Duration
	refreshTTL  time.Duration
}

// NewManager 构造一个 JWT Manager。
// accessTTL 是 access token 有效期；refreshTTL 是 refresh token 有效期（0 表示不支持 refresh）。
func NewManager(secret, issuer string, accessTTL, refreshTTL time.Duration) *Manager {
	if secret == "" {
		secret = "dms-server-api-dev-secret-change-me"
	}
	if accessTTL <= 0 {
		accessTTL = 2 * time.Hour
	}
	if refreshTTL <= 0 {
		refreshTTL = 7 * 24 * time.Hour
	}
	return &Manager{
		secret:     []byte(secret),
		issuer:     issuer,
		accessTTL:  accessTTL,
		refreshTTL: refreshTTL,
	}
}

// AccessTTL access token 有效期。
func (m *Manager) AccessTTL() time.Duration { return m.accessTTL }

// RefreshTTL refresh token 有效期。
func (m *Manager) RefreshTTL() time.Duration { return m.refreshTTL }

// SignAccess 根据 Principal 签一个 access token。
func (m *Manager) SignAccess(p Principal) (string, error) {
	p.ExpiresAt = time.Now().Add(m.accessTTL)
	return m.sign(p)
}

// SignAccessWithTTL 用指定的有效期签发 access token。
// ttl <= 0 时回退到 Manager 的默认 access TTL。
// 用于设备 Challenge-Response 认证（device_auth.token_ttl 独立配置）。
func (m *Manager) SignAccessWithTTL(p Principal, ttl time.Duration) (string, error) {
	if ttl <= 0 {
		ttl = m.accessTTL
	}
	p.ExpiresAt = time.Now().Add(ttl)
	return m.sign(p)
}

// SignRefresh 根据 Principal 签一个 refresh token（audience 追加 ":refresh"）。
func (m *Manager) SignRefresh(p Principal) (string, error) {
	p.ExpiresAt = time.Now().Add(m.refreshTTL)
	// refresh token 用独立 audience，防止拿 refresh 当 access 用
	p.Audience = p.Audience + ":refresh"
	return m.sign(p)
}

// SignPair 同时签发 access + refresh token。
func (m *Manager) SignPair(p Principal) (*TokenPair, error) {
	access, err := m.SignAccess(p)
	if err != nil {
		return nil, err
	}
	refresh, err := m.SignRefresh(p)
	if err != nil {
		return nil, err
	}
	return &TokenPair{
		AccessToken:  access,
		RefreshToken: refresh,
		TokenType:    "Bearer",
		ExpiresIn:    int64(m.accessTTL.Seconds()),
	}, nil
}

// Verify 验证一个 JWT，返回 Principal。
// expectedAudience 非空时强制检查 Token Audience 是否匹配 —— 这是四端隔离的核心。
func (m *Manager) Verify(tokenStr, expectedAudience string) (*Principal, error) {
	parts := strings.Split(tokenStr, ".")
	if len(parts) != 3 {
		return nil, ErrTokenMalformed
	}

	headerJSON, err := b64URLDecode(parts[0])
	if err != nil {
		return nil, ErrTokenMalformed
	}
	var header struct {
		Alg string `json:"alg"`
		Typ string `json:"typ"`
	}
	if err := json.Unmarshal(headerJSON, &header); err != nil {
		return nil, ErrTokenMalformed
	}
	if header.Alg != "HS256" {
		return nil, ErrTokenMalformed
	}

	// 验签
	signingInput := parts[0] + "." + parts[1]
	if !hmacEqual(hmacSHA256([]byte(signingInput), m.secret), b64URLDecodeStringSafe(parts[2])) {
		return nil, ErrTokenSignature
	}

	// 解析 payload
	payloadJSON, err := b64URLDecode(parts[1])
	if err != nil {
		return nil, ErrTokenMalformed
	}

	// 标准 claims 先解析出来。
	// exp 兼容两种形态：Unix 秒（标准 JWT）与 RFC3339 字符串
	// （Principal.ExpiresAt 是 time.Time，默认会序列化成字符串）。
	var stdClaims struct {
		Exp json.RawMessage `json:"exp"`
	}
	if err := json.Unmarshal(payloadJSON, &stdClaims); err != nil {
		return nil, ErrTokenMalformed
	}

	// 过期检查
	if expUnix, err := parseExpClaim(stdClaims.Exp); err != nil {
		return nil, ErrTokenMalformed
	} else if expUnix > 0 && time.Now().Unix() > expUnix {
		return nil, ErrTokenExpired
	}

	// Principal
	var p Principal
	if err := json.Unmarshal(payloadJSON, &p); err != nil {
		return nil, ErrTokenMalformed
	}

	// Audience 检查
	if expectedAudience != "" && p.Audience != expectedAudience {
		return nil, ErrAudienceMismatch
	}

	return &p, nil
}

// VerifyRefresh 验证 refresh token，要求 audience 以 ":refresh" 结尾。
func (m *Manager) VerifyRefresh(tokenStr string, expectedAudience string) (*Principal, error) {
	p, err := m.Verify(tokenStr, expectedAudience+":refresh")
	if err != nil {
		return nil, err
	}
	// 把 :refresh 后缀剥离，返回给上层是原始 audience
	p.Audience = expectedAudience
	return p, nil
}

// sign 内部签发（HS256）。
func (m *Manager) sign(p Principal) (string, error) {
	headerJSON, _ := json.Marshal(map[string]string{"alg": "HS256", "typ": "JWT"})
	header := b64URLEncode(headerJSON)

	payloadJSON, err := json.Marshal(p)
	if err != nil {
		return "", fmt.Errorf("marshal payload: %w", err)
	}
	payload := b64URLEncode(payloadJSON)

	signingInput := header + "." + payload
	sig := hmacSHA256([]byte(signingInput), m.secret)
	sigEnc := b64URLEncode(sig)

	return signingInput + "." + sigEnc, nil
}

// ============================================================================
// 工具函数
// ============================================================================

func b64URLEncode(b []byte) string {
	return base64.RawURLEncoding.EncodeToString(b)
}

func b64URLDecode(s string) ([]byte, error) {
	return base64.RawURLEncoding.DecodeString(s)
}

func b64URLDecodeStringSafe(s string) []byte {
	b, err := b64URLDecode(s)
	if err != nil {
		return nil
	}
	return b
}

func hmacSHA256(msg, key []byte) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write(msg)
	return mac.Sum(nil)
}

func hmacEqual(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	return hmac.Equal(a, b)
}

// parseExpClaim 解析 exp claim，兼容 Unix 秒与 RFC3339 字符串两种形态。
// 空值返回 0（表示未设置过期时间）。
func parseExpClaim(raw json.RawMessage) (int64, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return 0, nil
	}

	var unix int64
	if err := json.Unmarshal(raw, &unix); err == nil {
		return unix, nil
	}

	var str string
	if err := json.Unmarshal(raw, &str); err != nil {
		return 0, err
	}
	t, err := time.Parse(time.RFC3339Nano, str)
	if err != nil {
		return 0, err
	}
	return t.Unix(), nil
}
