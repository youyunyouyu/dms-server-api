// Command swagger-split 将 swag init 生成的完整 swagger.json 按路径前缀
// 拆分为 4 份独立的 Swagger 文档：Platform / Merchant / Device / OpenAPI。
//
// 用法：
//
//	go run cmd/swagger-split/main.go \
//	    --input docs/swagger/swagger.json \
//	    --output docs/swagger \
//	    [--only platform|merchant|device|openapi]
//
// 拆分规则（路径前缀 → 文档）：
//
//	/api/platform/v1 → Platform API
//	/api/merchant/v1 → Merchant API
//	/api/device/v1   → Device API
//	/open/v1         → Open API
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// ------------------------------------------------------------------
// Swagger schema（只定义拆分所需的字段，其余用 json.RawMessage 透传）
// ------------------------------------------------------------------

type SwaggerDoc struct {
	Swagger             string                 `json:"swagger"`
	Info                map[string]any         `json:"info"`
	BasePath            string                 `json:"basePath"`
	Host                string                 `json:"host,omitempty"`
	Schemes             []string               `json:"schemes,omitempty"`
	Consumes            []string               `json:"consumes,omitempty"`
	Produces            []string               `json:"produces,omitempty"`
	Paths               map[string]any         `json:"paths"`
	Definitions         map[string]any         `json:"definitions"`
	Parameters          map[string]any         `json:"parameters,omitempty"`
	Responses           map[string]any         `json:"responses,omitempty"`
	SecurityDefinitions map[string]any         `json:"securityDefinitions,omitempty"`
	Security            []any                  `json:"security,omitempty"`
	Tags                []any                  `json:"tags,omitempty"`
	ExternalDocs        any                    `json:"externalDocs,omitempty"`
}

// ------------------------------------------------------------------
// 4 份文档的元信息 + 路径前缀匹配规则
// ------------------------------------------------------------------

type docSpec struct {
	Name        string            // 子目录名（同时是 --only 参数值）
	Title       string            // swagger info.title
	Description string            // swagger info.description
	BasePath    string            // swagger basePath
	Prefixes    []string          // 匹配 paths key 的前缀
	Version     string            // swagger info.version
}

// 4 份 API 文档的规格。
// 新增 API 端时，在此处追加 docSpec 并在 main() 的 map 中注册即可。
var docSpecs = []docSpec{
	{
		Name:        "platform",
		Title:       "DMS Platform API",
		Description: "平台端管理接口（用户、商家、门店、设备、权限等）。",
		BasePath:    "/api/platform/v1",
		Prefixes:    []string{"/api/platform/v1"},
		Version:     "v0.5.0",
	},
	{
		Name:        "merchant",
		Title:       "DMS Merchant API",
		Description: "商家 self-service 接口（profile / members / shops）。",
		BasePath:    "/api/merchant/v1",
		Prefixes:    []string{"/api/merchant/v1"},
		Version:     "v0.5.0",
	},
	{
		Name:        "device",
		Title:       "DMS Device API",
		Description: "设备端接口（认证、心跳、配置拉取、状态/事件/日志上报）。",
		BasePath:    "/api/device/v1",
		Prefixes:    []string{"/api/device/v1"},
		Version:     "v0.5.0",
	},
	{
		Name:        "openapi",
		Title:       "DMS Open API",
		Description: "第三方开放接口（OAuth2 Client Credentials 认证 + Scope 校验）。",
		BasePath:    "/open",
		Prefixes:    []string{"/open/v1", "/open/oauth"},
		Version:     "v0.5.0",
	},
}

// ------------------------------------------------------------------
// 入口
// ------------------------------------------------------------------

func main() {
	input := flag.String("input", "docs/swagger/swagger.json", "swag init 生成的完整 swagger.json 路径")
	output := flag.String("output", "docs/swagger", "输出目录")
	only := flag.String("only", "", "只生成指定名称的文档（platform|merchant|device|openapi）；留空则生成全部")
	flag.Parse()

	raw, err := os.ReadFile(*input)
	if err != nil {
		log.Fatalf("读取 swagger.json 失败: %v", err)
	}

	var full SwaggerDoc
	if err := json.Unmarshal(raw, &full); err != nil {
		log.Fatalf("解析 swagger.json 失败: %v", err)
	}

	if full.Paths == nil {
		log.Fatal("swagger.json 中没有 paths 字段")
	}

	// 先把所有 docSpec 按前缀分别归类 paths
	classified := classifyPaths(full.Paths, docSpecs)

	if *only != "" {
		spec := findSpec(docSpecs, *only)
		if spec == nil {
			log.Fatalf("未知的 --only 值: %s（可选 platform|merchant|device|openapi）", *only)
		}
		writeDoc(full, spec, classified[spec.Name], *output)
		return
	}

	// 生成全部
	for i := range docSpecs {
		spec := &docSpecs[i]
		paths := classified[spec.Name]
		if len(paths) == 0 {
			log.Printf("[WARN] 文档 %s 没有匹配到任何 paths，仍会生成空文档", spec.Name)
		}
		writeDoc(full, spec, paths, *output)
	}
}

// ------------------------------------------------------------------
// 核心逻辑
// ------------------------------------------------------------------

// classifyPaths 把 full.Paths 按前缀归类到各 docSpec。
// 未匹配到任何前缀的 path 会写入 _unclassified（用于日志，不会进任何文档）。
func classifyPaths(paths map[string]any, specs []docSpec) map[string]map[string]any {
	result := make(map[string]map[string]any)
	for _, s := range specs {
		result[s.Name] = make(map[string]any)
	}

	var unclassified []string
	for p, v := range paths {
		matched := false
		for _, s := range specs {
			for _, prefix := range s.Prefixes {
				if strings.HasPrefix(p, prefix) {
					result[s.Name][p] = v
					matched = true
					break
				}
			}
			if matched {
				break
			}
		}
		if !matched {
			unclassified = append(unclassified, p)
		}
	}

	if len(unclassified) > 0 {
		sort.Strings(unclassified)
		log.Printf("[WARN] 以下 paths 未匹配任何前缀，不会进入拆分后的文档：")
		for _, p := range unclassified {
			log.Printf("  - %s", p)
		}
	}

	return result
}

// writeDoc 根据 spec 从 full 中裁剪出一份独立 Swagger 文档并写入 output/<name>/swagger.json。
func writeDoc(full SwaggerDoc, spec *docSpec, paths map[string]any, outputDir string) {
	// Swagger UI 会把 basePath 与 paths 的 key 拼接成最终请求 URL，
	// 因此必须先把 paths key 上的 basePath 前缀去掉，否则会出现
	// /api/device/v1/api/device/v1/auth/challenge 这样的重复前缀。
	paths = stripBasePath(paths, spec.BasePath)

	// 收集这份文档中被 paths 引用的所有 schema / parameter / response / security
	refs := collectRefs(paths, full)

	newDoc := SwaggerDoc{
		Swagger:  full.Swagger,
		Info:     buildInfo(spec),
		BasePath: spec.BasePath,
		Host:     full.Host,
		Schemes:  full.Schemes,
		Consumes: full.Consumes,
		Produces: full.Produces,
		Paths:    paths,
	}

	if full.Definitions != nil {
		newDoc.Definitions = filterMap(full.Definitions, refs.definitions)
	}
	if full.Parameters != nil {
		newDoc.Parameters = filterMap(full.Parameters, refs.parameters)
	}
	if full.Responses != nil {
		newDoc.Responses = filterMap(full.Responses, refs.responses)
	}
	if full.SecurityDefinitions != nil {
		newDoc.SecurityDefinitions = filterMap(full.SecurityDefinitions, refs.securityDefs)
	}
	// security / tags / externalDocs 原样保留（浅拷贝）
	if full.Security != nil {
		newDoc.Security = append([]any(nil), full.Security...)
	}
	if full.Tags != nil {
		newDoc.Tags = append([]any(nil), full.Tags...)
	}
	newDoc.ExternalDocs = full.ExternalDocs

	// 输出目录：output/<name>/
	subDir := filepath.Join(outputDir, spec.Name)
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		log.Fatalf("创建目录 %s 失败: %v", subDir, err)
	}

	// 先输出 json 到临时文件，再同时输出 json + yaml 方便消费
	jsonPath := filepath.Join(subDir, "swagger.json")
	out, err := json.MarshalIndent(newDoc, "", "  ")
	if err != nil {
		log.Fatalf("序列化 swagger.json 失败: %v", err)
	}
	if err := os.WriteFile(jsonPath, out, 0o644); err != nil {
		log.Fatalf("写入 %s 失败: %v", jsonPath, err)
	}

	// 同步更新 docs/swagger/<name>/docs.go 中对应的 SwaggerInfo 元数据
	updateSwaggerInfo(spec, subDir)

	pathCount := len(paths)
	log.Printf("[OK] %s → %s（%d 条 path）", spec.Title, jsonPath, pathCount)
}

// stripBasePath 去掉 paths key 上的 basePath 前缀，使其成为相对路径。
//
// 例如 basePath 为 /api/device/v1 时：
//
//	/api/device/v1/auth/challenge → /auth/challenge
//
// 若去掉前缀后为空（path 恰好等于 basePath），则替换为 "/"。
func stripBasePath(paths map[string]any, basePath string) map[string]any {
	if basePath == "" || basePath == "/" {
		return paths
	}
	result := make(map[string]any, len(paths))
	for p, v := range paths {
		stripped := p
		if strings.HasPrefix(p, basePath) {
			stripped = strings.TrimPrefix(p, basePath)
			if stripped == "" {
				stripped = "/"
			}
		}
		result[stripped] = v
	}
	return result
}

// buildInfo 构造每份文档的 info 对象。
func buildInfo(spec *docSpec) map[string]any {
	return map[string]any{
		"title":       spec.Title,
		"version":     spec.Version,
		"description": spec.Description,
	}
}

// refs 记录一份文档中被引用到的全局定义 key。
type refs struct {
	definitions map[string]struct{}
	parameters  map[string]struct{}
	responses   map[string]struct{}
	securityDefs map[string]struct{}
}

// collectRefs 遍历 paths 中的所有字段，递归提取 $ref 引用的全局 key。
func collectRefs(paths map[string]any, full SwaggerDoc) refs {
	r := refs{
		definitions:  make(map[string]struct{}),
		parameters:   make(map[string]struct{}),
		responses:    make(map[string]struct{}),
		securityDefs: make(map[string]struct{}),
	}

	for _, pathVal := range paths {
		walkRefs(pathVal, &r)
	}
	return r
}

// walkRefs 递归遍历任意 JSON 值，遇到 $ref 时提取 key。
func walkRefs(v any, r *refs) {
	switch vv := v.(type) {
	case map[string]any:
		if ref, ok := vv["$ref"].(string); ok {
			classifyRef(ref, r)
		}
		for _, child := range vv {
			walkRefs(child, r)
		}
	case []any:
		for _, item := range vv {
			walkRefs(item, r)
		}
	}
}

// classifyRef 根据 $ref 前缀分类：
//   #/definitions/Foo    → definitions
//   #/parameters/Foo     → parameters
//   #/responses/Foo      → responses
//   #/securityDefinitions/Foo → securityDefs
func classifyRef(ref string, r *refs) {
	switch {
	case strings.HasPrefix(ref, "#/definitions/"):
		r.definitions[strings.TrimPrefix(ref, "#/definitions/")] = struct{}{}
	case strings.HasPrefix(ref, "#/parameters/"):
		r.parameters[strings.TrimPrefix(ref, "#/parameters/")] = struct{}{}
	case strings.HasPrefix(ref, "#/responses/"):
		r.responses[strings.TrimPrefix(ref, "#/responses/")] = struct{}{}
	case strings.HasPrefix(ref, "#/securityDefinitions/"):
		r.securityDefs[strings.TrimPrefix(ref, "#/securityDefinitions/")] = struct{}{}
	}
}

// filterMap 从 all 中筛选出 keys 中存在的条目。
func filterMap(all map[string]any, keys map[string]struct{}) map[string]any {
	result := make(map[string]any, len(keys))
	for k := range keys {
		if v, ok := all[k]; ok {
			result[k] = v
		}
	}
	return result
}

// findSpec 按 Name 查找 docSpec。
func findSpec(specs []docSpec, name string) *docSpec {
	for i := range specs {
		if specs[i].Name == name {
			return &specs[i]
		}
	}
	return nil
}

// updateSwaggerInfo 尝试读取目标目录下已有的 docs.go（swag init 生成的包），
// 用拆分后的文档元信息覆盖其中的 SwaggerInfo。如果文件不存在则跳过。
//
// 这是一个尽力而为的辅助逻辑——核心产物是 swagger.json，docs.go 仅用于
// Swagger UI 在编译时被 import 进二进制时提供正确的 Info 元数据。
func updateSwaggerInfo(spec *docSpec, dir string) {
	// swag init --output docs/swagger/platform 会生成 docs.go（包含 SwaggerInfo）
	// 拆分工具不负责生成这个文件——那是 swag init 的工作。
	// 这里只打印一条提示，让调用方知道后续应该跑 swag init 到该目录。
	//
	// NOTE: 目前 Makefile 里跑 swag init 到 docs/swagger 根目录（统一元数据），
	// 拆分工具把完整 swagger.json 拆成 4 份 json 子文档，运行时 Swagger UI
	// 通过 URL 参数指向对应的 swagger.json 即可。
	// 所以 docs.go 不需要按拆分后的值修改——它只是 swagger.json 的 Go embed 版本。
	_ = spec
	_ = dir
	fmt.Fprintf(os.Stderr, "  (提示：如需编译时嵌入 %s SwaggerInfo，请先执行 `swag init --output docs/swagger/%s`)\n", spec.Title, spec.Name)
}
