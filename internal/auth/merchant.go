package auth

// MerchantClaims 是商家端（merchant-api）身份 Claims。
//
// 只承载商家端必需的身份信息：
//   - 用户主体 sub
//   - 商家 ID（当前用户所属商家）
//   - ShopIDs（当前 Token 授权访问的店铺范围）
//   - 商家端权限列表
//
// 注意：不要把商家名称 / 店铺名称等展示信息放入 Token。
type MerchantClaims struct {
	BaseClaims

	MerchantID  string   `json:"merchant_id"`
	ShopIDs     []string `json:"shop_ids,omitempty"`
	Permissions []string `json:"permissions,omitempty"`
}

// 编译期断言：MerchantClaims 满足 Claims 接口。
var _ Claims = (*MerchantClaims)(nil)

func (c *MerchantClaims) base() BaseClaims    { return c.BaseClaims }
func (c *MerchantClaims) setBase(b BaseClaims) { c.BaseClaims = b }
func (c *MerchantClaims) requiredOK() error {
	if c.MerchantID == "" {
		return ErrInvalidClaims
	}
	return nil
}

// HasPermission 检查商家端主体是否拥有指定权限点。
func (c *MerchantClaims) HasPermission(permission string) bool {
	for _, p := range c.Permissions {
		if p == permission {
			return true
		}
	}
	return false
}

// HasShop 检查当前 Token 是否授权访问指定店铺。
func (c *MerchantClaims) HasShop(shopID string) bool {
	for _, s := range c.ShopIDs {
		if s == shopID {
			return true
		}
	}
	return false
}
