package v1

import (
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"dms-server-api/internal/auth"
	"dms-server-api/internal/config"
)

// wantDeviceRoutes 是「HTTP 接入层从 modules 迁到 api」重构前，挂在
// /api/device/v1 下的全部路由（method + 完整路径），由 git HEAD 中的
// modules/{deviceidentity,deviceauth,devicecomm}/routes.go 逐个枚举而来，
// 作为本次重构的回归基线：重构后既不能少一条，也不能多出一条。
var wantDeviceRoutes = []string{
	// modules/deviceidentity —— 设备端注册与挑战应答（免认证）
	"POST /api/device/v1/enroll",
	// 重构后新增：生成测试用设备密钥对（免认证，不存储）
	"POST /api/device/v1/keypair",
	"POST /api/device/v1/auth/challenge",
	"POST /api/device/v1/auth/verify",
	// 重构后新增：生成测试用签名（免认证，不存储私钥）
	"POST /api/device/v1/auth/sign",

	// modules/deviceauth —— 设备端密码登录
	"POST /api/device/v1/auth/login",
	"POST /api/device/v1/auth/refresh",
	"POST /api/device/v1/auth/logout",

	// modules/devicecomm —— 设备通信（device-api 认证）
	"POST /api/device/v1/heartbeat",
	"GET /api/device/v1/config",
	"POST /api/device/v1/config/ack",
	"POST /api/device/v1/status",
	"POST /api/device/v1/events",
	"POST /api/device/v1/logs",
}

// TestRegisterRoutesMatchesLegacyDeviceRouteSet 断言 Device API 的路由集合
// 与基线一致（14 条：重构前 12 条 + 重构后新增的测试用密钥对 / 签名接口）。
func TestRegisterRoutesMatchesLegacyDeviceRouteSet(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	jwtMgr := auth.NewManager("test-secret", "test", time.Hour, time.Hour)

	RegisterRoutes(engine, nil, jwtMgr, nil, nil, config.DeviceAuthOptions{
		ChallengeTTL: time.Minute,
		TokenTTL:     time.Hour,
	}, nil)

	assertRouteSet(t, engine, wantDeviceRoutes)
}

// assertRouteSet 比较 engine 实际注册的 (method, path) 集合与期望集合是否完全相等，
// 失败时按排序后的稳定顺序打印缺失 / 多余的路由，便于定位差异。
func assertRouteSet(t *testing.T, engine *gin.Engine, want []string) {
	t.Helper()

	got := make([]string, 0, len(engine.Routes()))
	for _, r := range engine.Routes() {
		got = append(got, r.Method+" "+r.Path)
	}
	sort.Strings(got)

	sortedWant := append([]string(nil), want...)
	sort.Strings(sortedWant)

	if strings.Join(got, "\n") == strings.Join(sortedWant, "\n") {
		return
	}

	gotSet := make(map[string]bool, len(got))
	for _, k := range got {
		gotSet[k] = true
	}
	wantSet := make(map[string]bool, len(sortedWant))
	for _, k := range sortedWant {
		wantSet[k] = true
	}

	t.Errorf("route set mismatch: want %d routes, got %d", len(sortedWant), len(got))
	for _, k := range sortedWant {
		if !gotSet[k] {
			t.Errorf("missing route:    %s", k)
		}
	}
	for _, k := range got {
		if !wantSet[k] {
			t.Errorf("unexpected route: %s", k)
		}
	}
	t.Logf("actual registered routes:\n%s", strings.Join(got, "\n"))
}
