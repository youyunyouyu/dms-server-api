// Package auth 的 Gin Context 存取工具。
//
// 四端使用各自独立的 Context key，Handler 通过类型化 Get 方法取出本端 Claims。
// 不再让 Handler 通过 Type 字段判断身份类型。
package auth

import "github.com/gin-gonic/gin"

// 四端独立的 Context key。
const (
	platformClaimsKey = "auth_platform_claims"
	merchantClaimsKey = "auth_merchant_claims"
	deviceClaimsKey   = "auth_device_claims"
	openAPIClaimsKey  = "auth_openapi_claims"
)

// SetPlatformClaims 写入平台端 Claims（中间件调用）。
func SetPlatformClaims(c *gin.Context, cl *PlatformClaims) { c.Set(platformClaimsKey, cl) }

// SetMerchantClaims 写入商家端 Claims（中间件调用）。
func SetMerchantClaims(c *gin.Context, cl *MerchantClaims) { c.Set(merchantClaimsKey, cl) }

// SetDeviceClaims 写入设备端 Claims（中间件调用）。
func SetDeviceClaims(c *gin.Context, cl *DeviceClaims) { c.Set(deviceClaimsKey, cl) }

// SetOpenAPIClaims 写入开放平台 Claims（中间件调用）。
func SetOpenAPIClaims(c *gin.Context, cl *OpenAPIClaims) { c.Set(openAPIClaimsKey, cl) }

// GetPlatformClaims 取出平台端 Claims。ok=false 表示请求未通过平台端认证中间件。
func GetPlatformClaims(c *gin.Context) (*PlatformClaims, bool) {
	v, ok := c.Get(platformClaimsKey)
	if !ok {
		return nil, false
	}
	p, ok := v.(*PlatformClaims)
	return p, ok
}

// GetMerchantClaims 取出商家端 Claims。ok=false 表示请求未通过商家端认证中间件。
func GetMerchantClaims(c *gin.Context) (*MerchantClaims, bool) {
	v, ok := c.Get(merchantClaimsKey)
	if !ok {
		return nil, false
	}
	p, ok := v.(*MerchantClaims)
	return p, ok
}

// GetDeviceClaims 取出设备端 Claims。ok=false 表示请求未通过设备端认证中间件。
func GetDeviceClaims(c *gin.Context) (*DeviceClaims, bool) {
	v, ok := c.Get(deviceClaimsKey)
	if !ok {
		return nil, false
	}
	p, ok := v.(*DeviceClaims)
	return p, ok
}

// GetOpenAPIClaims 取出开放平台 Claims。ok=false 表示请求未通过开放平台认证中间件。
func GetOpenAPIClaims(c *gin.Context) (*OpenAPIClaims, bool) {
	v, ok := c.Get(openAPIClaimsKey)
	if !ok {
		return nil, false
	}
	p, ok := v.(*OpenAPIClaims)
	return p, ok
}
