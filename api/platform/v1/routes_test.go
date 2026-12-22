package v1

import (
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/youyun/dms-server-api/internal/auth"
	"github.com/youyun/dms-server-api/internal/config"
)

// TestRegisterRoutesRegistersDeviceIdentityEndpoints 校验：
//  1. 路由注册不 panic（/devices/:id 与 /devices/:id/credentials 的 wildcard 名称必须一致）；
//  2. 9 个设备治理接口全部挂在 /api/platform/v1 下。
func TestRegisterRoutesRegistersDeviceIdentityEndpoints(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	jwtMgr := auth.NewManager("test-secret", "test", time.Hour, time.Hour)

	RegisterRoutes(engine, nil, jwtMgr, nil, nil, config.DeviceAuthOptions{
		ChallengeTTL: time.Minute,
		TokenTTL:     time.Hour,
	})

	want := map[string]bool{
		"POST /api/platform/v1/device-activation-codes":                false,
		"GET /api/platform/v1/device-activation-codes":                 false,
		"GET /api/platform/v1/device-activation-codes/:id":             false,
		"POST /api/platform/v1/device-activation-codes/:id/revoke":     false,
		"GET /api/platform/v1/devices/:id/credentials":                 false,
		"POST /api/platform/v1/devices/:id/credentials/:key_id/revoke": false,
		"GET /api/platform/v1/devices/:id/fingerprints":                false,
		"POST /api/platform/v1/devices/:id/disable":                    false,
		"POST /api/platform/v1/devices/:id/enable":                     false,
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
