// Package permission 是平台端 / 商户端共用的授权基础设施（Casbin RBAC with Domains）。
//
// 约定：
//   - 角色 → 权限：Casbin p 策略（sys_casbin_rule）。
//   - 用户 → 角色：由 wm_users.role 派生为 Casbin g 策略，启动全量同步，
//     角色变更后按 subject 重建；不允许单独手工维护 g 策略。
//   - 所有授权判断必须经过 Authorizer，业务代码不直接操作 Enforcer。
package permission

import "fmt"

// PlatformSubject 构造平台端授权主体。
func PlatformSubject(userID uint64) string {
	return fmt.Sprintf("platform_user:%d", userID)
}

// MerchantSubject 构造商户端授权主体。
func MerchantSubject(userID uint64) string {
	return fmt.Sprintf("merchant_user:%d", userID)
}
