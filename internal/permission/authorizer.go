package permission

import (
	"context"
	"errors"
	"sort"

	"gorm.io/gorm"
)

// ErrRoleNotFound 角色不存在。
var ErrRoleNotFound = errors.New("role not found")

// SysRole 对应 sys_roles（只读，固定角色由系统维护）。
type SysRole struct {
	ID          uint64 `gorm:"column:id" json:"id"`
	Code        string `gorm:"column:code" json:"code"`
	Name        string `gorm:"column:name" json:"name"`
	DomainType  string `gorm:"column:domain_type" json:"domain_type"`
	Description string `gorm:"column:description" json:"description"`
	IsSystem    int    `gorm:"column:is_system" json:"is_system"`
	Status      int    `gorm:"column:status" json:"status"`
	Sort        int    `gorm:"column:sort" json:"sort"`
}

// TableName 显式指定表名。
func (SysRole) TableName() string { return "sys_roles" }

// SysMenu 对应 sys_menus，Children 用于组装菜单树（不落库）。
type SysMenu struct {
	ID        uint64     `gorm:"column:id" json:"id"`
	ParentID  uint64     `gorm:"column:parent_id" json:"parent_id"`
	Code      string     `gorm:"column:code" json:"code"`
	Name      string     `gorm:"column:name" json:"name"`
	Path      string     `gorm:"column:path" json:"path"`
	Component string     `gorm:"column:component" json:"component"`
	Icon      string     `gorm:"column:icon" json:"icon"`
	MenuType  string     `gorm:"column:menu_type" json:"menu_type"`
	Sort      int        `gorm:"column:sort" json:"sort"`
	Children  []*SysMenu `gorm:"-" json:"children,omitempty"`
}

// TableName 显式指定表名。
func (SysMenu) TableName() string { return "sys_menus" }

// ProfileResponse 是 /auth/profile 的返回结构（见规范 6.1）。
type ProfileResponse struct {
	Profile     any        `json:"profile"`
	Role        string     `json:"role"`
	Permissions []string   `json:"permissions"`
	Menus       []*SysMenu `json:"menus"`
}

// Permissions 计算 subject 在 domain 下的权限编码集合（resource:action）。
// 角色配置了 * * 时返回 ["*"]，表示全部权限。
//
// 域隔离由 g 策略承载（p 不含 domain 列），因此先取域内角色，再按角色取 p 策略。
func (a *Authorizer) Permissions(_ context.Context, subject, domain string) ([]string, error) {
	if a == nil {
		return nil, ErrUnavailable
	}
	// 开关关闭：等价于拥有全部权限，前端据此展示全量菜单。
	if !a.checkEnabled(domain) {
		return []string{"*"}, nil
	}
	if a.e == nil {
		return nil, ErrUnavailable
	}

	roles, err := a.e.GetImplicitRolesForUser(subject, domain)
	if err != nil {
		return nil, err
	}

	rules := make([][]string, 0, len(roles))
	for _, role := range append(roles, subject) {
		policies, err := a.e.GetFilteredPolicy(0, role)
		if err != nil {
			return nil, err
		}
		rules = append(rules, policies...)
	}

	seen := make(map[string]struct{}, len(rules))
	out := make([]string, 0, len(rules))
	for _, r := range rules {
		if len(r) < 3 {
			continue
		}
		code := r[1] + ":" + r[2]
		if r[1] == "*" && r[2] == "*" {
			code = "*"
		}
		if _, ok := seen[code]; ok {
			continue
		}
		seen[code] = struct{}{}
		out = append(out, code)
	}
	sort.Strings(out)
	return out, nil
}

// Menus 返回指定端（platform / merchant）按权限过滤后的菜单树。
// 过滤规则（ANY 语义）：菜单未关联权限则始终可见；关联权限时拥有任意一个即可见。
func (a *Authorizer) Menus(ctx context.Context, domainType string, permissions []string) ([]*SysMenu, error) {
	if a == nil || a.db == nil {
		return nil, ErrUnavailable
	}

	var menus []*SysMenu
	if err := a.db.WithContext(ctx).
		Where("domain_type = ? AND status = 1 AND visible = 1", domainType).
		Order("sort, id").
		Find(&menus).Error; err != nil {
		return nil, err
	}

	type menuPermission struct {
		MenuID uint64 `gorm:"column:menu_id"`
		Code   string `gorm:"column:code"`
	}
	var links []menuPermission
	if err := a.db.WithContext(ctx).
		Table("sys_menu_permissions AS mp").
		Select("mp.menu_id AS menu_id, p.code AS code").
		Joins("JOIN sys_permissions AS p ON p.id = mp.permission_id").
		Joins("JOIN sys_menus AS m ON m.id = mp.menu_id").
		Where("m.domain_type = ? AND m.status = 1", domainType).
		Scan(&links).Error; err != nil {
		return nil, err
	}

	hasAll := false
	granted := make(map[string]struct{}, len(permissions))
	for _, p := range permissions {
		if p == "*" {
			hasAll = true
		}
		granted[p] = struct{}{}
	}

	linkCount := make(map[uint64]int, len(links))
	menuAllowed := make(map[uint64]bool, len(links))
	for _, l := range links {
		linkCount[l.MenuID]++
		if hasAll {
			menuAllowed[l.MenuID] = true
			continue
		}
		if _, ok := granted[l.Code]; ok {
			menuAllowed[l.MenuID] = true
		}
	}

	nodes := make(map[uint64]*SysMenu, len(menus))
	for _, m := range menus {
		if linkCount[m.ID] > 0 && !menuAllowed[m.ID] {
			continue
		}
		nodes[m.ID] = m
	}

	tree := make([]*SysMenu, 0, len(menus))
	for _, m := range menus {
		node, ok := nodes[m.ID]
		if !ok {
			continue
		}
		if parent, ok := nodes[m.ParentID]; ok {
			parent.Children = append(parent.Children, node)
			continue
		}
		tree = append(tree, node)
	}
	return tree, nil
}

// Roles 按端返回固定角色列表；domainType 为空时返回全部。
func (a *Authorizer) Roles(ctx context.Context, domainType string) ([]SysRole, error) {
	if a == nil || a.db == nil {
		return nil, ErrUnavailable
	}
	q := a.db.WithContext(ctx).Where("status = 1")
	if domainType != "" {
		q = q.Where("domain_type = ?", domainType)
	}
	var roles []SysRole
	if err := q.Order("domain_type, sort, id").Find(&roles).Error; err != nil {
		return nil, err
	}
	return roles, nil
}

// Role 按 ID 查询固定角色，不存在返回 ErrRoleNotFound。
func (a *Authorizer) Role(ctx context.Context, id uint64) (*SysRole, error) {
	if a == nil || a.db == nil {
		return nil, ErrUnavailable
	}
	var role SysRole
	if err := a.db.WithContext(ctx).Where("id = ?", id).Take(&role).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrRoleNotFound
		}
		return nil, err
	}
	return &role, nil
}
