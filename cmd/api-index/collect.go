package main

import (
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	callbackv1 "dms-server-api/api/callback/v1"
	devicev1 "dms-server-api/api/device/v1"
	merchantv1 "dms-server-api/api/merchant/v1"
	openapiv1 "dms-server-api/api/openapi/v1"
	platformv1 "dms-server-api/api/platform/v1"
	"dms-server-api/internal/auth"
	"dms-server-api/internal/config"
	internalhttp "dms-server-api/internal/http"
)

// 端标识（四端 + 第三方回调 + 基础设施端点）。
const (
	endPlatform = "platform"
	endMerchant = "merchant"
	endDevice   = "device"
	endOpenAPI  = "openapi"
	endCallback = "callback"
	endInfra    = "infra"
)

// endOrder 是索引中端的展示顺序。
var endOrder = map[string]int{
	endPlatform: 0,
	endMerchant: 1,
	endDevice:   2,
	endOpenAPI:  3,
	endCallback: 4,
	endInfra:    5,
}

// Endpoint 是接口索引中的一行，字段全部来自路由注册结果与源码声明。
type Endpoint struct {
	OperationID   string // 唯一 Operation ID
	Method        string // HTTP Method
	Path          string // 完整 URL（含各层级 group 前缀）
	End           string // 所属端
	Module        string // 业务模块（Handler 声明所在包目录名）
	HandlerSymbol string // gin 运行时 Handler 符号
	HandlerFile   string // Handler 声明所在文件（相对模块根目录）
	HandlerDir    string // Handler 声明所在目录（相对模块根目录）
	HandlerRecv   string // Handler 接收者类型（普通函数为空）
	HandlerName   string // Handler 方法名（不含接收者）
	HandlerMethod string // Handler 方法（含接收者类型，如 Handler.List）

	// 以下字段由路由归属检查填充
	ExpectedDir string // 按 URL 推导出的预期业务目录；基础设施端为空
	RouteFile   string // 注册该路由的 routes.go（相对模块根目录）

	Resolved bool // Handler 是否成功定位到源码声明
}

// collectEndpoints 执行真实路由注册并汇总为接口索引条目。
func collectEndpoints(root, modulePath string) ([]Endpoint, error) {
	decls, err := loadDecls(root, modulePath)
	if err != nil {
		return nil, err
	}

	routes := buildEngine().Routes()
	endpoints := make([]Endpoint, 0, len(routes))
	for _, route := range routes {
		endpoints = append(endpoints, newEndpoint(route, decls))
	}

	normalizeOperationIDs(endpoints)

	sort.Slice(endpoints, func(i, j int) bool {
		if endOrder[endpoints[i].End] != endOrder[endpoints[j].End] {
			return endOrder[endpoints[i].End] < endOrder[endpoints[j].End]
		}
		if endpoints[i].Path != endpoints[j].Path {
			return endpoints[i].Path < endpoints[j].Path
		}
		return endpoints[i].Method < endpoints[j].Method
	})
	return endpoints, nil
}

// buildEngine 在进程内注册与生产一致的路由。
//
// 复用 internal/http.New 构造 engine（含 /health、/ready 与统一中间件链），
// 再按 internal/bootstrap.RegisterRoutes(deps, "all") 的组合注册四端全部路由；
// 依赖全部传 nil —— 各 RegisterRoutes 均按 nil 安全约定实现（仅构造 Handler，
// 不触碰 DB / Redis）。
func buildEngine() *gin.Engine {
	gin.SetMode(gin.ReleaseMode)

	engine := internalhttp.New(config.HTTPOptions{}, zap.NewNop(), nil, nil).Engine()

	jwtMgr := auth.NewManager("api-index-placeholder-secret", "api-index", time.Hour, time.Hour)
	deviceAuth := config.DeviceAuthOptions{ChallengeTTL: time.Minute, TokenTTL: time.Hour}

	platformv1.RegisterRoutes(engine, nil, jwtMgr, nil, nil, deviceAuth, nil, nil)
	merchantv1.RegisterRoutes(engine, nil, jwtMgr, nil, nil, nil)
	callbackv1.RegisterRoutes(engine, nil, nil)
	devicev1.RegisterRoutes(engine, nil, jwtMgr, nil, nil, deviceAuth, nil)
	openapiv1.RegisterRoutes(engine, jwtMgr, nil)

	return engine
}

// newEndpoint 由一条注册结果构造索引条目，并尝试定位其 Handler 声明。
func newEndpoint(route gin.RouteInfo, decls map[string]declInfo) Endpoint {
	symbol := strings.TrimSuffix(route.Handler, "-fm")
	ep := Endpoint{
		Method:        route.Method,
		Path:          route.Path,
		End:           classifyEnd(route.Path),
		HandlerSymbol: symbol,
	}

	decl, ok := decls[symbol]
	if !ok {
		// 兜底：仍生成条目并标记未解析，由调用方以非 0 退出提醒修复。
		ep.Module = "unknown"
		ep.HandlerMethod = symbol
		ep.OperationID = ep.End + "." + strings.ToLower(route.Method) + "." + pathSlug(route.Path)
		return ep
	}

	ep.Resolved = true
	ep.Module = decl.module
	ep.HandlerFile = decl.file
	ep.HandlerDir = decl.dir
	ep.HandlerRecv = decl.recv
	ep.HandlerName = decl.name
	ep.HandlerMethod = decl.name
	if decl.recv != "" {
		ep.HandlerMethod = decl.recv + "." + decl.name
	}
	ep.OperationID = ep.End + "." + moduleToken(decl.module) + "." + lowerCamel(decl.name)
	return ep
}

// moduleToken 把目录名转成 Operation ID 中合法的标识段。
// 目录名必须等于 URL 段，允许连字符（如 device-activation-codes），
// 但 Operation ID 需要是标识符，因此去掉连字符。
func moduleToken(dir string) string {
	return strings.ReplaceAll(dir, "-", "")
}

// normalizeOperationIDs 保证 Operation ID 全表唯一：出现重名时退回
// 「端.method.路径 slug」形式（仍然确定、可复现，不依赖生成顺序）。
func normalizeOperationIDs(endpoints []Endpoint) {
	counts := make(map[string]int, len(endpoints))
	for _, ep := range endpoints {
		counts[ep.OperationID]++
	}
	for i := range endpoints {
		if counts[endpoints[i].OperationID] < 2 {
			continue
		}
		endpoints[i].OperationID = endpoints[i].End + "." +
			strings.ToLower(endpoints[i].Method) + "." + pathSlug(endpoints[i].Path)
	}
}

// classifyEnd 按 URL 前缀划分四端与基础设施端点。
func classifyEnd(path string) string {
	switch {
	case strings.HasPrefix(path, "/api/platform/"):
		return endPlatform
	case strings.HasPrefix(path, "/api/merchant/"):
		return endMerchant
	case strings.HasPrefix(path, "/api/device/"):
		return endDevice
	case strings.HasPrefix(path, "/api/callback/"):
		return endCallback
	case strings.HasPrefix(path, "/open/"):
		return endOpenAPI
	default:
		return endInfra
	}
}

// lowerCamel 把 Handler 方法名转成 lowerCamel 形式作为 Operation ID 的动作段。
func lowerCamel(s string) string {
	runes := []rune(s)
	if len(runes) == 0 {
		return s
	}
	if unicode.IsUpper(runes[0]) {
		runes[0] = unicode.ToLower(runes[0])
	}
	return string(runes)
}

// pathSlug 把 URL 路径转成稳定的 slug（仅用于 Operation ID 冲突时的兜底）。
func pathSlug(path string) string {
	replacer := strings.NewReplacer("/", "-", ":", "", "*", "")
	slug := strings.Trim(strings.ToLower(replacer.Replace(path)), "-")
	for strings.Contains(slug, "--") {
		slug = strings.ReplaceAll(slug, "--", "-")
	}
	return slug
}
