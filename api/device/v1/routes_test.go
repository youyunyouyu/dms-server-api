package v1

import (
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/youyun/dms-server-api/internal/auth"
	"github.com/youyun/dms-server-api/internal/config"
)

// TestRegisterRoutesRegistersDeviceIdentityEndpoints 校验设备端新增接口已注册。
func TestRegisterRoutesRegistersDeviceIdentityEndpoints(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	jwtMgr := auth.NewManager("test-secret", "test", time.Hour, time.Hour)

	RegisterRoutes(engine, nil, jwtMgr, nil, nil, config.DeviceAuthOptions{
		ChallengeTTL: time.Minute,
		TokenTTL:     time.Hour,
	})

	want := map[string]bool{
		"POST /api/device/v1/enroll":         false,
		"POST /api/device/v1/auth/challenge": false,
		"POST /api/device/v1/auth/verify":    false,
		// 原有密码登录链路必须保持注册
		"POST /api/device/v1/auth/login": false,
	}

	for _, r := range engine.Routes() {
		key := r.Method + " " + r.Path
		if _, ok := want[key]; ok {
			want[key] = true
		}
	}
	for key, found := range want {
		if !found {
			t.Errorf("route %q is not registered", key)
		}
	}
}
