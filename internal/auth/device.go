package auth

import (
	"encoding/json"
)

// DeviceClaims 是设备端（device-api）身份 Claims。
//
// 只承载设备端必需的身份信息：设备主体 sub + 设备 MID。
//
// 设备端不需要：Permissions / Scopes / MerchantID / ShopIDs / KeyID。
// 如后续设备认证确需额外字段，再按业务需求扩展 DeviceClaims。
type DeviceClaims struct {
	BaseClaims

	MID      string          `json:"mid"`
	Info     json.RawMessage `json:"info,omitempty"`
	Channels []string        `json:"channels,omitempty"`
	Meta     json.RawMessage `json:"meta,omitempty"`
}

// 编译期断言：DeviceClaims 满足 Claims 接口。
var _ Claims = (*DeviceClaims)(nil)

func (c *DeviceClaims) base() BaseClaims     { return c.BaseClaims }
func (c *DeviceClaims) setBase(b BaseClaims) { c.BaseClaims = b }
func (c *DeviceClaims) requiredOK() error {
	if c.MID == "" {
		return ErrInvalidClaims
	}
	return nil
}
