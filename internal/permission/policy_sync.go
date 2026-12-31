package permission

import (
	"context"
	"errors"

	"gorm.io/gorm"
)

// userRow 是 wm_users 中参与授权的字段（只读）。
type userRow struct {
	ID         uint64 `gorm:"column:id"`
	Type       string `gorm:"column:type"`
	Role       string `gorm:"column:role"`
	MerchantID uint64 `gorm:"column:merchant_id"`
	Status     string `gorm:"column:status"`
}

// TableName 显式指定表名。
func (userRow) TableName() string { return "wm_users" }

// SyncFromUsers 按 wm_users 全量重建 Casbin g 策略（启动时调用）。
//
// g 策略是 wm_users.role 的派生副本：先清空进程内全部 g 策略（同步删除库中行），
// 再按当前用户数据重建。多实例同步（Redis Pub/Sub）作为后续扩展点在此接入。
func (a *Authorizer) SyncFromUsers(ctx context.Context) error {
	// 总闸关闭时不维护 g 策略，避免往 sys_casbin_rule 写入不会被使用的派生数据。
	if a == nil || !a.opts.Enabled {
		return nil
	}
	if a.e == nil || a.db == nil {
		return ErrUnavailable
	}

	var users []userRow
	if err := a.db.WithContext(ctx).
		Select("id, type, role, merchant_id, status").
		Where("deleted_at = 0").
		Find(&users).Error; err != nil {
		return err
	}

	old, err := a.e.GetGroupingPolicy()
	if err != nil {
		return err
	}
	if len(old) > 0 {
		if _, err := a.e.RemoveGroupingPolicies(old); err != nil {
			return err
		}
	}

	rules := make([][]string, 0, len(users))
	for _, u := range users {
		if rule, ok := groupingRule(u); ok {
			rules = append(rules, rule)
		}
	}
	if len(rules) == 0 {
		return nil
	}
	_, err = a.e.AddGroupingPolicies(rules)
	return err
}

// RebuildSubject 按用户当前角色重建其 g 策略。
// 用户被删除、停用或未绑定商户时清空原有策略（即无任何权限）。
func (a *Authorizer) RebuildSubject(ctx context.Context, userID uint64) error {
	if a == nil {
		return nil // 未注入（单测 / DB disabled）：无需同步
	}
	if !a.opts.Enabled {
		return nil // 授权已关闭：不维护 g 策略
	}
	if a.e == nil || a.db == nil {
		return ErrUnavailable
	}
	if err := a.clearSubject(userID); err != nil {
		return err
	}

	var u userRow
	err := a.db.WithContext(ctx).
		Select("id, type, role, merchant_id, status").
		Where("id = ? AND deleted_at = 0", userID).
		Take(&u).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		return err
	}

	rule, ok := groupingRule(u)
	if !ok {
		return nil
	}
	_, err = a.e.AddGroupingPolicy(rule)
	return err
}

// clearSubject 清空用户在两端的 g 策略（用户只可能属于其中一端）。
func (a *Authorizer) clearSubject(userID uint64) error {
	for _, subject := range []string{PlatformSubject(userID), MerchantSubject(userID)} {
		if _, err := a.e.RemoveFilteredGroupingPolicy(0, subject); err != nil {
			return err
		}
	}
	return nil
}

// groupingRule 把用户行转换为 g 策略：g, subject, role, domain。
// role 未命中 sys_roles.code 时仍然写入，但因没有对应 p 策略而自然无权限。
func groupingRule(u userRow) ([]string, bool) {
	if u.Status != "active" || u.Role == "" {
		return nil, false
	}
	switch u.Type {
	case "platform":
		return []string{PlatformSubject(u.ID), u.Role, PlatformDomain}, true
	case "merchant":
		if u.MerchantID == 0 {
			return nil, false
		}
		return []string{MerchantSubject(u.ID), u.Role, MerchantDomain(u.MerchantID)}, true
	default:
		return nil, false
	}
}
