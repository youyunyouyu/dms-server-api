package ginx

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"dms-server-api/pkg/response"
)

func newTestContext(t *testing.T) (*gin.Context, *httptest.ResponseRecorder) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/", nil)
	return c, w
}

// TestSuccess 验证成功响应固定为 200 + code 200 + message "success" + data。
func TestSuccess(t *testing.T) {
	c, w := newTestContext(t)
	Wrap(c).Success(map[string]any{"id": 1})

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	var body response.Response
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Code != http.StatusOK {
		t.Errorf("code = %d, want 200", body.Code)
	}
	if body.Message != "success" {
		t.Errorf("message = %q, want 'success'", body.Message)
	}
	data, ok := body.Data.(map[string]any)
	if !ok || data["id"] != float64(1) {
		t.Errorf("data = %#v", body.Data)
	}
}

// TestDecodeJSONOK 验证合法 JSON 返回 true 且写入请求结构体。
func TestDecodeJSONOK(t *testing.T) {
	c, w := newTestContext(t)
	c.Request = httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"alice"}`))

	var req struct {
		Name string `json:"name"`
	}
	if !Wrap(c).DecodeJSON(&req) {
		t.Fatalf("DecodeJSON = false, body = %s", w.Body.String())
	}
	if req.Name != "alice" {
		t.Errorf("name = %q, want 'alice'", req.Name)
	}
	if w.Body.Len() != 0 {
		t.Errorf("should not write response on success, got %s", w.Body.String())
	}
}

// TestDecodeJSONInvalid 验证非法 JSON 自动输出 400 并返回 false。
func TestDecodeJSONInvalid(t *testing.T) {
	c, w := newTestContext(t)
	c.Request = httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{`))

	var req struct{}
	if Wrap(c).DecodeJSON(&req) {
		t.Fatal("DecodeJSON should return false on invalid body")
	}
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", w.Code)
	}
	if !strings.Contains(w.Body.String(), `"code":400`) {
		t.Errorf("body = %s", w.Body.String())
	}
}

// TestPagination 验证 page / size 的默认值、合法值与非法值兜底。
func TestPagination(t *testing.T) {
	cases := []struct {
		name     string
		query    string
		wantPage int
		wantSize int
	}{
		{"默认值", "", 1, 10},
		{"合法值", "?page=2&size=20", 2, 20},
		{"非法值回退默认", "?page=abc&size=-1x", 1, 10},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := newTestContext(t)
			c.Request = httptest.NewRequest(http.MethodGet, "/users"+tc.query, nil)
			page, size := Wrap(c).Pagination(1, 10)
			if page != tc.wantPage || size != tc.wantSize {
				t.Errorf("page, size = %d, %d, want %d, %d", page, size, tc.wantPage, tc.wantSize)
			}
		})
	}
}

// TestFailWith 验证业务 code 默认等于 HTTP 状态码。
func TestFailWith(t *testing.T) {
	c, w := newTestContext(t)
	Wrap(c).FailWith(http.StatusNotFound, "not found")

	if w.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", w.Code)
	}
	var body response.Response
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Code != http.StatusNotFound || body.Message != "not found" {
		t.Errorf("body = %+v", body)
	}
}

// TestError 验证失败响应只返回 code 与 message，data 为空。
func TestError(t *testing.T) {
	c, w := newTestContext(t)
	Wrap(c).Error(http.StatusBadRequest, http.StatusBadRequest, "bad request")

	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", w.Code)
	}
	if strings.Contains(w.Body.String(), `"data"`) {
		t.Errorf("body should not contain data: %s", w.Body.String())
	}
	var body response.Response
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Code != http.StatusBadRequest || body.Message != "bad request" {
		t.Errorf("body = %+v", body)
	}
	if body.Data != nil {
		t.Errorf("data = %#v, want nil", body.Data)
	}
}
