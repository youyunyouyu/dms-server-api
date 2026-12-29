// Package secret 用 AES-256-GCM 加解密厂商 AppSecret。
//
// 主密钥由配置项 integration.secret_key 派生（SHA-256），
// 因而不强制运维生成 32 字节密钥；密文为 base64(nonce||ciphertext)。
package secret

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
)

// ErrInvalidCipher 密文格式非法或密钥不匹配。
var ErrInvalidCipher = errors.New("invalid secret cipher")

// Seal 加密明文。
func Seal(masterKey, plain string) (string, error) {
	aead, err := newAEAD(masterKey)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	out := aead.Seal(nonce, nonce, []byte(plain), nil)
	return base64.StdEncoding.EncodeToString(out), nil
}

// Open 解密由 Seal 生成的密文。
func Open(masterKey, cipherText string) (string, error) {
	aead, err := newAEAD(masterKey)
	if err != nil {
		return "", err
	}
	raw, err := base64.StdEncoding.DecodeString(cipherText)
	if err != nil || len(raw) < aead.NonceSize() {
		return "", ErrInvalidCipher
	}
	nonce, body := raw[:aead.NonceSize()], raw[aead.NonceSize():]
	plain, err := aead.Open(nil, nonce, body, nil)
	if err != nil {
		return "", ErrInvalidCipher
	}
	return string(plain), nil
}

func newAEAD(masterKey string) (cipher.AEAD, error) {
	if masterKey == "" {
		return nil, fmt.Errorf("empty master key")
	}
	key := sha256.Sum256([]byte(masterKey))
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}
