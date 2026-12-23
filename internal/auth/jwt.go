package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// devSecret 是仅用于开发环境的默认密钥。
// 生产环境必须通过配置注入真实 Secret（见 5.3 节）。
const devSecret = "dms-server-api-dev-secret-change-me"

// Manager 封装 JWT 签发和验证，一个实例对应一个密钥。
//
// 四端共享同一个 Manager，但通过不同的 Audience + 不同的 Claims 类型
// 实现签发与验证的隔离。不要为四端分别创建 Manager。
type Manager struct {
	secret     []byte
	issuer     string
	accessTTL  time.Duration
	refreshTTL time.Duration
}

// NewManager 构造一个 JWT Manager。
//
//	accessTTL  <= 0 时回退到默认 2h。
//	refreshTTL <= 0 时回退到默认 7d（保留现有"零值给默认值"的语义，
//	不引入"零值禁用 refresh"的冲突行为）。
//	secret 为空时使用开发默认值（生产环境必须显式配置）。
//	issuer 为空时使用默认 "dms-server-api"。
func NewManager(secret, issuer string, accessTTL, refreshTTL time.Duration) *Manager {
	if secret == "" {
		secret = devSecret
	}
	if accessTTL <= 0 {
		accessTTL = 2 * time.Hour
	}
	if refreshTTL <= 0 {
		refreshTTL = 7 * 24 * time.Hour
	}
	if issuer == "" {
		issuer = "dms-server-api"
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

// ============================================================================
// 签发入口 —— 四端独立
// ============================================================================

// SignPlatform 签发平台端 access token（aud = platform-api）。
func (m *Manager) SignPlatform(claims PlatformClaims) (string, error) {
	return m.signAccess(&claims, AudiencePlatform, m.accessTTL)
}

// SignMerchant 签发商家端 access token（aud = merchant-api）。
func (m *Manager) SignMerchant(claims MerchantClaims) (string, error) {
	return m.signAccess(&claims, AudienceMerchant, m.accessTTL)
}

// SignDevice 签发设备端 access token（aud = device-api）。
func (m *Manager) SignDevice(claims DeviceClaims) (string, error) {
	return m.signAccess(&claims, AudienceDevice, m.accessTTL)
}

// SignDeviceWithTTL 用指定 TTL 签发设备端 access token。
// 用于设备 Challenge-Response 认证（device_auth.token_ttl 独立配置）。
// ttl <= 0 时回退到 Manager 的默认 access TTL。
func (m *Manager) SignDeviceWithTTL(claims DeviceClaims, ttl time.Duration) (string, error) {
	if ttl <= 0 {
		ttl = m.accessTTL
	}
	return m.signAccess(&claims, AudienceDevice, ttl)
}

// SignOpenAPI 签发开放平台 access token（aud = open-api）。
func (m *Manager) SignOpenAPI(claims OpenAPIClaims) (string, error) {
	return m.signAccess(&claims, AudienceOpenAPI, m.accessTTL)
}

// SignPlatformPair 同时签发平台端 access + refresh token。
func (m *Manager) SignPlatformPair(claims PlatformClaims) (*TokenPair, error) {
	return m.signPair(&claims, AudiencePlatform)
}

// SignMerchantPair 同时签发商家端 access + refresh token。
func (m *Manager) SignMerchantPair(claims MerchantClaims) (*TokenPair, error) {
	return m.signPair(&claims, AudienceMerchant)
}

// SignDevicePair 同时签发设备端 access + refresh token。
func (m *Manager) SignDevicePair(claims DeviceClaims) (*TokenPair, error) {
	return m.signPair(&claims, AudienceDevice)
}

// SignOpenAPIPair 同时签发开放平台 access + refresh token。
func (m *Manager) SignOpenAPIPair(claims OpenAPIClaims) (*TokenPair, error) {
	return m.signPair(&claims, AudienceOpenAPI)
}

// ============================================================================
// 验证入口 —— 四端独立
// ============================================================================

// VerifyPlatform 验证平台端 access token，返回 PlatformClaims。
func (m *Manager) VerifyPlatform(token string) (*PlatformClaims, error) {
	var c PlatformClaims
	if err := m.verify(token, AudiencePlatform, &c); err != nil {
		return nil, err
	}
	return &c, nil
}

// VerifyMerchant 验证商家端 access token，返回 MerchantClaims。
func (m *Manager) VerifyMerchant(token string) (*MerchantClaims, error) {
	var c MerchantClaims
	if err := m.verify(token, AudienceMerchant, &c); err != nil {
		return nil, err
	}
	return &c, nil
}

// VerifyDevice 验证设备端 access token，返回 DeviceClaims。
func (m *Manager) VerifyDevice(token string) (*DeviceClaims, error) {
	var c DeviceClaims
	if err := m.verify(token, AudienceDevice, &c); err != nil {
		return nil, err
	}
	return &c, nil
}

// VerifyOpenAPI 验证开放平台 access token，返回 OpenAPIClaims。
func (m *Manager) VerifyOpenAPI(token string) (*OpenAPIClaims, error) {
	var c OpenAPIClaims
	if err := m.verify(token, AudienceOpenAPI, &c); err != nil {
		return nil, err
	}
	return &c, nil
}

// ============================================================================
// Refresh Token —— 独立 audience，不能通过 access token 验证入口
// ============================================================================

// VerifyPlatformRefresh 验证平台端 refresh token，返回原始 sub。
func (m *Manager) VerifyPlatformRefresh(token string) (string, error) {
	return m.verifyRefresh(token, AudiencePlatform)
}

// VerifyMerchantRefresh 验证商家端 refresh token，返回原始 sub。
func (m *Manager) VerifyMerchantRefresh(token string) (string, error) {
	return m.verifyRefresh(token, AudienceMerchant)
}

// VerifyDeviceRefresh 验证设备端 refresh token，返回原始 sub。
func (m *Manager) VerifyDeviceRefresh(token string) (string, error) {
	return m.verifyRefresh(token, AudienceDevice)
}

// VerifyOpenAPIRefresh 验证开放平台 refresh token，返回原始 sub。
func (m *Manager) VerifyOpenAPIRefresh(token string) (string, error) {
	return m.verifyRefresh(token, AudienceOpenAPI)
}

// ============================================================================
// 内部实现
// ============================================================================

// signPair 签发一套 access + refresh token（access 使用默认 TTL）。
// refresh token 只承载 sub，不携带业务权限数据。
func (m *Manager) signPair(claims Claims, aud string) (*TokenPair, error) {
	access, err := m.signAccess(claims, aud, m.accessTTL)
	if err != nil {
		return nil, err
	}
	refresh, err := m.signRefresh(claims.base().Subject, aud)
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

// signAccess 回填公共字段并签发 access token。
func (m *Manager) signAccess(claims Claims, aud string, ttl time.Duration) (string, error) {
	now := time.Now()
	claims.setBase(BaseClaims{
		Subject:   claims.base().Subject,
		Audience:  aud,
		ExpiresAt: now.Add(ttl).Unix(),
		IssuedAt:  now.Unix(),
		Issuer:    m.issuer,
	})
	if claims.base().Subject == "" {
		return "", fmt.Errorf("sign: subject must not be empty")
	}
	return m.sign(claims)
}

// signRefresh 以指定端 audience 签发 refresh token（aud 追加 ":refresh" 后缀）。
func (m *Manager) signRefresh(sub, aud string) (string, error) {
	if sub == "" {
		return "", fmt.Errorf("sign refresh: subject must not be empty")
	}
	now := time.Now()
	claims := &BaseClaims{
		Subject:   sub,
		Audience:  aud + RefreshAudienceSuffix,
		ExpiresAt: now.Add(m.refreshTTL).Unix(),
		IssuedAt:  now.Unix(),
		Issuer:    m.issuer,
	}
	return m.sign(claims)
}

// verify 验签并解析到具体端 claims。
//
// 校验顺序：格式 → 算法 → 签名 → exp → iss → aud → sub → 端特有必需字段。
func (m *Manager) verify(tokenStr, expectedAudience string, claims Claims) error {
	payload, err := m.parseAndVerify(tokenStr)
	if err != nil {
		return err
	}

	if err := json.Unmarshal(payload, claims); err != nil {
		return ErrTokenMalformed
	}
	base := claims.base()

	// exp 必须存在且有效
	if base.ExpiresAt <= 0 {
		return ErrInvalidClaims
	}
	if time.Now().Unix() >= base.ExpiresAt {
		return ErrTokenExpired
	}

	// iss 必须匹配
	if base.Issuer != m.issuer {
		return ErrIssuerMismatch
	}

	// aud 必须严格匹配当前端
	if base.Audience != expectedAudience {
		return ErrAudienceMismatch
	}

	// sub 必须非空
	if base.Subject == "" {
		return ErrInvalidClaims
	}

	// 当前端特有必需字段
	return claims.requiredOK()
}

// verifyRefresh 验证 refresh token（aud = expectedAudience + ":refresh"）。
// 验证成功后返回原始 sub；refresh token 不通过 access token 验证入口。
func (m *Manager) verifyRefresh(tokenStr, expectedAudience string) (string, error) {
	payload, err := m.parseAndVerify(tokenStr)
	if err != nil {
		return "", err
	}
	var base BaseClaims
	if err := json.Unmarshal(payload, &base); err != nil {
		return "", ErrTokenMalformed
	}

	if base.ExpiresAt <= 0 || time.Now().Unix() >= base.ExpiresAt {
		return "", ErrTokenExpired
	}
	if base.Issuer != m.issuer {
		return "", ErrIssuerMismatch
	}
	if base.Audience != expectedAudience+RefreshAudienceSuffix {
		return "", ErrAudienceMismatch
	}
	if base.Subject == "" {
		return "", ErrInvalidClaims
	}
	return base.Subject, nil
}

// parseAndVerify 强制 HS256 验签，返回原始 payload bytes。
func (m *Manager) parseAndVerify(tokenStr string) ([]byte, error) {
	parts := strings.Split(tokenStr, ".")
	if len(parts) != 3 {
		return nil, ErrTokenMalformed
	}

	// 解析 header 并强制 HS256（不信任 header 中未经校验的算法声明）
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

	// constant-time 验签
	signingInput := parts[0] + "." + parts[1]
	expectedSig := hmacSHA256([]byte(signingInput), m.secret)
	gotSig, err := b64URLDecode(parts[2])
	if err != nil {
		return nil, ErrTokenMalformed
	}
	if !hmacEqual(expectedSig, gotSig) {
		return nil, ErrTokenSignature
	}

	return b64URLDecode(parts[1])
}

// sign 内部签发（HS256）。
func (m *Manager) sign(claims Claims) (string, error) {
	headerJSON, _ := json.Marshal(map[string]string{"alg": "HS256", "typ": "JWT"})
	header := b64URLEncode(headerJSON)

	payloadJSON, err := json.Marshal(claims)
	if err != nil {
		return "", fmt.Errorf("marshal payload: %w", err)
	}
	payload := b64URLEncode(payloadJSON)

	signingInput := header + "." + payload
	sig := hmacSHA256([]byte(signingInput), m.secret)
	return signingInput + "." + b64URLEncode(sig), nil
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
