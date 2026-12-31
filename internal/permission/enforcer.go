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

// Authorizer 统一授权入口，封装 Casbin Enforcer。
type Authorizer struct {
	db *gorm.DB
	e  *casbin.SyncedEnforcer
}

// NewAuthorizer 构造 Authorizer。db 为 nil 时返回未启用的实例（所有判定拒绝），不返回错误。
func NewAuthorizer(db *gorm.DB) (*Authorizer, error) {
	a := &Authorizer{db: db}
	if db == nil {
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
// Enforcer 未启用或判定异常时返回 (false, err)，调用方必须拒绝访问。
func (a *Authorizer) Enforce(_ context.Context, subject, domain, resource, action string) (bool, error) {
	if a == nil || a.e == nil {
		return false, ErrUnavailable
	}
	if subject == "" || domain == "" || resource == "" || action == "" {
		return false, nil
	}
	return a.e.Enforce(subject, domain, resource, action)
}
