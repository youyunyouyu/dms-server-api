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

// wantPlatformRoutes 是「HTTP 接入层从 modules 迁到 api」重构前，挂在
// /api/platform/v1 下的全部路由（method + 完整路径），由 git HEAD 中的
// modules/{identity,user,device,system,deviceidentity}/routes.go 逐个枚举而来，
// 作为本次重构的回归基线：重构后既不能少一条，也不能多出一条。
//
// 说明：平台端 /auth/*（login / refresh / logout / me）在版本入口被刻意跳过
// （见 api/platform/v1/routes.go 的 TODO），因此基线由 24 条调整为 20 条；
// 后续新增平台端商户管理 5 条（/merchants CRUD），基线更新为 25 条。
// 该模块的 Handler 与 routes.go 仍完整保留在 api/platform/v1/auth，
// 并在 `make api-check` 的「未挂载模块」中明确列出，不会被静默忽略。
var wantPlatformRoutes = []string{
	// modules/system
	"GET /api/platform/v1/system/info",

	// modules/user
	"POST /api/platform/v1/users",
	"GET /api/platform/v1/users",
	"GET /api/platform/v1/users/:id",
	"PUT /api/platform/v1/users/:id",
	"DELETE /api/platform/v1/users/:id",

	// modules/merchant —— 平台端商户管理
	"POST /api/platform/v1/merchants",
	"GET /api/platform/v1/merchants",
	"GET /api/platform/v1/merchants/:id",
	"PUT /api/platform/v1/merchants/:id",
	"DELETE /api/platform/v1/merchants/:id",

	// modules/device
	"POST /api/platform/v1/devices",
	"GET /api/platform/v1/devices",
	"GET /api/platform/v1/devices/:id",
	"PUT /api/platform/v1/devices/:id",
	"DELETE /api/platform/v1/devices/:id",

	// modules/deviceidentity —— 平台端设备身份治理
	"POST /api/platform/v1/device-activation-codes",
	"GET /api/platform/v1/device-activation-codes",
	"GET /api/platform/v1/device-activation-codes/:id",
	"POST /api/platform/v1/device-activation-codes/:id/revoke",
	"GET /api/platform/v1/devices/:id/credentials",
	"POST /api/platform/v1/devices/:id/credentials/:key_id/revoke",
	"GET /api/platform/v1/devices/:id/fingerprints",
	"POST /api/platform/v1/devices/:id/disable",
	"POST /api/platform/v1/devices/:id/enable",

	// 菜单权限系统 —— 固定角色只读查询
	"GET /api/platform/v1/roles",
	"GET /api/platform/v1/roles/:id",
}

// TestRegisterRoutesMatchesLegacyPlatformRouteSet 断言 Platform API 的路由集合
// 与重构前完全一致（25 条已挂载路由，不多不少）。
func TestRegisterRoutesMatchesLegacyPlatformRouteSet(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	jwtMgr := auth.NewManager("test-secret", "test", time.Hour, time.Hour)

	RegisterRoutes(engine, nil, jwtMgr, nil, nil, config.DeviceAuthOptions{
		ChallengeTTL: time.Minute,
		TokenTTL:     time.Hour,
	}, nil, nil)

	assertRouteSet(t, engine, wantPlatformRoutes)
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
