package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"io/fs"
	"path/filepath"
	"strings"
)

// declInfo 描述源码中一个函数 / 方法声明的定位信息。
type declInfo struct {
	file   string // 相对模块根目录的文件路径（/ 分隔）
	dir    string // 相对模块根目录的目录路径（/ 分隔），模块根为 "."
	recv   string // 接收者类型名（如 Handler）；普通函数为空
	name   string // 函数名 / 方法名
	module string // 业务模块名（声明所在目录的最后一段）
}

// loadDecls 解析模块内全部非测试 .go 文件，返回「运行时符号 → 声明定位」索引。
//
// 符号格式与 gin.RouteInfo.Handler 一致（方法值结尾的 -fm 在调用方去掉）：
//   - 方法：dms-server-api/api/platform/v1/user.(*Handler).List
//   - 函数：dms-server-api/internal/http.someFunc
//
// 这是 AST 解析（go/parser），只做声明查找，不对路由注册代码做任何文本/正则猜测。
func loadDecls(root, modulePath string) (map[string]declInfo, error) {
	decls := make(map[string]declInfo)
	fset := token.NewFileSet()

	walkErr := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if path == root {
				return nil
			}
			name := entry.Name()
			// 跳过隐藏目录、依赖缓存与临时目录，避免解析无关源码。
			if strings.HasPrefix(name, ".") || name == "vendor" || name == "node_modules" ||
				name == "testdata" || strings.HasPrefix(name, "tmp_") {
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}

		relDir, relErr := filepath.Rel(root, filepath.Dir(path))
		if relErr != nil {
			return relErr
		}
		relFile := filepath.ToSlash(filepath.Join(relDir, filepath.Base(path)))

		pkgPath := modulePath
		module := filepath.Base(modulePath)
		if relDir != "." {
			pkgPath = modulePath + "/" + filepath.ToSlash(relDir)
			module = filepath.Base(relDir)
		}

		file, parseErr := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if parseErr != nil {
			return fmt.Errorf("解析源文件 %s 失败: %w", relFile, parseErr)
		}

		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Name == nil {
				continue
			}
			info := declInfo{
				file:   relFile,
				dir:    filepath.ToSlash(relDir),
				name:   fn.Name.Name,
				module: module,
			}
			symbol := pkgPath + "." + fn.Name.Name
			if fn.Recv != nil && len(fn.Recv.List) > 0 {
				recvType := types.ExprString(fn.Recv.List[0].Type) // "*Handler" / "Handler"
				info.recv = strings.TrimPrefix(recvType, "*")
				if strings.HasPrefix(recvType, "*") {
					symbol = pkgPath + ".(" + recvType + ")." + fn.Name.Name
				} else {
					symbol = pkgPath + "." + recvType + "." + fn.Name.Name
				}
			}
			decls[symbol] = info
		}
		return nil
	})
	if walkErr != nil {
		return nil, walkErr
	}
	return decls, nil
}
