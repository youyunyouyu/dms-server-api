// Package crypto 提供设备身份体系用到的纯函数：激活码、Ed25519 公钥、签名内容与 nonce。
//
// 本包不依赖数据库 / Gin / Redis，便于单元测试。
package crypto

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
)

// PayloadVersion 是设备签名内容的版本前缀。
const PayloadVersion = "DMS-DEVICE-AUTH-V1"

// 随机字节长度。
const (
	activationCodeBytes = 20 // 160 bit 熵
	nonceBytes          = 32 // 256 bit 熵
)

// ErrInvalidPublicKey 表示公钥不是合法的 Base64 Ed25519 公钥。
var ErrInvalidPublicKey = errors.New("invalid ed25519 public key")

// ErrInvalidPrivateKey 表示私钥不是合法的 Base64 Ed25519 私钥。
var ErrInvalidPrivateKey = errors.New("invalid ed25519 private key")

// activationCodeEncoding 使用无填充的大写 Base32，便于人工输入。
var activationCodeEncoding = base32.StdEncoding.WithPadding(base32.NoPadding)

// GenerateActivationCode 生成一个高熵激活码（Base32，无填充，32 字符）。
func GenerateActivationCode() (string, error) {
	buf := make([]byte, activationCodeBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return activationCodeEncoding.EncodeToString(buf), nil
}

// HashActivationCode 计算激活码的 SHA-256 摘要（小写十六进制）。
//
// 计算前先做归一化：去掉空格与连字符、统一大写，
// 使人工输入时带空格/小写/连字符也能匹配。
func HashActivationCode(code string) string {
	normalized := normalizeActivationCode(code)
	sum := sha256.Sum256([]byte(normalized))
	return hex.EncodeToString(sum[:])
}

// normalizeActivationCode 去掉空白与连字符并转大写。
func normalizeActivationCode(code string) string {
	var b strings.Builder
	for _, r := range strings.ToUpper(strings.TrimSpace(code)) {
		if r == '-' || r == ' ' || r == '\t' || r == '\n' || r == '\r' {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// GenerateKeyPair 生成一对 Ed25519 密钥（CSPRNG），供设备自建密钥或联调测试使用。
func GenerateKeyPair() (ed25519.PublicKey, ed25519.PrivateKey, error) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	return pub, priv, nil
}

// EncodePrivateKey 把私钥编码为标准 Base64（64 字节：32 字节种子 + 32 字节公钥）。
func EncodePrivateKey(priv ed25519.PrivateKey) string {
	return base64.StdEncoding.EncodeToString(priv)
}

// ParsePrivateKey 解析 Base64 编码的 Ed25519 私钥，并严格校验长度为 64 字节。
func ParsePrivateKey(b64 string) (ed25519.PrivateKey, error) {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(b64))
	if err != nil || len(raw) != ed25519.PrivateKeySize {
		return nil, ErrInvalidPrivateKey
	}
	return ed25519.PrivateKey(raw), nil
}

// SignPayload 用私钥对 payload 签名，返回标准 Base64 编码的签名。
func SignPayload(priv ed25519.PrivateKey, payload []byte) string {
	return base64.StdEncoding.EncodeToString(ed25519.Sign(priv, payload))
}

// ParsePublicKey 解析 Base64 编码的 Ed25519 公钥，并严格校验长度为 32 字节。
func ParsePublicKey(b64 string) (ed25519.PublicKey, error) {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(b64))
	if err != nil {
		return nil, ErrInvalidPublicKey
	}
	if len(raw) != ed25519.PublicKeySize {
		return nil, ErrInvalidPublicKey
	}
	return ed25519.PublicKey(raw), nil
}

// EncodePublicKey 把公钥规范化为标准 Base64（入库与响应统一使用该形式）。
func EncodePublicKey(pub ed25519.PublicKey) string {
	return base64.StdEncoding.EncodeToString(pub)
}

// VerifySignature 校验 Ed25519 签名。签名使用标准 Base64 编码。
func VerifySignature(pub ed25519.PublicKey, payload []byte, sigB64 string) bool {
	sig, err := base64.StdEncoding.DecodeString(strings.TrimSpace(sigB64))
	if err != nil {
		return false
	}
	if len(sig) != ed25519.SignatureSize {
		return false
	}
	return ed25519.Verify(pub, payload, sig)
}

// BuildAuthPayload 构建标准化签名内容：
//
//	DMS-DEVICE-AUTH-V1\n{mid}\n{key_id}\n{nonce}
//
// 各项之间使用 LF 分隔，最后一项之后不添加换行。
func BuildAuthPayload(mid, keyID, nonce string) []byte {
	return []byte(PayloadVersion + "\n" + mid + "\n" + keyID + "\n" + nonce)
}

// NewNonce 生成一个 32 字节 CSPRNG nonce，并做标准 Base64 编码。
func NewNonce() (string, error) {
	buf := make([]byte, nonceBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(buf), nil
}

// HashNonce 计算 nonce 的 SHA-256 摘要（小写十六进制），用作 Redis key 片段。
func HashNonce(nonce string) string {
	sum := sha256.Sum256([]byte(nonce))
	return hex.EncodeToString(sum[:])
}
