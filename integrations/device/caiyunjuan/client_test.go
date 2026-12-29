package caiyunjuan

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"dms-server-api/integrations/device"
)

// fakeServer 模拟厂商 Open API：token 接口 + machines 接口。
func fakeServer(t *testing.T, machinesHandler http.HandlerFunc) (*httptest.Server, *int32) {
	t.Helper()
	var tokenCalls int32
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/auth/token", func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&tokenCalls, 1)
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["appSecret"] != "s3cret" {
			writeEnvelope(w, 2001, "invalid credentials", nil)
			return
		}
		writeEnvelope(w, 0, "ok", map[string]any{
			"accessToken": "token-1", "expiresIn": 7200, "accountId": 99,
		})
	})
	mux.HandleFunc("/api/v1/machines", machinesHandler)
	return httptest.NewServer(mux), &tokenCalls
}

func writeEnvelope(w http.ResponseWriter, code int, msg string, data any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"code": code, "message": msg, "isSuccess": code == 0, "data": data,
	})
}

func newTestClient(t *testing.T, server *httptest.Server, secret string) *Client {
	t.Helper()
	client, err := New(Config{BaseURL: server.URL, Timeout: 2 * time.Second}, Credentials{
		AppID: "10001", AppSecret: secret, Timezone: 8,
	})
	if err != nil {
		t.Fatalf("new client: %v", err)
	}
	return client
}

func TestMachinesSuccess(t *testing.T) {
	server, tokenCalls := fakeServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer token-1" {
			t.Errorf("missing bearer token, got %q", r.Header.Get("Authorization"))
		}
		writeEnvelope(w, 0, "ok", []map[string]any{
			{"id": 1, "machineNum": "M-1", "status": 1, "addressId": 7, "addressName": "A", "address": "B"},
		})
	})
	defer server.Close()

	client := newTestClient(t, server, "s3cret")
	machines, err := client.Machines(context.Background())
	if err != nil {
		t.Fatalf("machines: %v", err)
	}
	if len(machines) != 1 || machines[0].MachineNum != "M-1" || machines[0].Status != 1 {
		t.Fatalf("unexpected machines: %+v", machines)
	}
	if got := atomic.LoadInt32(tokenCalls); got != 1 {
		t.Fatalf("token should be fetched once, got %d", got)
	}

	// 第二次调用应命中进程内缓存，不再请求 token
	if _, err := client.Machines(context.Background()); err != nil {
		t.Fatalf("second machines: %v", err)
	}
	if got := atomic.LoadInt32(tokenCalls); got != 1 {
		t.Fatalf("token cache miss, calls = %d", got)
	}
}

func TestTokenInvalidRetryOnce(t *testing.T) {
	var attempts int32
	server, tokenCalls := fakeServer(t, func(w http.ResponseWriter, r *http.Request) {
		if atomic.AddInt32(&attempts, 1) == 1 {
			writeEnvelope(w, 2003, "token expired", nil)
			return
		}
		writeEnvelope(w, 0, "ok", []map[string]any{})
	})
	defer server.Close()

	client := newTestClient(t, server, "s3cret")
	if _, err := client.Machines(context.Background()); err != nil {
		t.Fatalf("machines should retry after token expiry: %v", err)
	}
	if got := atomic.LoadInt32(tokenCalls); got != 2 {
		t.Fatalf("want 2 token calls, got %d", got)
	}
}

func TestBusinessErrorSurfaced(t *testing.T) {
	server, _ := fakeServer(t, func(w http.ResponseWriter, r *http.Request) {
		writeEnvelope(w, 4001, "bad request", nil)
	})
	defer server.Close()

	client := newTestClient(t, server, "s3cret")
	_, err := client.Machines(context.Background())
	var apiErr *device.APIError
	if !errors.As(err, &apiErr) || apiErr.Code != 4001 {
		t.Fatalf("want APIError 4001, got %v", err)
	}
}

func TestInvalidCredentials(t *testing.T) {
	server, _ := fakeServer(t, func(w http.ResponseWriter, r *http.Request) {})
	defer server.Close()

	client := newTestClient(t, server, "wrong")
	if _, err := client.Machines(context.Background()); err == nil {
		t.Fatal("expect credential error")
	}
}

func TestNewRequiresBaseURL(t *testing.T) {
	if _, err := New(Config{}, Credentials{AppID: "1", AppSecret: "x"}); !errors.Is(err, device.ErrNotConfigured) {
		t.Fatalf("want ErrNotConfigured, got %v", err)
	}
}
