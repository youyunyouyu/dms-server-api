package crypto

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"strings"
	"testing"
)

func TestGenerateActivationCodeUniqueness(t *testing.T) {
	const n = 200
	seen := make(map[string]struct{}, n)
	for i := 0; i < n; i++ {
		code, err := GenerateActivationCode()
		if err != nil {
			t.Fatalf("GenerateActivationCode() error = %v", err)
		}
		if len(code) != 32 {
			t.Fatalf("code length = %d, want 32 (%q)", len(code), code)
		}
		if strings.ContainsAny(code, "=- ") {
			t.Fatalf("code should be padding/space free, got %q", code)
		}
		if _, dup := seen[code]; dup {
			t.Fatalf("duplicate activation code generated: %q", code)
		}
		seen[code] = struct{}{}
	}
}

func TestHashActivationCodeStableAndNormalized(t *testing.T) {
	code, err := GenerateActivationCode()
	if err != nil {
		t.Fatal(err)
	}
	hash := HashActivationCode(code)
	if len(hash) != 64 {
		t.Fatalf("hash length = %d, want 64 hex chars", len(hash))
	}
	if hash != HashActivationCode(code) {
		t.Fatal("hash should be stable for the same input")
	}

	// 小写、空格、连字符归一化后摘要一致
	normalized := strings.ToLower(code)
	withSeparators := normalized[:8] + "-" + normalized[8:16] + " " + normalized[16:]
	if got := HashActivationCode(withSeparators); got != hash {
		t.Fatalf("normalized hash = %q, want %q", got, hash)
	}

	if HashActivationCode(code+"X") == hash {
		t.Fatal("different code should produce different hash")
	}
}

func TestParsePublicKey(t *testing.T) {
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	encoded := base64.StdEncoding.EncodeToString(pub)

	parsed, err := ParsePublicKey(encoded)
	if err != nil {
		t.Fatalf("ParsePublicKey() error = %v", err)
	}
	if !parsed.Equal(pub) {
		t.Fatal("parsed public key differs from original")
	}
	if EncodePublicKey(parsed) != encoded {
		t.Fatal("EncodePublicKey should round-trip")
	}

	cases := map[string]string{
		"not base64":     "!!!not-base64!!!",
		"wrong key size": base64.StdEncoding.EncodeToString([]byte("short")),
		"empty":          "",
	}
	for name, input := range cases {
		if _, err := ParsePublicKey(input); err == nil {
			t.Errorf("%s: expected error, got nil", name)
		}
	}
}

func TestVerifySignature(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	payload := BuildAuthPayload("SJK600001", "key-1", "nonce-value")
	sig := base64.StdEncoding.EncodeToString(ed25519.Sign(priv, payload))

	if !VerifySignature(pub, payload, sig) {
		t.Fatal("valid signature should verify")
	}

	// payload 被篡改
	if VerifySignature(pub, BuildAuthPayload("SJK600002", "key-1", "nonce-value"), sig) {
		t.Fatal("tampered payload should not verify")
	}

	// 错误私钥签名
	_, otherPriv, _ := ed25519.GenerateKey(rand.Reader)
	wrongSig := base64.StdEncoding.EncodeToString(ed25519.Sign(otherPriv, payload))
	if VerifySignature(pub, payload, wrongSig) {
		t.Fatal("signature from another key should not verify")
	}

	// 非法 Base64 / 长度错误
	if VerifySignature(pub, payload, "!!!") {
		t.Fatal("invalid base64 signature should not verify")
	}
	if VerifySignature(pub, payload, base64.StdEncoding.EncodeToString([]byte("short"))) {
		t.Fatal("wrong signature length should not verify")
	}
}

func TestBuildAuthPayloadBytes(t *testing.T) {
	payload := BuildAuthPayload("SJK600001", "uuid-key", "bm9uY2U=")
	want := "DMS-DEVICE-AUTH-V1\nSJK600001\nuuid-key\nbm9uY2U="
	if string(payload) != want {
		t.Fatalf("payload = %q, want %q", string(payload), want)
	}
	if strings.HasSuffix(string(payload), "\n") {
		t.Fatal("payload must not end with newline")
	}
}

func TestNewNonceAndHash(t *testing.T) {
	nonce, err := NewNonce()
	if err != nil {
		t.Fatalf("NewNonce() error = %v", err)
	}
	raw, err := base64.StdEncoding.DecodeString(nonce)
	if err != nil {
		t.Fatalf("nonce is not standard base64: %v", err)
	}
	if len(raw) != 32 {
		t.Fatalf("nonce bytes = %d, want 32", len(raw))
	}

	other, _ := NewNonce()
	if nonce == other {
		t.Fatal("two nonces should not be equal")
	}

	hash := HashNonce(nonce)
	if len(hash) != 64 {
		t.Fatalf("nonce hash length = %d, want 64", len(hash))
	}
	if hash != HashNonce(nonce) {
		t.Fatal("nonce hash should be stable")
	}
}
