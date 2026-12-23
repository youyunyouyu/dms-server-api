package auth

// PlatformClaims 是平台端（platform-api）身份 Claims。
//
// 只承载平台端必需的身份信息：用户主体 sub + 平台端权限列表。
// 不包含商家 / 店铺 / 设备 / 应用等其它端字段。
type PlatformClaims struct {
	BaseClaims

	Permissions []string `json:"permissions,omitempty"`
}

// 编译期断言：PlatformClaims 满足 Claims 接口。
var _ Claims = (*PlatformClaims)(nil)

func (c *PlatformClaims) base() BaseClaims           { return c.BaseClaims }
func (c *PlatformClaims) setBase(b BaseClaims)        { c.BaseClaims = b }
func (c *PlatformClaims) requiredOK() error            { return nil }

// HasPermission 检查平台端主体是否拥有指定权限点。
func (c *PlatformClaims) HasPermission(permission string) bool {
	for _, p := range c.Permissions {
		if p == permission {
			return true
		}
	}
	return false
}
