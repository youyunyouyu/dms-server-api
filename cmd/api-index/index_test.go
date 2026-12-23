package main

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// collectForTest 在当前模块内执行真实路由注册并返回接口索引条目。
func collectForTest(t *testing.T) []Endpoint {
	t.Helper()

	root, modulePath, err := moduleInfo()
	if err != nil {
		t.Fatalf("定位模块失败: %v", err)
	}
	endpoints, err := collectEndpoints(root, modulePath)
	if err != nil {
		t.Fatalf("收集接口失败: %v", err)
	}
	if len(endpoints) == 0 {
		t.Fatal("未收集到任何路由，请检查路由注册代码")
	}
	return endpoints
}

// TestEndpointIndexUpToDate 校验已提交的索引文档与当前路由注册一致：
// 新增 / 删除 / 修改路由后若未重新生成索引，本测试失败。
func TestEndpointIndexUpToDate(t *testing.T) {
	root, modulePath, err := moduleInfo()
	if err != nil {
		t.Fatalf("定位模块失败: %v", err)
	}

	endpoints := collectForTest(t)
	report, issues, err := checkOwnership(root, modulePath, endpoints)
	if err != nil {
		t.Fatalf("路由归属检查失败: %v", err)
	}
	if len(issues) > 0 {
		t.Fatalf("路由归属检查未通过：\n  - %s", strings.Join(issues, "\n  - "))
	}

	want := renderMarkdown(endpoints, report)

	indexPath := filepath.Join(root, "docs", "api", "endpoint-index.md")
	got, readErr := os.ReadFile(indexPath)
	if readErr != nil {
		t.Fatalf("读取接口索引失败（请先执行 make api-index）: %v", readErr)
	}
	if string(got) != want {
		t.Errorf("接口索引已过期：docs/api/endpoint-index.md 与路由注册不一致，请执行 make api-index 后提交")
	}
}

// TestRoutesOwnershipIsConsistent 断言每条真实路由都满足
// 「URL 业务目录 == Handler 声明目录 == 注册点所在目录」，且不存在跨模块注册。
func TestRoutesOwnershipIsConsistent(t *testing.T) {
	root, modulePath, err := moduleInfo()
	if err != nil {
		t.Fatalf("定位模块失败: %v", err)
	}
	endpoints := collectForTest(t)

	_, issues, err := checkOwnership(root, modulePath, endpoints)
	if err != nil {
		t.Fatalf("路由归属检查失败: %v", err)
	}
	for _, issue := range issues {
		t.Errorf("归属问题：%s", issue)
	}
}

// TestEveryEndpointHasRouteFile 保证每条业务路由都能定位到注册它的 routes.go。
func TestEveryEndpointHasRouteFile(t *testing.T) {
	root, _, err := moduleInfo()
	if err != nil {
		t.Fatalf("定位模块失败: %v", err)
	}

	for _, ep := range collectForTest(t) {
		if ep.ExpectedDir == "" {
			continue // 基础设施端点不参与业务归属
		}
		if ep.RouteFile == "" {
			t.Errorf("未定位到注册文件：%s %s（Handler %s）", ep.Method, ep.Path, ep.HandlerMethod)
			continue
		}
		if !strings.HasSuffix(ep.RouteFile, "/routes.go") {
			t.Errorf("Route File 必须是 routes.go：%s（%s %s）", ep.RouteFile, ep.Method, ep.Path)
		}
		if _, statErr := os.Stat(filepath.Join(root, filepath.FromSlash(ep.RouteFile))); statErr != nil {
			t.Errorf("Route File 不存在：%s（%s %s）", ep.RouteFile, ep.Method, ep.Path)
		}
	}
}

// TestUnmountedModulesReported 保证「有 routes.go 但未挂载」的模块被显式列出，
// 而不是静默消失（当前只有 api/platform/v1/auth）。
func TestUnmountedModulesReported(t *testing.T) {
	root, modulePath, err := moduleInfo()
	if err != nil {
		t.Fatalf("定位模块失败: %v", err)
	}
	endpoints := collectForTest(t)

	report, _, err := checkOwnership(root, modulePath, endpoints)
	if err != nil {
		t.Fatalf("路由归属检查失败: %v", err)
	}

	unmounted := make(map[string]bool, len(report.Unmounted))
	for _, m := range report.Unmounted {
		unmounted[m.Dir] = true
	}
	// 平台端认证模块当前刻意未挂载，必须在清单中显式可见
	if !unmounted["api/platform/v1/auth"] {
		t.Errorf("未挂载模块清单缺少 api/platform/v1/auth：%v", report.Unmounted)
	}
}

// TestOperationIDsUnique 保证每个接口都有唯一的 Operation ID。
func TestOperationIDsUnique(t *testing.T) {
	endpoints := collectForTest(t)

	seen := make(map[string]string, len(endpoints))
	for _, ep := range endpoints {
		route := ep.Method + " " + ep.Path
		if prev, ok := seen[ep.OperationID]; ok {
			t.Errorf("Operation ID 重复：%s 同时用于 %s 与 %s", ep.OperationID, prev, route)
			continue
		}
		seen[ep.OperationID] = route
	}
}

// TestAllHandlersResolved 保证每条路由都能定位到具体的 Handler 文件与方法，
// 且 Handler 文件真实存在——不允许静默遗漏。
func TestAllHandlersResolved(t *testing.T) {
	root, _, err := moduleInfo()
	if err != nil {
		t.Fatalf("定位模块失败: %v", err)
	}

	for _, ep := range collectForTest(t) {
		if !ep.Resolved {
			t.Errorf("Handler 未解析：%s %s ← %s", ep.Method, ep.Path, ep.HandlerSymbol)
			continue
		}
		if ep.HandlerFile == "" || ep.HandlerMethod == "" {
			t.Errorf("Handler 定位信息不完整：%s %s", ep.Method, ep.Path)
			continue
		}
		if _, statErr := os.Stat(filepath.Join(root, filepath.FromSlash(ep.HandlerFile))); statErr != nil {
			t.Errorf("Handler 文件不存在：%s（%s %s）", ep.HandlerFile, ep.Method, ep.Path)
		}
	}
}

// TestFourEndsCovered 保证索引覆盖四端接口分类。
func TestFourEndsCovered(t *testing.T) {
	endpoints := collectForTest(t)

	counts := make(map[string]int, len(endSections))
	for _, ep := range endpoints {
		counts[ep.End]++
	}
	for _, end := range []string{endPlatform, endMerchant, endDevice, endOpenAPI} {
		if counts[end] == 0 {
			t.Errorf("端 %s 没有任何接口，请检查对应 RegisterRoutes 是否被收集", end)
		}
	}
}

// TestUnresolvedHandlerIsReported 校验兜底机制：运行时符号在源码中找不到声明时，
// 条目仍会生成并标记未解析（不会静默遗漏）。
func TestUnresolvedHandlerIsReported(t *testing.T) {
	route := gin.RouteInfo{
		Method:  http.MethodGet,
		Path:    "/api/device/v1/unknown",
		Handler: "dms-server-api/api/device/v1.init.func1",
	}
	ep := newEndpoint(route, map[string]declInfo{})

	if ep.Resolved {
		t.Fatal("匿名函数不应被判定为已解析")
	}
	if ep.OperationID != "device.get.api-device-v1-unknown" {
		t.Errorf("未解析条目的 Operation ID 兜底规则不符：%s", ep.OperationID)
	}
}

// TestNormalizeOperationIDsResolvesDuplicates 校验重名时退回稳定兜底 ID。
func TestNormalizeOperationIDsResolvesDuplicates(t *testing.T) {
	endpoints := []Endpoint{
		{OperationID: "device.x.list", End: endDevice, Method: http.MethodGet, Path: "/api/device/v1/a"},
		{OperationID: "device.x.list", End: endDevice, Method: http.MethodGet, Path: "/api/device/v1/b"},
	}
	normalizeOperationIDs(endpoints)

	if endpoints[0].OperationID == endpoints[1].OperationID {
		t.Fatalf("重名未被解决：%s", endpoints[0].OperationID)
	}
	if endpoints[0].OperationID != "device.get.api-device-v1-a" {
		t.Errorf("兜底 Operation ID 不符：%s", endpoints[0].OperationID)
	}
}

// TestExpectedBusinessDir 校验 URL → 业务目录的推导规则。
func TestExpectedBusinessDir(t *testing.T) {
	cases := []struct {
		url  string
		want string
		ok   bool
	}{
		{"/api/device/v1/identity/register", "api/device/v1/identity", true},
		{"/api/device/v1/auth/logout", "api/device/v1/auth", true},
		{"/api/platform/v1/devices/:id/credentials", "api/platform/v1/devices", true},
		{"/api/platform/v1/device-activation-codes/:id/revoke", "api/platform/v1/device-activation-codes", true},
		{"/api/merchant/v1/members/:id", "api/merchant/v1/members", true},
		{"/open/v1/devices/:id/commands", "api/openapi/v1/devices", true},
		{"/open/oauth/token", "api/openapi/v1/oauth", true},
		{"/api/device/v1/enroll", "api/device/v1/enroll", true},
		{"/health", "", false},
		{"/ready", "", false},
		{"/api/unknown/v1/x", "", false},
		{"/api/device/v2/enroll", "", false},
	}
	for _, c := range cases {
		got, ok := expectedBusinessDir(c.url)
		if ok != c.ok || got != c.want {
			t.Errorf("expectedBusinessDir(%q) = (%q, %v), want (%q, %v)", c.url, got, ok, c.want, c.ok)
		}
	}
}

// TestAnonymousHandlerIsRejected 校验匿名函数注册会被明确标记为问题，不会被静默忽略。
func TestAnonymousHandlerIsRejected(t *testing.T) {
	dir := t.TempDir()
	writeGoFile(t, filepath.Join(dir, "api", "device", "v1", "bad", "routes.go"), `package bad

import "github.com/gin-gonic/gin"

func RegisterRoutes(parent *gin.RouterGroup) {
	parent.POST("/bad", func(c *gin.Context) {})
}
`)

	sites, err := scanRouteSites(dir)
	if err != nil {
		t.Fatalf("扫描路由失败: %v", err)
	}
	if len(sites) != 1 {
		t.Fatalf("期望扫描到 1 个注册点，实际 %d 个", len(sites))
	}
	if !strings.Contains(sites[0].Problem, "匿名函数") {
		t.Errorf("匿名函数未标记为问题：%+v", sites[0])
	}
}

// TestCrossModuleHandlerIsRejected 校验「用别的包/模块的 Handler 注册」无法解析为合法归属。
func TestCrossModuleHandlerIsRejected(t *testing.T) {
	dir := t.TempDir()
	writeGoFile(t, filepath.Join(dir, "api", "platform", "v1", "bad", "routes.go"), `package bad

import "github.com/gin-gonic/gin"

func RegisterRoutes(parent *gin.RouterGroup) {
	otherHandler.POST("/bad", something.Create)
}
`)

	sites, err := scanRouteSites(dir)
	if err != nil {
		t.Fatalf("扫描路由失败: %v", err)
	}
	if len(sites) != 1 {
		t.Fatalf("期望扫描到 1 个注册点，实际 %d 个", len(sites))
	}
	if !strings.Contains(sites[0].Problem, "跨模块") {
		t.Errorf("跨模块 Handler 未标记为问题：%+v", sites[0])
	}
}

// TestMountedModulesDetected 校验版本入口的模块组装能被正确识别（含连字符目录名）。
func TestMountedModulesDetected(t *testing.T) {
	root, modulePath, err := moduleInfo()
	if err != nil {
		t.Fatalf("定位模块失败: %v", err)
	}
	mounted, err := mountedModules(root, modulePath)
	if err != nil {
		t.Fatalf("解析挂载模块失败: %v", err)
	}

	want := []string{
		"api/device/v1/auth",
		"api/device/v1/config",
		"api/device/v1/enroll",
		"api/platform/v1/device-activation-codes",
		"api/platform/v1/devices",
		"api/merchant/v1/members",
		"api/merchant/v1/profile",
		"api/openapi/v1/oauth",
	}
	for _, dir := range want {
		if !mounted[dir] {
			t.Errorf("模块 %s 未被识别为已挂载", dir)
		}
	}
	if mounted["api/platform/v1/auth"] {
		t.Error("api/platform/v1/auth 当前未挂载，不应出现在已挂载集合中")
	}
}

// writeGoFile 写入测试用 Go 源文件。
func writeGoFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("创建目录失败: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("写入文件失败: %v", err)
	}
}
