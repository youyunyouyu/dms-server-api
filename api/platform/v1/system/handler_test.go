// Package system_test 使用 Go 外部测试包模式。
package system_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	systemapi "dms-server-api/api/platform/v1/system"
	"dms-server-api/modules/system/service"
	"dms-server-api/pkg/response"
)

func TestSystemInfoHandler_DBDisabled(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := service.New(nil, "v1.2.3")
	h := systemapi.New(svc)

	r := gin.New()
	r.GET("/api/v1/system/info", h.Info)

	req, _ := http.NewRequest("GET", "/api/v1/system/info", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}

	var resp response.Response
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.Code != 200 {
		t.Errorf("resp.code = %d, want 200", resp.Code)
	}
}
