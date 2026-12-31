package permission

import (
	"context"
	_ "embed"
	"errors"
	"fmt"

	"github.com/casbin/casbin/v2"
	"github.com/casbin/casbin/v2/model"
	gormadapter "github.com/casbin/gorm-adapter/v3"
	"gorm.io/gorm"
)

// casbinTableName Casbin 策略表名（不使用 gorm-adapter 默认的 casbin_rule）。
const casbinTableName = "sys_casbin_rule"

//go:embed model.conf
var modelText string

// ErrUnavailable Authorizer 未启用（DB 关闭或初始化失败）。调用方必须按拒绝处理。
var ErrUnavailable = errors.New("permission enforcer unavailable")

// Options 权限校验开关（由配置注入，零值表示全部关闭）。
type Options struct {
	// Enabled 总闸：false 时不初始化 Casbin，Enforce 一律放行。
	Enabled bool
	// EnforcePlatform 平台域（domain=platform）是否校验 p 策略。
	EnforcePlatform bool
	// EnforceMerchant 商户域（domain=merchant:{id}）是否校验 p 策略。
	EnforceMerchant bool
}

// Authorizer 统一授权入口，封装 Casbin Enforcer。
type Authorizer struct {
	db   *gorm.DB
	e    *casbin.SyncedEnforcer
	opts Options
}

// NewAuthorizer 构造 Authorizer。db 为 nil 或 opts.Enabled=false 时返回未启用 Casbin
// 的实例（仍保留 db 供 Roles/Role 使用），不返回错误。
func NewAuthorizer(db *gorm.DB, opts Options) (*Authorizer, error) {
	a := &Authorizer{db: db, opts: opts}
	if db == nil || !opts.Enabled {
		return a, nil
	}

	m, err := model.NewModelFromString(modelText)
	if err != nil {
		return nil, fmt.Errorf("load casbin model: %w", err)
	}

	// 表结构由 golang-migrate 创建，关闭 adapter 的自动建表。
	session := db.Session(&gorm.Session{})
	gormadapter.TurnOffAutoMigrate(session)
	adapter, err := gormadapter.NewAdapterByDBWithCustomTable(session, nil, casbinTableName)
	if err != nil {
		return nil, fmt.Errorf("init casbin adapter: %w", err)
	}

	e, err := casbin.NewSyncedEnforcer(m, adapter)
	if err != nil {
		return nil, fmt.Errorf("init casbin enforcer: %w", err)
	}
	a.e = e
	return a, nil
}

// Enforce 判断 subject 在 domain 下是否拥有 resource:action 权限。
//
// 开关关闭（总闸或对应端分闸）时直接放行；否则 Enforcer 未启用或判定异常时返回
// (false, err)，调用方必须拒绝访问（fail closed）。
func (a *Authorizer) Enforce(_ context.Context, subject, domain, resource, action string) (bool, error) {
	if a == nil {
		return false, ErrUnavailable
	}
	if !a.checkEnabled(domain) {
		return true, nil
	}
	if a.e == nil {
		return false, ErrUnavailable
	}
	if subject == "" || domain == "" || resource == "" || action == "" {
		return false, nil
	}
	return a.e.Enforce(subject, domain, resource, action)
}

// checkEnabled 按 domain 判定该端是否需要走 Casbin 校验。
func (a *Authorizer) checkEnabled(domain string) bool {
	if !a.opts.Enabled {
		return false
	}
	if domain == PlatformDomain {
		return a.opts.EnforcePlatform
	}
	return a.opts.EnforceMerchant
}
