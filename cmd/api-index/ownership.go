package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// httpRouteMethods 是 gin 用于注册路由的方法名（大写后用于比较）。
var httpRouteMethods = map[string]bool{
	"GET":     true,
	"POST":    true,
	"PUT":     true,
	"DELETE":  true,
	"PATCH":   true,
	"HEAD":    true,
	"OPTIONS": true,
}

// routeSite 描述某个 routes.go 中的一次真实路由注册。
type routeSite struct {
	Method  string // HTTP Method（大写）
	RelPath string // 注册时写的相对路径（未拼接 group 前缀）
	Dir     string // 注册所在业务模块目录（相对模块根）
	File    string // 注册所在文件（相对模块根）
	Line    int    // 行号
	Recv    string // Handler 接收者类型（普通函数为空）
	Handler string // Handler 方法名 / 函数名
	Problem string // 非空表示匿名函数或无法静态解析，禁止静默忽略
}

func (s routeSite) pos() string { return fmt.Sprintf("%s:%d", s.File, s.Line) }

// unmountedModule 描述一个「有 routes.go 但未被版本入口挂载」的业务模块。
type unmountedModule struct {
	Dir  string
	Note string
}

// ownershipReport 汇总路由归属检查中需要写入索引文档的信息。
type ownershipReport struct {
	Unmounted []unmountedModule
}

// ===== 源码扫描 =====

// scanRouteSites 扫描 api/**/routes.go，解析出全部路由注册点。
//
// 只做 AST 解析（go/parser），不做正则匹配：路由注册语句的形式固定为
// `<group>.<METHOD>(<path>, <handler>)`，Handler 通过「同目录构造函数的返回类型」
// 静态解析到具体方法声明，因此不会把注释 / 字符串里的内容误判为路由。
func scanRouteSites(root string) ([]routeSite, error) {
	var sites []routeSite

	walkErr := filepath.WalkDir(root, func(p string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if p == root {
				return nil
			}
			name := entry.Name()
			if strings.HasPrefix(name, ".") || name == "vendor" || name == "node_modules" ||
				name == "testdata" || strings.HasPrefix(name, "tmp_") {
				return fs.SkipDir
			}
			return nil
		}
		if entry.Name() != "routes.go" {
			return nil
		}

		relDir, relErr := filepath.Rel(root, filepath.Dir(p))
		if relErr != nil {
			return relErr
		}
		relDir = filepath.ToSlash(relDir)
		// 只关心 api/ 下的路由注册文件（internal/http 等基础设施不是业务模块）
		if relDir != "api" && !strings.HasPrefix(relDir, "api/") {
			return nil
		}

		fileSites, scanErr := scanRouteFile(root, p, relDir)
		if scanErr != nil {
			return scanErr
		}
		sites = append(sites, fileSites...)
		return nil
	})
	if walkErr != nil {
		return nil, walkErr
	}

	sort.Slice(sites, func(i, j int) bool {
		if sites[i].File != sites[j].File {
			return sites[i].File < sites[j].File
		}
		return sites[i].Line < sites[j].Line
	})
	return sites, nil
}

// scanRouteFile 解析单个 routes.go，返回其中的路由注册点。
func scanRouteFile(root, filePath, relDir string) ([]routeSite, error) {
	relFile, err := filepath.Rel(root, filePath)
	if err != nil {
		return nil, err
	}
	relFile = filepath.ToSlash(relFile)

	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, filePath, nil, 0)
	if err != nil {
		return nil, fmt.Errorf("解析路由文件 %s 失败: %w", relFile, err)
	}

	idx, err := buildPkgIndex(filepath.Dir(filePath), relDir)
	if err != nil {
		return nil, err
	}

	var sites []routeSite
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		vars := make(map[string]string)
		scanStmts(fn.Body.List, vars, idx, func(call *ast.CallExpr) {
			if site, isRoute := newRouteSite(call, fset, idx, vars, relDir, relFile); isRoute {
				sites = append(sites, site)
			}
		})
	}
	return sites, nil
}

// scanStmts 按源码顺序遍历语句，维护「变量 → Handler 类型」映射后再识别注册调用。
func scanStmts(stmts []ast.Stmt, vars map[string]string, idx *pkgIndex, emit func(*ast.CallExpr)) {
	for _, stmt := range stmts {
		scanStmt(stmt, vars, idx, emit)
	}
}

func scanStmt(stmt ast.Stmt, vars map[string]string, idx *pkgIndex, emit func(*ast.CallExpr)) {
	switch s := stmt.(type) {
	case *ast.AssignStmt:
		for i, lhs := range s.Lhs {
			if i >= len(s.Rhs) {
				break
			}
			ident, ok := lhs.(*ast.Ident)
			if !ok {
				continue
			}
			if typ := resolveCtor(s.Rhs[i], idx); typ != "" {
				vars[ident.Name] = typ
			}
		}
	case *ast.ExprStmt:
		if call, ok := s.X.(*ast.CallExpr); ok {
			emit(call)
		}
	case *ast.BlockStmt:
		scanStmts(s.List, vars, idx, emit)
	case *ast.IfStmt:
		scanStmts(s.Body.List, vars, idx, emit)
		if s.Else != nil {
			scanStmt(s.Else, vars, idx, emit)
		}
	case *ast.ForStmt:
		scanStmts(s.Body.List, vars, idx, emit)
	case *ast.RangeStmt:
		scanStmts(s.Body.List, vars, idx, emit)
	case *ast.LabeledStmt:
		scanStmt(s.Stmt, vars, idx, emit)
	}
}

// resolveCtor 解析 `h := New(...)` 这类构造函数调用的返回类型。
func resolveCtor(expr ast.Expr, idx *pkgIndex) string {
	call, ok := expr.(*ast.CallExpr)
	if !ok {
		return ""
	}
	ident, ok := call.Fun.(*ast.Ident)
	if !ok {
		return ""
	}
	return idx.ctors[ident.Name]
}

// newRouteSite 判断一次调用是否为路由注册，并解析其 Handler 归属。
func newRouteSite(
	call *ast.CallExpr,
	fset *token.FileSet,
	idx *pkgIndex,
	vars map[string]string,
	dir, file string,
) (routeSite, bool) {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return routeSite{}, false
	}
	method := strings.ToUpper(sel.Sel.Name)
	if !httpRouteMethods[method] {
		return routeSite{}, false
	}

	site := routeSite{Method: method, Dir: dir, File: file, Line: fset.Position(call.Pos()).Line}

	if len(call.Args) < 2 {
		site.Problem = "路由注册参数不足（需要 path + handler）"
		return site, true
	}

	if lit, ok := call.Args[0].(*ast.BasicLit); ok && lit.Kind == token.STRING {
		if v, unquoteErr := strconv.Unquote(lit.Value); unquoteErr == nil {
			site.RelPath = v
		}
	} else {
		site.Problem = "路由路径不是字符串字面量，无法静态校验"
	}

	// gin 路由签名为 (path[, middleware...], handler)，Handler 永远是最后一个实参，
	// 允许在 handler 前插入权限等中间件。
	site.Recv, site.Handler, site.Problem = resolveHandler(call.Args[len(call.Args)-1], idx, vars, site.Problem)
	return site, true
}

// resolveHandler 把注册时传入的 Handler 表达式解析为「接收者类型 + 方法名」。
func resolveHandler(expr ast.Expr, idx *pkgIndex, vars map[string]string, problem string) (string, string, string) {
	switch h := expr.(type) {
	case *ast.FuncLit:
		return "", "", "使用匿名函数注册路由（禁止：无法确定 Handler 归属业务模块）"

	case *ast.SelectorExpr:
		name := h.Sel.Name
		ident, ok := h.X.(*ast.Ident)
		if !ok {
			return "", name, "Handler 接收者不是局部变量，无法静态解析归属模块"
		}
		recvType := vars[ident.Name]
		if recvType == "" {
			return "", name, fmt.Sprintf(
				"Handler 接收者 %q 不是本文件内由构造函数创建的 Handler，疑似跨模块 / 跨包注册", ident.Name)
		}
		if _, found := idx.methods[recvType][name]; !found {
			return recvType, name, fmt.Sprintf(
				"在目录 %s 中找不到 Handler 方法声明 func (%s) %s", idx.dir, recvType, name)
		}
		return recvType, name, problem

	case *ast.Ident:
		if _, found := idx.funcs[h.Name]; !found {
			return "", h.Name, fmt.Sprintf("在目录 %s 中找不到函数声明 %s", idx.dir, h.Name)
		}
		return "", h.Name, problem

	default:
		return "", "", "Handler 表达式无法识别（既不是方法值也不是函数引用）"
	}
}

// ===== 包内声明索引 =====

// pkgIndex 是某个业务模块目录内的声明索引。
type pkgIndex struct {
	dir     string
	ctors   map[string]string            // 构造函数名 → 返回类型名
	methods map[string]map[string]string // 接收者类型 → 方法名 → 声明文件
	funcs   map[string]string            // 包级函数名 → 声明文件
}

// buildPkgIndex 解析目录内全部非测试 .go 文件，建立声明索引。
func buildPkgIndex(dirAbs, relDir string) (*pkgIndex, error) {
	idx := &pkgIndex{
		dir:     relDir,
		ctors:   make(map[string]string),
		methods: make(map[string]map[string]string),
		funcs:   make(map[string]string),
	}

	entries, err := os.ReadDir(dirAbs)
	if err != nil {
		return nil, fmt.Errorf("读取目录 %s 失败: %w", dirAbs, err)
	}

	fset := token.NewFileSet()
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, parseErr := parser.ParseFile(fset, filepath.Join(dirAbs, name), nil, 0)
		if parseErr != nil {
			return nil, fmt.Errorf("解析源文件 %s/%s 失败: %w", relDir, name, parseErr)
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Name == nil {
				continue
			}
			if fn.Recv != nil && len(fn.Recv.List) > 0 {
				recv := receiverTypeName(fn.Recv.List[0].Type)
				if recv == "" {
					continue
				}
				if idx.methods[recv] == nil {
					idx.methods[recv] = make(map[string]string)
				}
				idx.methods[recv][fn.Name.Name] = name
				continue
			}
			idx.funcs[fn.Name.Name] = name
			if resultType := singleResultTypeName(fn.Type); resultType != "" {
				idx.ctors[fn.Name.Name] = resultType
			}
		}
	}
	return idx, nil
}

// receiverTypeName 取接收者类型名，去掉指针 / 泛型 / 括号。
func receiverTypeName(expr ast.Expr) string {
	switch t := expr.(type) {
	case *ast.StarExpr:
		return receiverTypeName(t.X)
	case *ast.ParenExpr:
		return receiverTypeName(t.X)
	case *ast.IndexExpr:
		return receiverTypeName(t.X)
	case *ast.Ident:
		return t.Name
	default:
		return ""
	}
}

// singleResultTypeName 返回只有一个返回值的函数的返回类型名。
func singleResultTypeName(ft *ast.FuncType) string {
	if ft.Results == nil || len(ft.Results.List) != 1 {
		return ""
	}
	if len(ft.Results.List[0].Names) > 1 {
		return ""
	}
	return receiverTypeName(ft.Results.List[0].Type)
}

// ===== URL → 业务目录映射 =====

// expectedBusinessDir 按 CODE 规范从 URL 推导业务目录。
//
//	/api/{端}/{版本}/{业务资源}/...  → api/{端}/{版本}/{业务资源}
//	/open/v1/{业务资源}/...          → api/openapi/v1/{业务资源}
//	/open/oauth/token                → api/openapi/v1/oauth（OAuth2 端点不带版本号，唯一显式例外）
func expectedBusinessDir(urlPath string) (string, bool) {
	parts := strings.Split(strings.Trim(urlPath, "/"), "/")
	if len(parts) == 0 {
		return "", false
	}

	switch parts[0] {
	case "api":
		if len(parts) >= 4 && isKnownEnd(parts[1]) && parts[2] == "v1" {
			return path.Join("api", parts[1], parts[2], parts[3]), true
		}
	case "open":
		if len(parts) >= 3 && parts[1] == "v1" {
			return path.Join("api/openapi/v1", parts[2]), true
		}
		if len(parts) >= 2 && parts[1] == "oauth" {
			return "api/openapi/v1/oauth", true
		}
	}
	return "", false
}

func isKnownEnd(end string) bool {
	switch end {
	case endPlatform, endMerchant, endDevice, endCallback:
		return true
	default:
		return false
	}
}

// ===== 已挂载模块 =====

// mountedModules 解析 api/*/v1/routes.go，找出被版本入口调用了 RegisterRoutes 的业务模块目录。
//
// 版本入口是唯一的模块组装点，因此「未被调用」= 模块未挂载，
// 其路由不会出现在 gin.Engine.Routes() 中，必须显式列入索引的未挂载清单。
func mountedModules(root, modulePath string) (map[string]bool, error) {
	mounted := make(map[string]bool)

	versionFiles, err := filepath.Glob(filepath.Join(root, "api", "*", "v1", "routes.go"))
	if err != nil {
		return nil, err
	}

	apiPrefix := modulePath + "/api/"
	for _, versionFile := range versionFiles {
		fset := token.NewFileSet()
		file, parseErr := parser.ParseFile(fset, versionFile, nil, 0)
		if parseErr != nil {
			return nil, fmt.Errorf("解析版本入口 %s 失败: %w", versionFile, parseErr)
		}

		imports := make(map[string]string)
		for _, spec := range file.Imports {
			importPath, unquoteErr := strconv.Unquote(spec.Path.Value)
			if unquoteErr != nil || !strings.HasPrefix(importPath, apiPrefix) {
				continue
			}
			rel := strings.TrimPrefix(importPath, modulePath+"/")
			pkgName := packageNameOfDir(filepath.Join(root, filepath.FromSlash(rel)))
			if spec.Name != nil {
				pkgName = spec.Name.Name
			}
			if pkgName != "" {
				imports[pkgName] = rel
			}
		}

		ast.Inspect(file, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "RegisterRoutes" {
				return true
			}
			ident, ok := sel.X.(*ast.Ident)
			if !ok {
				return true
			}
			if dir, found := imports[ident.Name]; found {
				mounted[dir] = true
			}
			return true
		})
	}
	return mounted, nil
}

// packageNameOfDir 读取目录内任意一个非测试 .go 文件的 package 声明。
func packageNameOfDir(dirAbs string) string {
	entries, err := os.ReadDir(dirAbs)
	if err != nil {
		return ""
	}
	fset := token.NewFileSet()
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, parseErr := parser.ParseFile(fset, filepath.Join(dirAbs, name), nil, parser.PackageClauseOnly)
		if parseErr != nil {
			continue
		}
		return file.Name.Name
	}
	return ""
}

// ===== 业务目录枚举 =====

// businessDirs 返回 api/{端}/{版本}/{业务资源} 形式的全部业务目录（相对模块根）。
func businessDirs(root string) ([]string, error) {
	apiRoot := filepath.Join(root, "api")
	seen := make(map[string]bool)

	err := filepath.WalkDir(apiRoot, func(p string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
			return nil
		}
		relDir, relErr := filepath.Rel(root, filepath.Dir(p))
		if relErr != nil {
			return relErr
		}
		relDir = filepath.ToSlash(relDir)
		parts := strings.Split(relDir, "/")
		if len(parts) == 4 && parts[0] == "api" && parts[2] == "v1" {
			seen[relDir] = true
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	dirs := make([]string, 0, len(seen))
	for dir := range seen {
		dirs = append(dirs, dir)
	}
	sort.Strings(dirs)
	return dirs, nil
}

// ===== 归属校验 =====

// validateOwnership 校验「URL → 业务目录 → routes.go → Handler」的一致关系。
//
// 返回的问题列表非空即代表检查失败；未挂载模块单独记录，不允许静默忽略。
func validateOwnership(root string, endpoints []Endpoint, sites []routeSite, mounted map[string]bool, dirs []string) (ownershipReport, []string) {
	var issues []string
	used := make([]bool, len(sites))
	report := ownershipReport{}

	// 1. 逐条真实路由：URL 推导目录 vs Handler 声明目录 vs 注册点所在目录
	for i := range endpoints {
		ep := &endpoints[i]

		expected, ok := expectedBusinessDir(ep.Path)
		if !ok {
			if ep.End != endInfra {
				issues = append(issues, fmt.Sprintf(
					"%s %s：URL 不符合 /api/{端}/{版本}/{业务资源} 或 /open/v1/{业务资源} 规范，无法推导业务目录",
					ep.Method, ep.Path))
			}
			continue
		}
		ep.ExpectedDir = expected

		if !ep.Resolved {
			issues = append(issues, fmt.Sprintf(
				"%s %s：Handler 无法在源码中定位（运行时符号 %s），预期目录 %s",
				ep.Method, ep.Path, ep.HandlerSymbol, expected))
			continue
		}
		if ep.HandlerDir != expected {
			issues = append(issues, fmt.Sprintf(
				"%s %s：Handler 声明在 %s（目录 %s），与 URL 对应的业务目录 %s 不一致",
				ep.Method, ep.Path, ep.HandlerFile, ep.HandlerDir, expected))
		}

		var sameDir, otherDir []int
		for j, s := range sites {
			if s.Method != ep.Method || s.Handler != ep.HandlerName || s.Recv != ep.HandlerRecv {
				continue
			}
			if s.Dir == ep.HandlerDir {
				sameDir = append(sameDir, j)
			} else {
				otherDir = append(otherDir, j)
			}
		}

		switch {
		case len(sameDir) == 0 && len(otherDir) > 0:
			locations := make([]string, 0, len(otherDir))
			for _, j := range otherDir {
				locations = append(locations, sites[j].pos())
				used[j] = true
			}
			issues = append(issues, fmt.Sprintf(
				"%s %s：Handler %s 声明在 %s，却由 %s 注册（跨模块注册）",
				ep.Method, ep.Path, ep.HandlerMethod, ep.HandlerDir, strings.Join(locations, ", ")))
		case len(sameDir) == 0:
			issues = append(issues, fmt.Sprintf(
				"%s %s：在 %s 的 routes.go 中找不到注册 Handler %s 的代码",
				ep.Method, ep.Path, ep.HandlerDir, ep.HandlerMethod))
		case len(sameDir) > 1:
			locations := make([]string, 0, len(sameDir))
			for _, j := range sameDir {
				locations = append(locations, sites[j].pos())
				used[j] = true
			}
			issues = append(issues, fmt.Sprintf(
				"%s %s：被重复注册（%s），一个 Handler 方法只能在一个业务模块中注册一次",
				ep.Method, ep.Path, strings.Join(locations, ", ")))
		default:
			chosen := sameDir[0]
			used[chosen] = true
			ep.RouteFile = sites[chosen].File
			if sites[chosen].Problem != "" {
				issues = append(issues, fmt.Sprintf("%s %s：%s（%s）",
					ep.Method, ep.Path, sites[chosen].Problem, sites[chosen].pos()))
			}
		}
	}

	// 2. 未被 engine 路由匹配的注册点：已挂载模块内出现即为异常
	for j, s := range sites {
		if used[j] {
			continue
		}
		if s.Problem != "" {
			issues = append(issues, fmt.Sprintf("%s：%s", s.pos(), s.Problem))
			continue
		}
		if mounted[s.Dir] {
			issues = append(issues, fmt.Sprintf(
				"%s：%s 中注册了 %s %s，但该路由未出现在 gin.Engine.Routes()（注册未生效或被覆盖）",
				s.pos(), s.Dir, s.Method, s.RelPath))
		}
	}

	// 3. 目录规范：业务目录必须同时拥有 routes.go 与 handler.go
	for _, dir := range dirs {
		for _, required := range []string{"routes.go", "handler.go"} {
			target := filepath.Join(root, filepath.FromSlash(dir), required)
			if _, statErr := os.Stat(target); statErr != nil {
				issues = append(issues, fmt.Sprintf("%s：业务目录缺少 %s", dir, required))
			}
		}
	}

	// 4. 未挂载模块：显式列出，不进索引，也不当作可忽略的错误
	for _, dir := range dirs {
		if mounted[dir] {
			continue
		}
		report.Unmounted = append(report.Unmounted, unmountedModule{
			Dir:  dir,
			Note: "未在 api/{端}/v1/routes.go 中调用 RegisterRoutes，路由未挂载",
		})
	}

	return report, issues
}

// ===== 对外检查入口 =====

// checkOwnership 执行完整的路由归属检查，返回索引需要的报告与问题列表。
func checkOwnership(root, modulePath string, endpoints []Endpoint) (ownershipReport, []string, error) {
	sites, err := scanRouteSites(root)
	if err != nil {
		return ownershipReport{}, nil, err
	}
	mounted, err := mountedModules(root, modulePath)
	if err != nil {
		return ownershipReport{}, nil, err
	}
	dirs, err := businessDirs(root)
	if err != nil {
		return ownershipReport{}, nil, err
	}
	report, issues := validateOwnership(root, endpoints, sites, mounted, dirs)
	return report, issues, nil
}
