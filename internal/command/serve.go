package command

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"
	"go.uber.org/zap"

	"github.com/youyun/dms-server-api/internal/bootstrap"
	"github.com/youyun/dms-server-api/internal/config"
)

// serveMode --mode flag 值，文档 §12 定义。
//
//	all      — 全部四端 API（默认）
//	backend  — Platform + Merchant
//	platform — 仅 Platform
//	merchant — 仅 Merchant
//	device   — 仅 Device
//	openapi  — 仅 Open API
var serveMode string

// newServeCmd 填充真正的 serve 子命令实现。
//
// 启动链路（经 bootstrap 集中化后）：
//  1. Load Config → 2. bootstrap.NewDependencies（Logger/DB/Redis/Server/Observability）
//     → 3. bootstrap.RegisterRoutes(deps, mode)（按 mode 选择性注册）
//     → 4. 信号监听 → 5. Serve
//
// 优雅关闭顺序（由 Dependencies.CloseAll 处理，反向依赖顺序）：
//
//	HTTP Server → Tracing → Redis → DB → Logger
func newServeCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "serve",
		Short: "Run the HTTP service",
		Long: `Start the Gin HTTP server with graceful shutdown support via SIGINT / SIGTERM.

--mode controls which API endpoints are registered (see docs/api.md §12):
  all      Run all four API endpoints (default)
  backend  Platform + Merchant
  platform Only Platform API
  merchant Only Merchant API
  device   Only Device API
  openapi  Only Open API`,
		RunE: func(_ *cobra.Command, _ []string) error {
			// 1. 加载 & 验证配置
			cfg, err := config.Load(configPath)
			if err != nil {
				return fmt.Errorf("load config: %w", err)
			}

			// 2-6. bootstrap 集中化依赖初始化（Logger/DB/Redis/Server/Observability）
			deps, err := bootstrap.NewDependencies(cfg)
			if err != nil {
				// NewDependencies 内部已处理失败关闭
				return fmt.Errorf("bootstrap dependencies: %w", err)
			}

			deps.Logger.Info("starting dms-server-api",
				zap.String("app.name", cfg.App.Name),
				zap.String("app.env", cfg.App.Env),
				zap.String("app.version", cfg.App.Version),
				zap.String("http.addr", cfg.HTTP.Addr),
				zap.String("serve.mode", serveMode),
				zap.Bool("database.enabled", cfg.Database.Enabled),
				zap.Bool("redis.enabled", cfg.Redis.Enabled),
			)

			// 7. 路由注册（按 --mode 选择性注册）
			bootstrap.RegisterRoutes(deps, serveMode)

			// 8. 创建可取消 Context + 监听 OS 信号
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			sigCh := make(chan os.Signal, 1)
			signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

			go func() {
				sig := <-sigCh
				deps.Logger.Info("received shutdown signal", zap.String("signal", sig.String()))
				cancel()
			}()

			// 9. 启动 HTTP Server（阻塞直到 ctx 取消）
			if err := deps.Server.Serve(ctx); err != nil {
				deps.Logger.Error("http server exited with error", zap.Error(err))
				// 继续关闭其他组件
			}

			// 10. 优雅关闭（Tracing → Redis → DB → Logger）
			shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), cfg.HTTP.ShutdownTimeout)
			defer shutdownCancel()
			deps.CloseAll(shutdownCtx)

			deps.Logger.Info("dms-server-api stopped cleanly")
			return nil
		},
	}
	cmd.Flags().StringVar(&serveMode, "mode", "all", "which API endpoints to serve: all|backend|platform|merchant|device|openapi")
	return cmd
}
