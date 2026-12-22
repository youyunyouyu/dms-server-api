package observability

import (
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
	"go.uber.org/zap"

	// docs/swagger 是 swag 生成的包（项目根目录执行 `make swagger-all` 后生成）。
	_ "github.com/youyun/dms-server-api/docs/swagger"
)

// SwaggerDocsDir 是 Swagger 文档根目录（swag init 的输出目录 + 拆分后的子文档目录）。
const SwaggerDocsDir = "docs/swagger"

// RegisterSwaggerRoutes 在 Gin Engine 上注册完整 Swagger UI 端点。
//
// 路由：
//   - /docs          → 302 重定向到 /docs/index.html（Swagger UI 入口）
//   - /docs/index.html → Swagger UI（加载根目录 doc.json）
//   - /docs/doc.json  → Swagger JSON schema（swag init 生成的完整总览）
//
// 前置条件：必须已经在项目根目录执行过 `swag init --output docs/swagger` 生成 docs/swagger 包。
func RegisterSwaggerRoutes(engine *gin.Engine, log *zap.Logger) {
	fullURL := ginSwagger.URL("/docs/doc.json")
	engine.GET("/docs", func(c *gin.Context) {
		c.Redirect(302, "/docs/index.html")
	})
	engine.GET("/docs/*any", ginSwagger.WrapHandler(swaggerFiles.Handler, fullURL))

	if log != nil {
		log.Info("swagger route registered",
			zap.Strings("routes", []string{"/docs", "/docs/*any"}),
			zap.String("schema", "/docs/doc.json"),
		)
	}
}

// RegisterSplitSwaggerRoutes 在 Gin Engine 上额外注册 4 份拆分后的 Swagger UI。
//
// 为避免与 /docs/*any 通配路由冲突，子文档统一挂在 /docs-split/<name>/ 路径下：
//
//   - /docs-split/platform  → Swagger UI（Platform API 专用）
//   - /docs-split/merchant  → Swagger UI（Merchant API 专用）
//   - /docs-split/device    → Swagger UI（Device API 专用）
//   - /docs-split/openapi   → Swagger UI（Open API 专用）
//
// 通配 handler 内部根据路径判断：
//   - 若请求 swagger.json 则直接透传拆分后的 JSON 文件
//   - 其余请求交给 Swagger UI 静态资源处理器
//
// 前置条件：必须执行过 `make swagger-all`，让 split 工具生成
// docs/swagger/{platform,merchant,device,openapi}/swagger.json。
// 如果拆分后的文件不存在，对应那套路由不会注册。
func RegisterSplitSwaggerRoutes(engine *gin.Engine, docsDir string, log *zap.Logger) {
	subNames := []string{"platform", "merchant", "device", "openapi"}

	for _, name := range subNames {
		jsonPath := filepath.Join(docsDir, name, "swagger.json")
		absJSON, _ := filepath.Abs(jsonPath)

		prefix := "/docs-split/" + name

		// /docs-split/<name> → /docs-split/<name>/index.html
		engine.GET(prefix, func(c *gin.Context) {
			c.Redirect(302, prefix+"/index.html")
		})

		// 通配路由：内部根据路径切换 —— swagger.json 直接透传文件，其他交给 Swagger UI
		url := ginSwagger.URL(prefix + "/swagger.json")
		uiHandler := ginSwagger.WrapHandler(swaggerFiles.Handler, url)

		engine.GET(prefix+"/*any", func(c *gin.Context) {
			any := c.Param("any")
			if strings.TrimPrefix(any, "/") == "swagger.json" {
				c.File(absJSON)
				return
			}
			uiHandler(c)
		})

		if log != nil {
			log.Info("swagger split route registered",
				zap.String("name", name),
				zap.String("ui", prefix+"/index.html"),
			)
		}
	}
}
