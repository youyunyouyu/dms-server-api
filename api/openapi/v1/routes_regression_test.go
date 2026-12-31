package v1

import (
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"dms-server-api/internal/auth"
)

// wantOpenAPIRoutes 是「HTTP 接入层从 modules 迁到 api」重构前，Open API 注册的
// 全部路由（method + 完整路径），由 git HEAD 中的 api/openapi/v1/routes.go 与
// modules/openauth/routes.go 逐个枚举而来，作为本次重构的回归基线：
// 重构后既不能少一条，也不能多出一条。
//
// 注意：OAuth2 token 端点是 /open/oauth/token（无版本号），不属于 /open/v1 前缀。
var wantOpenAPIRoutes = []string{
	// modules/openauth —— OAuth2 Client Credentials
	"POST /open/oauth/token",

	// /open/v1/devices —— devices:read scope
	"GET /open/v1/devices",
	"GET /open/v1/devices/:id",
	"GET /open/v1/devices/:id/status",

	// /open/v1/devices/:id/commands —— commands:send scope
	"POST /open/v1/devices/:id/commands",

	// /open/v1/orders —— orders:read scope
	"GET /open/v1/orders",
	"GET /open/v1/orders/:id",
}

// TestRegisterRoutesMatchesLegacyOpenAPIRouteSet 断言 Open API 的路由集合
// 与重构前完全一致（7 条，不多不少）。
func TestRegisterRoutesMatchesLegacyOpenAPIRouteSet(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	jwtMgr := auth.NewManager("test-secret", "test", time.Hour, time.Hour)

	RegisterRoutes(engine, jwtMgr, nil)

	assertRouteSet(t, engine, wantOpenAPIRoutes)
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
