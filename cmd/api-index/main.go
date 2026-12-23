// Command api-index 自动生成接口索引文档 docs/api/endpoint-index.md，
// 并校验 HTTP 路由的归属关系（URL → routes.go → handler.go）。
//
// 事实来源：api/{端}/{版本}/{业务资源}/routes.go 中的 Gin 路由注册代码。
// 工具在进程内执行与生产一致的路由注册，读取 gin.Engine.Routes() 得到
// HTTP Method 与完整 URL，再用 Go AST 把 Handler 运行时符号定位到源码
// 文件与函数名、把路由注册点定位到具体 routes.go，因此不会出现手工维护的
// 第二份路由清单。
//
// 检查项（-check，供 make api-check / CI 使用）：
//   - 路由完整性：routes.go 中注册的路由必须真实出现在 gin.Engine.Routes()
//   - URL 与目录归属：Handler 必须声明在 URL 对应的业务目录
//   - 跨模块注册：路由只能由所属业务模块的 routes.go 注册
//   - 匿名函数 / 无法解析的 Handler：直接报错，不静默忽略
//   - Operation ID 唯一性
//   - 接口索引一致性：docs/api/endpoint-index.md 与代码一致
//
// 用法：
//
//	go run ./cmd/api-index                 # 生成 / 更新索引
//	go run ./cmd/api-index -check          # 只校验（CI 使用）
//	go run ./cmd/api-index -out <path>     # 指定输出路径
package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	out := flag.String("out", filepath.ToSlash(filepath.Join("docs", "api", "endpoint-index.md")), "索引输出路径（相对模块根目录）")
	check := flag.Bool("check", false, "只校验索引与路由归属是否与代码一致，不一致时以非 0 退出")
	flag.Parse()

	if err := run(*out, *check); err != nil {
		fmt.Fprintln(os.Stderr, "api-index:", err)
		os.Exit(1)
	}
}

// run 生成（或校验）接口索引，并执行路由归属检查。
func run(out string, check bool) error {
	root, modulePath, err := moduleInfo()
	if err != nil {
		return err
	}

	endpoints, err := collectEndpoints(root, modulePath)
	if err != nil {
		return err
	}

	report, issues, err := checkOwnership(root, modulePath, endpoints)
	if err != nil {
		return err
	}
	if len(issues) > 0 {
		return fmt.Errorf("路由归属检查失败（%d 项）：\n  - %s", len(issues), strings.Join(issues, "\n  - "))
	}

	doc := renderMarkdown(endpoints, report)

	target := out
	if !filepath.IsAbs(target) {
		target = filepath.Join(root, target)
	}

	if check {
		old, readErr := os.ReadFile(target)
		if readErr != nil {
			return fmt.Errorf("读取索引失败（请先执行 make api-index）: %w", readErr)
		}
		if !bytes.Equal(old, []byte(doc)) {
			return fmt.Errorf("接口索引已过期：%s 与当前路由注册不一致，请执行 make api-index 后提交", filepath.ToSlash(out))
		}
	} else {
		if mkErr := os.MkdirAll(filepath.Dir(target), 0o755); mkErr != nil {
			return fmt.Errorf("创建输出目录失败: %w", mkErr)
		}
		if writeErr := os.WriteFile(target, []byte(doc), 0o644); writeErr != nil {
			return fmt.Errorf("写入索引失败: %w", writeErr)
		}
		fmt.Printf("已生成 %s（%d 条接口，%d 个未挂载模块）\n", filepath.ToSlash(out), len(endpoints), len(report.Unmounted))
	}

	return nil
}

// moduleInfo 从当前工作目录向上查找 go.mod，返回模块根目录与模块路径。
func moduleInfo() (root, modulePath string, err error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", "", fmt.Errorf("获取工作目录失败: %w", err)
	}
	for {
		gomod := filepath.Join(dir, "go.mod")
		if _, statErr := os.Stat(gomod); statErr == nil {
			mp, readErr := readModulePath(gomod)
			if readErr != nil {
				return "", "", readErr
			}
			return dir, mp, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", "", fmt.Errorf("未找到 go.mod（应在模块内执行）")
		}
		dir = parent
	}
}

// readModulePath 读取 go.mod 中的 module 声明。
func readModulePath(gomod string) (string, error) {
	data, err := os.ReadFile(gomod)
	if err != nil {
		return "", fmt.Errorf("读取 go.mod 失败: %w", err)
	}
	for _, line := range bytes.Split(data, []byte("\n")) {
		fields := bytes.Fields(line)
		if len(fields) >= 2 && string(fields[0]) == "module" {
			return string(fields[1]), nil
		}
	}
	return "", fmt.Errorf("go.mod 中未找到 module 声明")
}
