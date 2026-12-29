package v1

import (
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"dms-server-api/internal/auth"
)

// wantMerchantRoutes 是「HTTP 接入层从 modules 迁到 api」重构前，挂在
// /api/merchant/v1 下的全部路由（method + 完整路径），由 git HEAD 中的
// modules/{identity,merchant,shop}/routes.go 逐个枚举而来，
// 作为本次重构的回归基线：重构后既不能少一条，也不能多出一条。
var wantMerchantRoutes = []string{
	// modules/identity —— 商家端 /auth/*
	"POST /api/merchant/v1/auth/login",
	"POST /api/merchant/v1/auth/refresh",
	"POST /api/merchant/v1/auth/logout",
	"GET /api/merchant/v1/auth/me",

	// modules/merchant —— self-service profile / members
	"GET /api/merchant/v1/profile",
	"PUT /api/merchant/v1/profile",
	"GET /api/merchant/v1/members",
	"POST /api/merchant/v1/members",
	"PUT /api/merchant/v1/members/:id",
	"DELETE /api/merchant/v1/members/:id",

	// modules/shop
	"POST /api/merchant/v1/shops",
	"GET /api/merchant/v1/shops",
	"GET /api/merchant/v1/shops/:id",
	"PUT /api/merchant/v1/shops/:id",
	"DELETE /api/merchant/v1/shops/:id",

	// 第三方设备接入 —— 账号绑定
	"POST /api/merchant/v1/integration-accounts",
	"GET /api/merchant/v1/integration-accounts/:id",
	"DELETE /api/merchant/v1/integration-accounts/:id",

	// 第三方设备接入 —— 设备查询与操作
	"GET /api/merchant/v1/devices",
	"GET /api/merchant/v1/devices/:mid",
	"GET /api/merchant/v1/devices/:mid/boxes",
	"GET /api/merchant/v1/devices/:mid/args",
	"GET /api/merchant/v1/devices/:mid/products",
	"GET /api/merchant/v1/devices/:mid/orders",
	"GET /api/merchant/v1/devices/:mid/incomes",
	"GET /api/merchant/v1/devices/:mid/faults",
	"GET /api/merchant/v1/devices/:mid/commands",
	"POST /api/merchant/v1/devices/:mid/boxes/batch-update",
	"POST /api/merchant/v1/devices/:mid/boxes/fill-full",
	"POST /api/merchant/v1/devices/:mid/boxes/power-test",
	"POST /api/merchant/v1/devices/:mid/args/batch-update",
	"POST /api/merchant/v1/devices/:mid/output",
}

// TestRegisterRoutesMatchesLegacyMerchantRouteSet 断言 Merchant API 的路由集合
// 与基线完全一致（基线包含第三方设备接入新增路由）。
func TestRegisterRoutesMatchesLegacyMerchantRouteSet(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	jwtMgr := auth.NewManager("test-secret", "test", time.Hour, time.Hour)

	RegisterRoutes(engine, nil, jwtMgr, nil)

	assertRouteSet(t, engine, wantMerchantRoutes)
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
