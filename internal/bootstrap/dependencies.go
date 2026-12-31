// Package bootstrap 负责应用启动阶段的依赖组装和路由注册。
//
// 设计要点：
//   - Dependencies 结构体聚合 DB / Redis / Logger / HTTP Server 等基础设施
//   - 所有组件通过构造函数显式注入，无全局单例、无 DI 框架
//   - 负责注册四端 API 路由 + 业务模块路由
//   - 不持有运行时状态（HTTP Server 的启动/关闭由 command 层管理）
package bootstrap

import (
	"context"

	"github.com/gin-gonic/gin"
	"go.opentelemetry.io/contrib/instrumentation/github.com/gin-gonic/gin/otelgin"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.uber.org/zap"
	"gorm.io/gorm"

	"dms-server-api/internal/accesslog"
	"dms-server-api/internal/auth"
	"dms-server-api/internal/config"
	"dms-server-api/internal/db"
	"dms-server-api/internal/http"
	"dms-server-api/internal/logger"
	"dms-server-api/internal/observability"
	"dms-server-api/internal/permission"
	goredis "dms-server-api/internal/redis"
)

// Dependencies 聚合启动阶段构造的所有基础设施组件。
// command 层通过 NewDependencies 构造，通过 CloseAll 按反向顺序关闭。
type Dependencies struct {
	Cfg         *config.Config
	Logger      *zap.Logger
	DB          *db.DB          // nil 表示 DB disabled
	Redis       *goredis.Client // nil 表示 Redis disabled
	Server      *http.Server
	TP          *sdktrace.TracerProvider // nil 表示 Tracing disabled
	JWT         *auth.Manager            // JWT 签发/验证，四端共享同一 Manager，Audience 隔离
	Permissions *permission.Authorizer   // Casbin 授权入口，DB disabled 时内部禁用（所有判定拒绝）
	AccessLog   *accesslog.Writer        // nil 表示访问日志未启用
}

// accessLogMiddleware 按端返回访问日志中间件；未启用时返回 nil（路由侧跳过挂载）。
func (d *Dependencies) accessLogMiddleware(audience string) gin.HandlerFunc {
	if d.AccessLog == nil {
		return nil
	}
	return d.AccessLog.Middleware(audience)
}

// NewDependencies 按顺序初始化所有基础设施组件。
//
// 初始化顺序：Config → Logger → DB → Redis → HTTP Server → Observability
// 如果某个组件初始化失败，前面已初始化的组件会被关闭后返回错误。
func NewDependencies(cfg *config.Config) (*Dependencies, error) {
	deps := &Dependencies{Cfg: cfg}

	// 1. Logger
	log, err := logger.New(cfg.Log)
	if err != nil {
		return nil, err
	}
	deps.Logger = log

	// 2. JWT Manager（四端共享，Audience 隔离各端）
	deps.JWT = auth.NewManager(cfg.JWT.Secret, cfg.JWT.Issuer, cfg.JWT.AccessTTL, cfg.JWT.RefreshTTL)

	// 3. DB（可选）
	if cfg.Database.Enabled {
		database, err := db.New(cfg.Database, log)
		if err != nil {
			logger.Sync(log)
			return nil, err
		}
		deps.DB = database
	}

	// 3. Redis（可选）
	if cfg.Redis.Enabled {
		redisClient, err := goredis.New(cfg.Redis)
		if err != nil {
			if deps.DB != nil {
				_ = deps.DB.Close()
			}
			logger.Sync(log)
			return nil, err
		}
		deps.Redis = redisClient
	}

	// 4. 权限引擎（Casbin）。DB disabled 或 permission.enabled=false 时内部禁用。
	permissions, errPerm := permission.NewAuthorizer(deps.GormDB(), permission.Options{
		Enabled:         cfg.Permission.Enabled,
		EnforcePlatform: cfg.Permission.EnforcePlatform,
		EnforceMerchant: cfg.Permission.EnforceMerchant,
	})
	if errPerm != nil {
		if deps.DB != nil {
			_ = deps.DB.Close()
		}
		logger.Sync(log)
		return nil, errPerm
	}
	deps.Permissions = permissions

	// 关闭权限校验等价于「登录即可访问」，必须显式告警。
	if !cfg.Permission.Enabled {
		log.Warn("casbin permission disabled: every authenticated request is allowed")
	} else if !cfg.Permission.EnforcePlatform || !cfg.Permission.EnforceMerchant {
		log.Warn("casbin permission partially disabled",
			zap.Bool("enforce_platform", cfg.Permission.EnforcePlatform),
			zap.Bool("enforce_merchant", cfg.Permission.EnforceMerchant),
		)
	}

	// g 策略由 wm_users.role 派生，启动时全量重建。
	// 失败不阻断启动（权限判定仍然 fail closed），但必须显式记录。
	if deps.DB != nil {
		if errSync := permissions.SyncFromUsers(context.Background()); errSync != nil {
			log.Error("sync casbin grouping policy failed", zap.Error(errSync))
		}
	}

	// 5. HTTP Server
	deps.Server = http.New(cfg.HTTP, log, deps.DB, deps.Redis)

	// 5.1 API 访问日志（依赖 DB；DB 未启用时降级为不采集）
	if cfg.AccessLog.Enabled {
		if deps.DB == nil {
			log.Warn("access_log enabled but database disabled, access log will not record")
		} else {
			deps.AccessLog = accesslog.NewWriter(cfg.AccessLog, accesslog.NewRepository(deps.GormDB()), log)
			deps.AccessLog.Start()
			log.Info("access log worker started",
				zap.Int("queue_size", cfg.AccessLog.QueueSize),
				zap.Int("batch_size", cfg.AccessLog.BatchSize),
			)
		}
	}

	// 6. Observability（独立开关）
	if cfg.Observability.Prometheus.Enabled {
		reg := observability.NewPrometheusRegistry()
		deps.Server.Engine().Use(observability.MetricsMiddleware(reg))
		observability.RegisterMetricsRoutes(deps.Server.Engine(), reg)
	}
	if cfg.Observability.Tracing.Enabled {
		tp, errTP := observability.NewTracerProvider(cfg.Observability.Tracing)
		if errTP != nil {
			log.Warn("tracing init failed", zap.Error(errTP))
		} else {
			observability.SetGlobalTracerProvider(tp)
			deps.Server.Engine().Use(otelgin.Middleware(cfg.Observability.Tracing.ServiceName))
			deps.TP = tp
		}
	}

	return deps, nil
}

// CloseAll 按依赖反向顺序关闭所有组件。
// 不返回 error：关闭失败只记日志。
func (d *Dependencies) CloseAll(ctx context.Context) {
	// 访问日志先排空队列，再关闭 DB（否则残留日志无处可写）
	if d.AccessLog != nil {
		d.AccessLog.Close(ctx)
		d.Logger.Info("access log worker stopped")
	}
	if d.TP != nil {
		if err := observability.Shutdown(ctx, d.TP); err != nil {
			d.Logger.Warn("shutdown tracer provider", zap.Error(err))
		} else {
			d.Logger.Info("tracer provider shut down")
		}
	}
	if d.Redis != nil {
		if err := d.Redis.Close(); err != nil {
			d.Logger.Warn("close redis", zap.Error(err))
		} else {
			d.Logger.Info("redis closed")
		}
	}
	if d.DB != nil {
		if err := d.DB.Close(); err != nil {
			d.Logger.Warn("close db", zap.Error(err))
		} else {
			d.Logger.Info("db closed")
		}
	}
	logger.Sync(d.Logger)
}

// GormDB 从 deps.DB 中提取 *gorm.DB，nil 安全。
// 业务模块注册时需要用这个。
func (d *Dependencies) GormDB() *gorm.DB {
	if d.DB == nil {
		return nil
	}
	return d.DB.DB
}
