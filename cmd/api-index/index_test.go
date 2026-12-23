package main

import (
	"net/http"
	"os"
	"path/filepath"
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
	root, _, err := moduleInfo()
	if err != nil {
		t.Fatalf("定位模块失败: %v", err)
	}

	want := renderMarkdown(collectForTest(t))

	indexPath := filepath.Join(root, "docs", "api", "endpoint-index.md")
	got, err := os.ReadFile(indexPath)
	if err != nil {
		t.Fatalf("读取接口索引失败（请先执行 make api-index）: %v", err)
	}
	if string(got) != want {
		t.Errorf("接口索引已过期：docs/api/endpoint-index.md 与路由注册不一致，请执行 make api-index 后提交")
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
// 条目仍会生成并标记未解析，并且整体报错——不会静默遗漏。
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
	if err := unresolvedError([]Endpoint{ep}); err == nil {
		t.Error("存在未解析路由时必须返回错误")
	}
	if err := unresolvedError([]Endpoint{{Resolved: true}}); err != nil {
		t.Errorf("全部解析成功时不应报错：%v", err)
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
