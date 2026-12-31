package accesslog

import (
	"net/url"
	"strings"
	"testing"
)

func TestMaskJSONNested(t *testing.T) {
	body := `{"username":"alice","password":"p@ss","profile":{"access_token":"jwt-abc","nickname":"A"},"items":[{"refresh_token":"r1"}]}`
	got := maskBody(body, "application/json", false)

	for _, leaked := range []string{"p@ss", "jwt-abc", "r1"} {
		if strings.Contains(got, leaked) {
			t.Fatalf("sensitive value %q leaked: %s", leaked, got)
		}
	}
	if !strings.Contains(got, `"alice"`) || !strings.Contains(got, `"nickname":"A"`) {
		t.Fatalf("non-sensitive fields should be kept: %s", got)
	}
}

func TestMaskJSONCaseInsensitive(t *testing.T) {
	got := maskBody(`{"PASSWORD":"x","Client_Secret":"y"}`, "application/json", false)
	if strings.Contains(got, `"x"`) || strings.Contains(got, `"y"`) {
		t.Fatalf("case-insensitive mask failed: %s", got)
	}
}

func TestMaskFormBody(t *testing.T) {
	got := maskBody("user=alice&password=secret&api_key=k1", "application/x-www-form-urlencoded", false)
	if strings.Contains(got, "secret") || strings.Contains(got, "k1") {
		t.Fatalf("form mask failed: %s", got)
	}
	if !strings.Contains(got, "user=alice") {
		t.Fatalf("non-sensitive form field lost: %s", got)
	}
}

func TestMaskTruncatedJSONFallsBackToRegex(t *testing.T) {
	// 截断后的 JSON 无法解析，必须走正则兜底而不是原样保留。
	got := maskBody(`{"username":"alice","password":"p@ss`, "application/json", true)
	if strings.Contains(got, "p@ss") {
		t.Fatalf("truncated json leaked password: %s", got)
	}
}

func TestMaskUnparseableWithKeywordIsRedacted(t *testing.T) {
	got := maskBody("this document mentions authorization somewhere", "text/plain", false)
	if got != redactedBody {
		t.Fatalf("want redacted placeholder, got %q", got)
	}
}

func TestMaskPlainKeepsHarmlessText(t *testing.T) {
	got := maskBody("device offline", "text/plain", false)
	if got != "device offline" {
		t.Fatalf("harmless text should be kept, got %q", got)
	}
}

func TestMaskURL(t *testing.T) {
	u, err := url.Parse("/api/merchant/v1/devices?access_token=abc&page=2")
	if err != nil {
		t.Fatalf("parse url: %v", err)
	}
	got := maskURL(u)
	if strings.Contains(got, "abc") {
		t.Fatalf("query token leaked: %s", got)
	}
	if !strings.Contains(got, "page=2") {
		t.Fatalf("non-sensitive query lost: %s", got)
	}
}

func TestMaskURLWithoutSensitiveKeepsOriginal(t *testing.T) {
	u, _ := url.Parse("/api/device/v1/logs?b=2&a=1")
	if got := maskURL(u); got != "/api/device/v1/logs?b=2&a=1" {
		t.Fatalf("url should be untouched, got %s", got)
	}
}
