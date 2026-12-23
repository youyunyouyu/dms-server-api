// Command api-index 自动生成接口索引文档 docs/api/endpoint-index.md。
//
// 事实来源：api/{端}/{版本}/{业务模块}/routes.go 中的 Gin 路由注册代码。
// 工具在进程内执行与生产一致的路由注册，读取 gin.Engine.Routes() 得到
// HTTP Method 与完整 URL，再用 Go AST 把 Handler 运行时符号定位到源码
// 文件与函数名，因此不会出现手工维护的第二份路由清单。
//
// 用法：
//
//	go run ./cmd/api-index                 # 生成 / 更新索引
//	go run ./cmd/api-index -check          # 只校验索引是否与代码一致（CI 使用）
//	go run ./cmd/api-index -out <path>     # 指定输出路径
package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"
)

func main() {
	out := flag.String("out", filepath.ToSlash(filepath.Join("docs", "api", "endpoint-index.md")), "索引输出路径（相对模块根目录）")
	check := flag.Bool("check", false, "只校验索引是否与代码一致，不一致时以非 0 退出")
	flag.Parse()

	if err := run(*out, *check); err != nil {
		fmt.Fprintln(os.Stderr, "api-index:", err)
		os.Exit(1)
	}
}

// run 生成（或校验）接口索引。
func run(out string, check bool) error {
	root, modulePath, err := moduleInfo()
	if err != nil {
		return err
	}

	endpoints, err := collectEndpoints(root, modulePath)
	if err != nil {
		return err
	}
	doc := renderMarkdown(endpoints)

	target := out
	if !filepath.IsAbs(target) {
		target = filepath.Join(root, target)
	}

	if check {
		old, err := os.ReadFile(target)
		if err != nil {
			return fmt.Errorf("读取索引失败（请先执行 make api-index）: %w", err)
		}
		if !bytes.Equal(old, []byte(doc)) {
			return fmt.Errorf("接口索引已过期：%s 与当前路由注册不一致，请执行 make api-index 后提交", filepath.ToSlash(out))
		}
	} else {
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return fmt.Errorf("创建输出目录失败: %w", err)
		}
		if err := os.WriteFile(target, []byte(doc), 0o644); err != nil {
			return fmt.Errorf("写入索引失败: %w", err)
		}
		fmt.Printf("已生成 %s（%d 条接口）\n", filepath.ToSlash(out), len(endpoints))
	}

	return unresolvedError(endpoints)
}

// unresolvedError 保证「无法定位 Handler」的路由不会被静默遗漏：
// 索引中会标记，同时以非 0 退出让 CI 失败。
func unresolvedError(endpoints []Endpoint) error {
	var missing []string
	for _, ep := range endpoints {
		if !ep.Resolved {
			missing = append(missing, ep.Method+" "+ep.Path+" ← "+ep.HandlerSymbol)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	msg := "以下路由的 Handler 无法在源码中定位（禁止静默遗漏，请检查路由注册代码）："
	for _, m := range missing {
		msg += "\n  - " + m
	}
	return fmt.Errorf("%s", msg)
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
