package permission

import (
	"context"
	"testing"

	"github.com/casbin/casbin/v2"
	"github.com/casbin/casbin/v2/model"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

// newTestEnforcer 用内存 Enforcer 构造 p / g 策略，不依赖数据库。
func newTestEnforcer(t *testing.T) *casbin.SyncedEnforcer {
	t.Helper()

	m, err := model.NewModelFromString(modelText)
	if err != nil {
		t.Fatalf("model: %v", err)
	}
	e, err := casbin.NewSyncedEnforcer(m)
	if err != nil {
		t.Fatalf("enforcer: %v", err)
	}

	policies := [][]string{
		{"platform_super_admin", "*", "*"},
		{"platform_operator", "device", "list"},
		{"platform_operator", "device", "detail"},
		{"merchant_owner", "*", "*"},
		{"merchant_admin", "device", "list"},
		{"merchant_admin", "device", "control"},
		{"merchant_finance", "finance", "list"},
	}
	if _, err := e.AddPolicies(policies); err != nil {
		t.Fatalf("add p policies: %v", err)
	}

	grouping := [][]string{
		{PlatformSubject(1), "platform_super_admin", PlatformDomain},
		{PlatformSubject(2), "platform_operator", PlatformDomain},
		{MerchantSubject(10), "merchant_owner", MerchantDomain(100)},
		{MerchantSubject(11), "merchant_admin", MerchantDomain(100)},
		{MerchantSubject(12), "merchant_finance", MerchantDomain(100)},
		{MerchantSubject(13), "legacy_role", MerchantDomain(100)},
	}
	if _, err := e.AddGroupingPolicies(grouping); err != nil {
		t.Fatalf("add g policies: %v", err)
	}
	return e
}

func TestEnforceRoleMatrix(t *testing.T) {
	az := &Authorizer{e: newTestEnforcer(t), opts: Options{Enabled: true, EnforcePlatform: true, EnforceMerchant: true}}
	ctx := context.Background()

	cases := []struct {
		name             string
		subject          string
		domain           string
		resource, action string
		want             bool
	}{
		{"超级管理员通配", PlatformSubject(1), PlatformDomain, "user", "delete", true},
		{"运营可看设备", PlatformSubject(2), PlatformDomain, "device", "list", true},
		{"运营不可删用户", PlatformSubject(2), PlatformDomain, "user", "delete", false},
		{"商户负责人通配", MerchantSubject(10), MerchantDomain(100), "finance", "export", true},
		{"财务可看财务", MerchantSubject(12), MerchantDomain(100), "finance", "list", true},
		{"财务不可控设备", MerchantSubject(12), MerchantDomain(100), "device", "control", false},
		{"管理员可控设备", MerchantSubject(11), MerchantDomain(100), "device", "control", true},
		{"跨域隔离-商户角色查平台域", MerchantSubject(10), PlatformDomain, "finance", "export", false},
		{"跨域隔离-平台角色查商户域", PlatformSubject(1), MerchantDomain(100), "user", "delete", false},
		{"跨商户隔离", MerchantSubject(10), MerchantDomain(200), "finance", "export", false},
		{"未命中角色一律拒绝", MerchantSubject(13), MerchantDomain(100), "device", "list", false},
		{"空 action 拒绝", PlatformSubject(1), PlatformDomain, "user", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := az.Enforce(ctx, tc.subject, tc.domain, tc.resource, tc.action)
			if err != nil {
				t.Fatalf("enforce error: %v", err)
			}
			if got != tc.want {
				t.Fatalf("enforce = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestPermissionsForSubject(t *testing.T) {
	az := &Authorizer{e: newTestEnforcer(t), opts: Options{Enabled: true, EnforcePlatform: true, EnforceMerchant: true}}
	ctx := context.Background()

	perms, err := az.Permissions(ctx, PlatformSubject(2), PlatformDomain)
	if err != nil {
		t.Fatalf("permissions: %v", err)
	}
	if len(perms) != 2 || perms[0] != "device:detail" || perms[1] != "device:list" {
		t.Fatalf("platform_operator perms = %v", perms)
	}

	perms, err = az.Permissions(ctx, MerchantSubject(10), MerchantDomain(100))
	if err != nil {
		t.Fatalf("permissions: %v", err)
	}
	if len(perms) != 1 || perms[0] != "*" {
		t.Fatalf("merchant_owner perms = %v, want [*]", perms)
	}

	perms, err = az.Permissions(ctx, MerchantSubject(13), MerchantDomain(100))
	if err != nil {
		t.Fatalf("permissions: %v", err)
	}
	if len(perms) != 0 {
		t.Fatalf("legacy role perms = %v, want empty", perms)
	}
}

func TestGroupingRule(t *testing.T) {
	rule, ok := groupingRule(userRow{ID: 7, Type: "merchant", Role: "merchant_admin", MerchantID: 9, Status: "active"})
	if !ok || rule[0] != "merchant_user:7" || rule[1] != "merchant_admin" || rule[2] != "merchant:9" {
		t.Fatalf("merchant rule = %v, ok = %v", rule, ok)
	}

	rule, ok = groupingRule(userRow{ID: 8, Type: "platform", Role: "platform_operator", Status: "active"})
	if !ok || rule[2] != PlatformDomain {
		t.Fatalf("platform rule = %v, ok = %v", rule, ok)
	}

	for _, u := range []userRow{
		{ID: 9, Type: "merchant", Role: "merchant_admin", MerchantID: 0, Status: "active"},
		{ID: 10, Type: "merchant", Role: "merchant_admin", MerchantID: 9, Status: "disabled"},
		{ID: 11, Type: "merchant", Role: "", MerchantID: 9, Status: "active"},
		{ID: 12, Type: "unknown", Role: "merchant_admin", MerchantID: 9, Status: "active"},
	} {
		if rule, ok := groupingRule(u); ok {
			t.Fatalf("user %d should be skipped, got %v", u.ID, rule)
		}
	}
}

// setupMenuDB 构造菜单相关表（列与迁移脚本保持一致）。
func setupMenuDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	ddl := []string{
		`CREATE TABLE sys_menus (id INTEGER PRIMARY KEY, parent_id INTEGER, domain_type TEXT, code TEXT, name TEXT,
			path TEXT, component TEXT, icon TEXT, menu_type TEXT, sort INTEGER, visible INTEGER, status INTEGER)`,
		`CREATE TABLE sys_permissions (id INTEGER PRIMARY KEY, code TEXT, domain_type TEXT, status INTEGER)`,
		`CREATE TABLE sys_menu_permissions (id INTEGER PRIMARY KEY, menu_id INTEGER, permission_id INTEGER)`,
	}
	for _, stmt := range ddl {
		if err := db.Exec(stmt).Error; err != nil {
			t.Fatalf("ddl: %v", err)
		}
	}

	mustExec(t, db, `INSERT INTO sys_permissions (id, code, domain_type, status) VALUES
		(1, 'merchant:list', 'platform', 1),
		(2, 'user:list', 'platform', 1),
		(3, 'device:list', 'merchant', 1)`)

	mustExec(t, db, `INSERT INTO sys_menus (id, parent_id, domain_type, code, name, path, component, icon, menu_type, sort, visible, status) VALUES
		(1, 0, 'platform', 'platform_dashboard', '工作台', '/dashboard', '', '', 'menu', 10, 1, 1),
		(2, 0, 'platform', 'platform_merchants', '商户管理', '/merchants', '', '', 'menu', 20, 1, 1),
		(3, 0, 'platform', 'platform_users', '用户管理', '/users', '', '', 'menu', 30, 1, 1),
		(4, 2, 'platform', 'platform_merchant_detail', '商户详情', '/merchants/:id', '', '', 'menu', 10, 1, 1),
		(5, 0, 'merchant', 'merchant_devices', '设备管理', '/devices', '', '', 'menu', 10, 1, 1)`)

	mustExec(t, db, `INSERT INTO sys_menu_permissions (id, menu_id, permission_id) VALUES
		(1, 2, 1), (2, 3, 2), (3, 4, 1), (4, 5, 3)`)
	return db
}

func mustExec(t *testing.T, db *gorm.DB, stmt string) {
	t.Helper()
	if err := db.Exec(stmt).Error; err != nil {
		t.Fatalf("exec: %v", err)
	}
}

func TestMenusFiltering(t *testing.T) {
	az := &Authorizer{db: setupMenuDB(t)}
	ctx := context.Background()

	// 只有 merchant:list：工作台（无关联权限）+ 商户管理 + 子菜单商户详情
	menus, err := az.Menus(ctx, "platform", []string{"merchant:list"})
	if err != nil {
		t.Fatalf("menus: %v", err)
	}
	if len(menus) != 2 || menus[0].Code != "platform_dashboard" || menus[1].Code != "platform_merchants" {
		t.Fatalf("menus = %+v", menus)
	}
	if len(menus[1].Children) != 1 || menus[1].Children[0].Code != "platform_merchant_detail" {
		t.Fatalf("children = %+v", menus[1].Children)
	}

	// 通配权限：所有平台菜单可见
	menus, err = az.Menus(ctx, "platform", []string{"*"})
	if err != nil {
		t.Fatalf("menus: %v", err)
	}
	if len(menus) != 3 {
		t.Fatalf("wildcard menus = %d, want 3", len(menus))
	}

	// 无任何权限：只剩不关联权限的工作台
	menus, err = az.Menus(ctx, "platform", nil)
	if err != nil {
		t.Fatalf("menus: %v", err)
	}
	if len(menus) != 1 || menus[0].Code != "platform_dashboard" {
		t.Fatalf("empty perms menus = %+v", menus)
	}

	// 商户端菜单与平台端隔离
	menus, err = az.Menus(ctx, "merchant", []string{"device:list"})
	if err != nil {
		t.Fatalf("menus: %v", err)
	}
	if len(menus) != 1 || menus[0].Code != "merchant_devices" {
		t.Fatalf("merchant menus = %+v", menus)
	}
}

// TestEnforceSwitches 校验三档开关：总闸关闭全部放行，分闸只放开对应端。
func TestEnforceSwitches(t *testing.T) {
	ctx := context.Background()
	e := newTestEnforcer(t)

	cases := []struct {
		name     string
		opts     Options
		subject  string
		domain   string
		resource string
		action   string
		want     bool
	}{
		{"总闸关闭-平台本无权限也放行", Options{}, PlatformSubject(2), PlatformDomain, "user", "delete", true},
		{"总闸关闭-商户本无权限也放行", Options{}, MerchantSubject(12), MerchantDomain(100), "device", "control", true},
		{"平台分闸关闭-平台放行", Options{Enabled: true, EnforceMerchant: true}, PlatformSubject(2), PlatformDomain, "user", "delete", true},
		{"平台分闸关闭-商户仍拦截", Options{Enabled: true, EnforceMerchant: true}, MerchantSubject(12), MerchantDomain(100), "device", "control", false},
		{"商户分闸关闭-商户放行", Options{Enabled: true, EnforcePlatform: true}, MerchantSubject(12), MerchantDomain(100), "device", "control", true},
		{"商户分闸关闭-平台仍拦截", Options{Enabled: true, EnforcePlatform: true}, PlatformSubject(2), PlatformDomain, "user", "delete", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			az := &Authorizer{e: e, opts: tc.opts}
			got, err := az.Enforce(ctx, tc.subject, tc.domain, tc.resource, tc.action)
			if err != nil {
				t.Fatalf("enforce error: %v", err)
			}
			if got != tc.want {
				t.Fatalf("enforce = %v, want %v", got, tc.want)
			}
		})
	}

	// 关闭时 profile 依赖的 Permissions 返回通配，菜单随之全量展示
	az := &Authorizer{e: e}
	perms, err := az.Permissions(ctx, PlatformSubject(2), PlatformDomain)
	if err != nil || len(perms) != 1 || perms[0] != "*" {
		t.Fatalf("disabled permissions = %v, err = %v, want [*]", perms, err)
	}
}

func TestNilAuthorizerDenies(t *testing.T) {
	var az *Authorizer
	if allowed, err := az.Enforce(context.Background(), PlatformSubject(1), PlatformDomain, "user", "list"); allowed || err == nil {
		t.Fatalf("nil authorizer must deny with error, got %v, %v", allowed, err)
	}
	if err := az.RebuildSubject(context.Background(), 1); err != nil {
		t.Fatalf("nil authorizer rebuild should be no-op, got %v", err)
	}
}
