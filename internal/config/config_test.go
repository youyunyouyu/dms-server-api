package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func tempConfigFile(t *testing.T, content string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write temp config: %v", err)
	}
	return path
}

func TestLoadFromFile(t *testing.T) {
	path := tempConfigFile(t, `
app:
  name: test-app
  env: staging
  version: v0.9.0
http:
  addr: ":9999"
  shutdown_timeout: "5s"
log:
  mode: prod
  level: warn
`)

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if cfg.App.Name != "test-app" {
		t.Errorf("App.Name = %q, want 'test-app'", cfg.App.Name)
	}
	if cfg.App.Env != "staging" {
		t.Errorf("App.Env = %q, want 'staging'", cfg.App.Env)
	}
	if cfg.App.Version != "v0.9.0" {
		t.Errorf("App.Version = %q, want 'v0.9.0'", cfg.App.Version)
	}
	if cfg.HTTP.Addr != ":9999" {
		t.Errorf("HTTP.Addr = %q, want ':9999'", cfg.HTTP.Addr)
	}
	if cfg.Log.Mode != "prod" {
		t.Errorf("Log.Mode = %q, want 'prod'", cfg.Log.Mode)
	}
	if cfg.Log.Level != "warn" {
		t.Errorf("Log.Level = %q, want 'warn'", cfg.Log.Level)
	}
	if cfg.HTTP.ShutdownTimeout.String() != "5s" {
		t.Errorf("HTTP.ShutdownTimeout = %v, want 5s", cfg.HTTP.ShutdownTimeout)
	}
}

func TestLoadDefaults(t *testing.T) {
	path := tempConfigFile(t, `
http:
  addr: ":1234"
`)

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if cfg.App.Name != "dms-server-api" {
		t.Errorf("default App.Name = %q", cfg.App.Name)
	}
	if cfg.Log.Mode != "dev" {
		t.Errorf("default Log.Mode = %q", cfg.Log.Mode)
	}
	if cfg.Log.Level != "info" {
		t.Errorf("default Log.Level = %q", cfg.Log.Level)
	}
	if len(cfg.HTTP.CORSAllowOrigins) == 0 || cfg.HTTP.CORSAllowOrigins[0] != "*" {
		t.Errorf("default CORSAllowOrigins = %v, want ['*']", cfg.HTTP.CORSAllowOrigins)
	}
}

func TestLoadAccessLogDefaults(t *testing.T) {
	path := tempConfigFile(t, `
http:
  addr: ":1234"
`)

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if !cfg.AccessLog.Enabled {
		t.Error("default access_log.enabled should be true")
	}
	if cfg.AccessLog.QueueSize != 10000 || cfg.AccessLog.BatchSize != 100 {
		t.Errorf("unexpected queue/batch default: %+v", cfg.AccessLog)
	}
	if cfg.AccessLog.FlushInterval.String() != "1s" {
		t.Errorf("FlushInterval = %v, want 1s", cfg.AccessLog.FlushInterval)
	}
	if cfg.AccessLog.MaxRequestBodySize != 65536 || cfg.AccessLog.MaxResponseBodySize != 65536 {
		t.Errorf("unexpected body size default: %+v", cfg.AccessLog)
	}
	if cfg.AccessLog.ShutdownTimeout.String() != "10s" {
		t.Errorf("ShutdownTimeout = %v, want 10s", cfg.AccessLog.ShutdownTimeout)
	}
}

func TestValidateAccessLogInvalid(t *testing.T) {
	path := tempConfigFile(t, `
http:
  addr: ":1234"
access_log:
  enabled: true
  batch_size: 0
`)

	if _, err := Load(path); err == nil {
		t.Fatal("expected validation error for zero batch_size")
	}
}

func TestLoadEnvOverride(t *testing.T) {
	// 设置环境变量，让它覆盖 yaml 中的值
	t.Setenv("APP_HTTP_ADDR", ":9090")
	t.Setenv("APP_LOG_LEVEL", "debug")

	path := tempConfigFile(t, `
http:
  addr: ":8080"
log:
  level: info
`)

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if cfg.HTTP.Addr != ":9090" {
		t.Errorf("HTTP.Addr after env override = %q, want ':9090'", cfg.HTTP.Addr)
	}
	if cfg.Log.Level != "debug" {
		t.Errorf("Log.Level after env override = %q, want 'debug'", cfg.Log.Level)
	}
}

func TestValidateMissingAddr(t *testing.T) {
	path := tempConfigFile(t, `
http:
  addr: ""
`)
	_, err := Load(path)
	if err == nil {
		t.Fatal("expected error when http.addr is empty")
	}
	if !strings.Contains(err.Error(), "http.addr") {
		t.Errorf("error %q should mention 'http.addr'", err.Error())
	}
}

func TestValidateInvalidLogMode(t *testing.T) {
	path := tempConfigFile(t, `
http:
  addr: ":8080"
log:
  mode: "unknown"
`)
	_, err := Load(path)
	if err == nil {
		t.Fatal("expected error for invalid log.mode")
	}
	if !strings.Contains(err.Error(), "log.mode") {
		t.Errorf("error %q should mention 'log.mode'", err.Error())
	}
}

func TestValidateInvalidLogLevel(t *testing.T) {
	path := tempConfigFile(t, `
http:
  addr: ":8080"
log:
  level: "verbose"
`)
	_, err := Load(path)
	if err == nil {
		t.Fatal("expected error for invalid log.level")
	}
	if !strings.Contains(err.Error(), "log.level") {
		t.Errorf("error %q should mention 'log.level'", err.Error())
	}
}

func TestLoadFileNotFound(t *testing.T) {
	// 配置文件不存在时，只要 Validate 能通过（有默认值），Load 不应报错
	// 这里只设置一个环境变量来覆盖必填字段
	t.Setenv("APP_HTTP_ADDR", ":7070")

	_, err := Load(filepath.Join(t.TempDir(), "nonexistent.yaml"))
	if err != nil {
		t.Fatalf("Load with nonexistent file but env override should succeed, got: %v", err)
	}
}
