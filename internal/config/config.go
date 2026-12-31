// Package config 负责配置结构体定义、Viper 加载与配置验证。
//
// 设计要点：
//  1. Viper 只在启动阶段被调用一次，Load 返回已解析完毕的不可变 Config 结构体。
//  2. 业务层（handler / service / repository）通过构造函数接收 Config 的具体值，
//     不依赖 Viper 也不感知配置文件路径。
//  3. 配置验证通过 Validate() 集中执行，不在业务层散落 if err != nil 分支。
package config

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/spf13/viper"
)

// Config 聚合所有运行时配置。
// 该结构体在 Load 返回后视为不可变。
type Config struct {
	// 应用级元信息
	App AppOptions `mapstructure:"app"`

	// HTTP 服务配置
	HTTP HTTPOptions `mapstructure:"http"`

	// 日志配置
	Log LogOptions `mapstructure:"log"`

	// 数据库配置（Phase 2 新增）
	Database DatabaseOptions `mapstructure:"database"`

	// Redis 配置（Phase 2 新增）
	Redis RedisOptions `mapstructure:"redis"`

	// JWT 配置（Phase 3 新增）
	JWT JWTOptions `mapstructure:"jwt"`

	// 权限校验开关（Casbin）
	Permission PermissionOptions `mapstructure:"permission"`

	// 设备认证配置（设备身份注册与认证系统新增）
	DeviceAuth DeviceAuthOptions `mapstructure:"device_auth"`

	// 第三方设备接入配置（彩云卷）
	Integration IntegrationOptions `mapstructure:"integration"`

	// API 访问日志配置
	AccessLog AccessLogOptions `mapstructure:"access_log"`

	// Observability 配置（Phase 5 新增）
	Observability ObservabilityConfig `mapstructure:"observability"`
}

// AppOptions 应用级元信息。
type AppOptions struct {
	Name    string `mapstructure:"name"`
	Env     string `mapstructure:"env"`
	Version string `mapstructure:"version"`
}

// HTTPOptions HTTP 服务配置。
type HTTPOptions struct {
	Addr            string        `mapstructure:"addr"`
	ReadTimeout     time.Duration `mapstructure:"read_timeout"`
	WriteTimeout    time.Duration `mapstructure:"write_timeout"`
	IdleTimeout     time.Duration `mapstructure:"idle_timeout"`
	ShutdownTimeout time.Duration `mapstructure:"shutdown_timeout"`
	// CORS 相关，默认允许所有（开发阶段）
	CORSAllowOrigins []string `mapstructure:"cors_allow_origins"`
	CORSAllowMethods []string `mapstructure:"cors_allow_methods"`
	CORSAllowHeaders []string `mapstructure:"cors_allow_headers"`
}

// LogOptions 日志配置。
type LogOptions struct {
	// Mode: "dev" (Console Encoding) 或 "prod" (JSON Encoding)
	Mode  string `mapstructure:"mode"`
	Level string `mapstructure:"level"`
	// Addr 非空时启用 Syslog（暂不实现，Phase 1 仅控制台输出）
	Addr string `mapstructure:"addr"`
}

// DatabaseOptions GORM MySQL 连接配置（Phase 2 新增）。
//
// Enabled=false 时，serve 子命令跳过 DB 初始化，不阻塞启动，
// 也不参与优雅关闭。这是 Redis / DB 共用的可关闭模式。
type DatabaseOptions struct {
	// Enabled 控制是否启用 DB。默认 false（向后兼容 Phase 1）。
	Enabled bool `mapstructure:"enabled"`

	// DSN MySQL 连接串，格式示例：
	//   user:pass@tcp(127.0.0.1:3306)/dbname?charset=utf8mb4&parseTime=True&loc=Local
	// Enabled=true 时必填。
	DSN string `mapstructure:"dsn"`

	// DriverName 驱动名称，默认 "mysql"。
	DriverName string `mapstructure:"driver_name"`

	// 连接池配置，仅 Enabled=true 时生效。
	MaxOpenConns    int           `mapstructure:"max_open_conns"`
	MaxIdleConns    int           `mapstructure:"max_idle_conns"`
	ConnMaxLifetime time.Duration `mapstructure:"conn_max_lifetime"`
	ConnMaxIdleTime time.Duration `mapstructure:"conn_max_idle_time"`

	// AutoMigrate 是否在启动时自动执行 GORM AutoMigrate。
	// 默认 false（Phase 2 用 golang-migrate 做显式迁移）。
	AutoMigrate bool `mapstructure:"auto_migrate"`
}

// RedisOptions go-redis 客户端配置（Phase 2 新增）。
//
// Enabled=false 时，serve 子命令跳过 Redis 初始化，不阻塞启动，
// 也不参与优雅关闭。可关闭性是 Redis / DB 的核心约束。
type RedisOptions struct {
	// Enabled 控制是否启用 Redis。默认 false（向后兼容 Phase 1）。
	Enabled bool `mapstructure:"enabled"`

	// Addr Redis 地址，格式 host:port。Enabled=true 时必填。
	Addr string `mapstructure:"addr"`

	// Password 密码。无密码时为空字符串。
	Password string `mapstructure:"password"`

	// DB Redis 数据库编号，默认 0。
	DB int `mapstructure:"db"`
}

// JWTOptions JWT 认证配置（Phase 3 新增）。
type JWTOptions struct {
	// Secret 签名密钥。生产环境必须改，默认值仅用于开发。
	Secret string `mapstructure:"secret"`
	// Issuer 签发者标识，写入 JWT iss claim。
	Issuer string `mapstructure:"issuer"`
	// AccessTTL Access Token 有效期，默认 2h。
	AccessTTL time.Duration `mapstructure:"access_ttl"`
	// RefreshTTL Refresh Token 有效期，默认 7d。
	RefreshTTL time.Duration `mapstructure:"refresh_ttl"`
}

// PermissionOptions 权限校验开关。
//
// 三档独立：Enabled 是总闸，关闭后不再初始化 Casbin（不读写 sys_casbin_rule），
// 所有权限判定直接放行；两个分闸只关闭对应端的策略校验。
//
// 安全约束：关闭任一项都会让「已登录」等价于「有权限」，仅允许在开发/联调环境使用。
type PermissionOptions struct {
	// Enabled 是否启用 Casbin 授权。false 时 Enforce 一律放行、Permissions 返回 ["*"]。
	Enabled bool `mapstructure:"enabled"`
	// EnforcePlatform 平台域（domain=platform）是否校验 p 策略。
	EnforcePlatform bool `mapstructure:"enforce_platform"`
	// EnforceMerchant 商户域（domain=merchant:{id}）是否校验 p 策略。
	EnforceMerchant bool `mapstructure:"enforce_merchant"`
}

// DeviceAuthOptions 设备身份认证配置。
//
// ChallengeTTL 是 Redis 中一次性 nonce 的有效期；
// TokenTTL 是设备专用 JWT 的有效期（独立于 jwt.access_ttl）。
type DeviceAuthOptions struct {
	// ChallengeTTL Challenge 有效期，默认 60s。
	ChallengeTTL time.Duration `mapstructure:"challenge_ttl"`
	// TokenTTL 设备 Token 有效期，默认 1h。
	TokenTTL time.Duration `mapstructure:"token_ttl"`
}

// IntegrationOptions 第三方设备接入配置。
//
// SecretKey 用于 AppSecret 的 AES-256-GCM 加密（派生 32 字节密钥），
// 生产环境必须替换默认开发值。
type IntegrationOptions struct {
	SecretKey  string            `mapstructure:"secret_key"`
	Caiyunjuan CaiyunjuanOptions `mapstructure:"caiyunjuan"`
}

// CaiyunjuanOptions 彩云卷厂商配置。
type CaiyunjuanOptions struct {
	// BaseURL 厂商 Open API 地址，例如 https://open-api.example.com
	BaseURL string `mapstructure:"base_url"`
	// CallbackURL 出货回调配到厂商的地址，必须公网可达
	CallbackURL string `mapstructure:"callback_url"`
	// Timeout 单次 HTTP 调用超时
	Timeout time.Duration `mapstructure:"timeout"`
	// SyncEnabled 是否启动后台同步调度
	SyncEnabled bool `mapstructure:"sync_enabled"`
}

// AccessLogOptions API 访问日志配置。
//
// Enabled=true 且 database.enabled=true 时才会真正采集并落库；
// DB 未启用时降级为不采集（不影响请求）。
type AccessLogOptions struct {
	// Enabled 是否启用访问日志采集与写入。
	Enabled bool `mapstructure:"enabled"`
	// QueueSize 有界内存队列容量，满时丢弃新日志且不阻塞请求。
	QueueSize int `mapstructure:"queue_size"`
	// BatchSize 单次批量 INSERT 的最大条数。
	BatchSize int `mapstructure:"batch_size"`
	// FlushInterval 未凑满 BatchSize 时的最长等待时间。
	FlushInterval time.Duration `mapstructure:"flush_interval"`
	// MaxRequestBodySize 单条日志请求体最大采集字节数，超出截断。
	MaxRequestBodySize int `mapstructure:"max_request_body_size"`
	// MaxResponseBodySize 单条日志响应体最大采集字节数，超出截断。
	MaxResponseBodySize int `mapstructure:"max_response_body_size"`
	// ShutdownTimeout 关闭时排空队列的最长等待时间。
	ShutdownTimeout time.Duration `mapstructure:"shutdown_timeout"`
}

// ObservabilityConfig 可观测性配置（Phase 5 新增）。
// 三组件（Prometheus / Swagger / Tracing）独立开关，互不依赖。
// Enabled=false 时完全跳过初始化，不增加启动耗时。
type ObservabilityConfig struct {
	Prometheus PrometheusConfig `mapstructure:"prometheus"`
	Swagger    SwaggerConfig    `mapstructure:"swagger"`
	Tracing    TracingConfig    `mapstructure:"tracing"`
}

// PrometheusConfig Prometheus metrics endpoint 配置。
type PrometheusConfig struct {
	// Enabled 控制是否启用 /metrics endpoint + HTTP 请求自动埋点。
	// Worker/Consumer 没有 HTTP Server，不暴露 Prometheus endpoint。
	Enabled bool `mapstructure:"enabled"`
}

// SwaggerConfig Swagger 文档配置。
type SwaggerConfig struct {
	// Enabled 控制是否启用 /docs endpoint + Swagger UI。
	Enabled bool `mapstructure:"enabled"`
	// Title Swagger 文档标题。
	Title string `mapstructure:"title"`
	// Description Swagger 文档描述。
	Description string `mapstructure:"description"`
	// Version Swagger 文档版本。
	Version string `mapstructure:"version"`
}

// TracingConfig OpenTelemetry tracing 配置。
type TracingConfig struct {
	// Enabled 控制是否启用 OpenTelemetry tracing。
	Enabled bool `mapstructure:"enabled"`
	// ServiceName 服务名，用于 tracer provider 标识。
	ServiceName string `mapstructure:"service_name"`
	// Exporter 导出方式：本轮只实现 "stdout"。
	Exporter string `mapstructure:"exporter"`
}

// Load 从指定路径加载 YAML 配置，并用环境变量 APP_* 覆盖。
// path 为空字符串时默认读取 "config.yaml"。
//
// 返回值 Config 是已解析完毕的值对象，调用方可直接通过构造函数注入给各子系统。
func Load(path string) (*Config, error) {
	if path == "" {
		path = "config.yaml"
	}

	v := viper.New()
	v.SetConfigFile(path)
	v.SetConfigType("yaml")

	// 环境变量覆盖：全部转为大写、下划线分隔，前缀 APP_
	v.SetEnvPrefix("APP")
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_", "-", "_"))
	v.AutomaticEnv()

	if err := v.ReadInConfig(); err != nil {
		// 配置文件缺失时允许使用默认值 + 环境变量完全覆盖；
		// 但如果既无文件又无环境变量，Validate 会报错。
		// viper v1.21 在文件不存在时返回 *fs.PathError，
		// 不再返回 ConfigFileNotFoundError，使用 os.IsNotExist 判断。
		if !os.IsNotExist(err) {
			return nil, fmt.Errorf("read config file %q: %w", path, err)
		}
	}

	// 设定默认值（文件 / 环境变量未覆盖时生效）
	setDefaults(v)

	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return nil, fmt.Errorf("unmarshal config: %w", err)
	}

	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("validate config: %w", err)
	}

	return &cfg, nil
}

// setDefaults 为可选字段提供合理默认值。
func setDefaults(v *viper.Viper) {
	v.SetDefault("app.name", "dms-server-api")
	v.SetDefault("app.env", "dev")
	v.SetDefault("app.version", "dev")

	v.SetDefault("http.addr", ":8080")
	v.SetDefault("http.read_timeout", "5s")
	v.SetDefault("http.write_timeout", "10s")
	v.SetDefault("http.idle_timeout", "60s")
	v.SetDefault("http.shutdown_timeout", "10s")
	v.SetDefault("http.cors_allow_origins", []string{"*"})
	v.SetDefault("http.cors_allow_methods", []string{"GET", "POST", "PUT", "DELETE", "OPTIONS", "PATCH"})
	v.SetDefault("http.cors_allow_headers", []string{"Origin", "Content-Type", "Accept", "Authorization", "X-Request-ID"})

	v.SetDefault("log.mode", "dev")
	v.SetDefault("log.level", "info")

	// Phase 2: DB 默认关闭（向后兼容 Phase 1）
	v.SetDefault("database.enabled", false)
	v.SetDefault("database.driver_name", "mysql")
	v.SetDefault("database.max_open_conns", 100)
	v.SetDefault("database.max_idle_conns", 10)
	v.SetDefault("database.conn_max_lifetime", "1h")
	v.SetDefault("database.conn_max_idle_time", "10m")
	v.SetDefault("database.auto_migrate", false)

	// Phase 2: Redis 默认关闭（向后兼容 Phase 1）
	v.SetDefault("redis.enabled", false)
	v.SetDefault("redis.db", 0)

	// Phase 3: JWT 默认开发值
	v.SetDefault("jwt.secret", "dev-secret-change-me-in-production")
	v.SetDefault("jwt.issuer", "dms-server-api")
	v.SetDefault("jwt.access_ttl", "2h")
	v.SetDefault("jwt.refresh_ttl", "168h") // 7d

	// 权限校验默认全部开启（与开关引入前行为一致）
	v.SetDefault("permission.enabled", true)
	v.SetDefault("permission.enforce_platform", true)
	v.SetDefault("permission.enforce_merchant", true)

	// 设备身份认证默认值
	v.SetDefault("device_auth.challenge_ttl", "60s")
	v.SetDefault("device_auth.token_ttl", "1h")

	// 第三方设备接入默认值（开发值，生产必须覆盖 secret_key / base_url / callback_url）
	v.SetDefault("integration.secret_key", "dev-integration-secret-change-me")
	v.SetDefault("integration.caiyunjuan.base_url", "https://open-api.example.com")
	v.SetDefault("integration.caiyunjuan.callback_url", "")
	v.SetDefault("integration.caiyunjuan.timeout", "10s")
	v.SetDefault("integration.caiyunjuan.sync_enabled", true)

	// API 访问日志默认值
	v.SetDefault("access_log.enabled", true)
	v.SetDefault("access_log.queue_size", 10000)
	v.SetDefault("access_log.batch_size", 100)
	v.SetDefault("access_log.flush_interval", "1s")
	v.SetDefault("access_log.max_request_body_size", 65536)
	v.SetDefault("access_log.max_response_body_size", 65536)
	v.SetDefault("access_log.shutdown_timeout", "10s")

	// Phase 5: Observability 三组件默认全部关闭
	v.SetDefault("observability.prometheus.enabled", false)
	v.SetDefault("observability.swagger.enabled", false)
	v.SetDefault("observability.swagger.title", "dms-server-api API")
	v.SetDefault("observability.swagger.description", "Modular Monolith scaffold")
	v.SetDefault("observability.swagger.version", "v0.5.0")
	v.SetDefault("observability.tracing.enabled", false)
	v.SetDefault("observability.tracing.service_name", "dms-server-api")
	v.SetDefault("observability.tracing.exporter", "stdout")
}

// Validate 对必填字段进行集中校验。
// 校验失败返回带字段名的错误，便于 serve 子命令打印给用户。
func (c *Config) Validate() error {
	if c.HTTP.Addr == "" {
		return fmt.Errorf("http.addr is required")
	}
	if c.Log.Mode != "dev" && c.Log.Mode != "prod" {
		return fmt.Errorf("log.mode must be 'dev' or 'prod', got %q", c.Log.Mode)
	}
	if _, err := parseLogLevel(c.Log.Level); err != nil {
		return fmt.Errorf("log.level: %w", err)
	}

	// Phase 2: 仅在 Enabled=true 时校验 DB / Redis 必填字段
	if c.Database.Enabled {
		if c.Database.DSN == "" {
			return fmt.Errorf("database.dsn is required when database.enabled=true")
		}
	}
	if c.Redis.Enabled {
		if c.Redis.Addr == "" {
			return fmt.Errorf("redis.addr is required when redis.enabled=true")
		}
	}

	// 设备认证 TTL 必须为正数，避免签发立即过期的 Token 或永久 Challenge
	if c.DeviceAuth.ChallengeTTL <= 0 {
		return fmt.Errorf("device_auth.challenge_ttl must be positive")
	}
	if c.DeviceAuth.TokenTTL <= 0 {
		return fmt.Errorf("device_auth.token_ttl must be positive")
	}

	// 第三方接入：启用同步时必须有厂商地址；密钥不能为空（AppSecret 加密依赖）
	if c.Integration.Caiyunjuan.SyncEnabled && c.Integration.Caiyunjuan.BaseURL == "" {
		return fmt.Errorf("integration.caiyunjuan.base_url is required when sync_enabled=true")
	}
	if c.Integration.SecretKey == "" {
		return fmt.Errorf("integration.secret_key is required")
	}
	if c.Integration.Caiyunjuan.Timeout <= 0 {
		return fmt.Errorf("integration.caiyunjuan.timeout must be positive")
	}

	if c.AccessLog.Enabled {
		if c.AccessLog.QueueSize <= 0 {
			return fmt.Errorf("access_log.queue_size must be positive")
		}
		if c.AccessLog.BatchSize <= 0 {
			return fmt.Errorf("access_log.batch_size must be positive")
		}
		if c.AccessLog.FlushInterval <= 0 {
			return fmt.Errorf("access_log.flush_interval must be positive")
		}
		if c.AccessLog.MaxRequestBodySize <= 0 || c.AccessLog.MaxResponseBodySize <= 0 {
			return fmt.Errorf("access_log.max_request_body_size / max_response_body_size must be positive")
		}
		if c.AccessLog.ShutdownTimeout <= 0 {
			return fmt.Errorf("access_log.shutdown_timeout must be positive")
		}
	}
	return nil
}

// parseLogLevel 将字符串转为 zapcore.Level（Logger 初始化时使用）。
// 此处仅做合法性检查，不依赖 zap 包，避免 config 与 logger 双向耦合。
func parseLogLevel(level string) (any, error) {
	switch strings.ToLower(level) {
	case "debug", "info", "warn", "warning", "error", "dpanic", "panic", "fatal":
		return nil, nil
	default:
		return nil, fmt.Errorf("invalid log level %q", level)
	}
}
