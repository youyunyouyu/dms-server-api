package permission

import "fmt"

// PlatformDomain 平台端权限域。
const PlatformDomain = "platform"

// MerchantDomain 商户端权限域：merchant:{merchant_id}。
// 只能由认证上下文构造，不能使用请求参数。
func MerchantDomain(merchantID uint64) string {
	return fmt.Sprintf("merchant:%d", merchantID)
}
