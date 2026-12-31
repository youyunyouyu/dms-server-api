package merchants

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	merchantmodel "dms-server-api/modules/merchant/model"
	"dms-server-api/modules/merchant/repository"
	"dms-server-api/modules/merchant/service"
	usermodel "dms-server-api/modules/user/model"
)

func setupHandlerTest(t *testing.T, repo *repository.Repository) (*gin.Engine, *Handler) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	return gin.New(), New(service.New(repo), nil)
}

// TestCreateMerchantReturnsInitialPassword 走完整 HTTP 链路，确认响应 data 里带 initial_password。
func TestCreateMerchantReturnsInitialPassword(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&merchantmodel.Merchant{}, &usermodel.User{}); err != nil {
		t.Fatalf("auto migrate: %v", err)
	}

	gin.SetMode(gin.TestMode)
	r := gin.New()
	RegisterRoutes(r.Group("/api/platform/v1"), db, nil)

	body := `{"name":"Acme","contact_name":"Owner","contact_phone":"13800000000","contact_email":"owner@example.com"}`
	req, _ := http.NewRequest("POST", "/api/platform/v1/merchants", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}

	var resp struct {
		Data struct {
			ID              uint64 `json:"id"`
			UserID          uint64 `json:"user_id"`
			InitialPassword string `json:"initial_password"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v, body = %s", err, w.Body.String())
	}
	if resp.Data.ID == 0 || resp.Data.UserID == 0 {
		t.Fatalf("id/user_id = %d/%d, body = %s", resp.Data.ID, resp.Data.UserID, w.Body.String())
	}
	if len(resp.Data.InitialPassword) != 12 {
		t.Fatalf("initial_password len = %d, want 12; body = %s", len(resp.Data.InitialPassword), w.Body.String())
	}
}

// TestMerchantsDBDisabled 验证 repo 为 nil（DB disabled）时 5 个接口均返回 503。
func TestMerchantsDBDisabled(t *testing.T) {
	r, h := setupHandlerTest(t, nil)

	r.POST("/api/platform/v1/merchants", h.Create)
	r.GET("/api/platform/v1/merchants", h.List)
	r.GET("/api/platform/v1/merchants/:id", h.Get)
	r.PUT("/api/platform/v1/merchants/:id", h.Update)
	r.DELETE("/api/platform/v1/merchants/:id", h.Delete)

	cases := []struct {
		name, method, path, body string
	}{
		{"create", "POST", "/api/platform/v1/merchants", `{"name":"Acme"}`},
		{"list", "GET", "/api/platform/v1/merchants?page=1&size=10", ""},
		{"get", "GET", "/api/platform/v1/merchants/1", ""},
		{"update", "PUT", "/api/platform/v1/merchants/1", `{"name":"Acme2"}`},
		{"delete", "DELETE", "/api/platform/v1/merchants/1", ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req, _ := http.NewRequest(tc.method, tc.path, bytes.NewBufferString(tc.body))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)

			if w.Code != http.StatusServiceUnavailable {
				t.Fatalf("status = %d, want 503", w.Code)
			}
		})
	}
}

// TestCreateMerchantValidation 校验参数错误在 DB 不可用时也返回 400。
func TestCreateMerchantValidation(t *testing.T) {
	r, h := setupHandlerTest(t, nil)
	r.POST("/api/platform/v1/merchants", h.Create)

	for _, body := range []string{`{"name":""}`, `{"name":"Acme","status":"paused"}`} {
		req, _ := http.NewRequest("POST", "/api/platform/v1/merchants", bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusBadRequest {
			t.Fatalf("body %s: status = %d, want 400", body, w.Code)
		}
	}
}
