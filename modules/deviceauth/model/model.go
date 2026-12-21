// Package model 定义 deviceauth 模块的 DTO。
package model

// DeviceLoginRequest 设备登录请求。
//
// 设备端用 mid + device_password_hash 认证。
// mid 是设备出厂唯一标识（wm_device.mid）。
// device_password_hash 是设备凭证，出厂时写入设备，不传输明文。
type DeviceLoginRequest struct {
	MID        string `json:"mid" binding:"required"`
	Password   string `json:"password" binding:"required"` // 当前 scaffold 用 password，正式替换为 device_password_hash
	ClientVersion string `json:"client_version"`
}

// DeviceRefreshRequest 设备刷新 Token。
type DeviceRefreshRequest struct {
	RefreshToken string `json:"refresh_token" binding:"required"`
}
