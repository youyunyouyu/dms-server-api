// Package service 封装 deviceauth 模块业务逻辑。
//
// 设计要点（对齐文档 §7.4 兼容性要求）：
//   - 设备使用独立身份体系（Principal.Type = "device"）
//   - Token Audience = "device-api"，与 platform/merchant 完全隔离
//   - 验密码时用 wm_device.device_password_hash 字段
//   - 登录成功后把 device_id / shop_id / client_version 写入 Principal
package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/youyun/dms-server-api/internal/auth"
	"github.com/youyun/dms-server-api/modules/deviceauth/model"
	devicerepo "github.com/youyun/dms-server-api/modules/device/repository"
)

var (
	ErrDeviceNotFound  = errors.New("device not found")
	ErrInvalidCredential = errors.New("invalid device credential")
	ErrDeviceDisabled  = errors.New("device is disabled")
	ErrRefreshInvalid   = errors.New("refresh token invalid")
	ErrServiceUnavailable = errors.New("device auth service is unavailable")
)

// Service 封装设备认证业务逻辑。
type Service struct {
	jwt    *auth.Manager
	repo   *devicerepo.Repository
}

func New(jwt *auth.Manager, repo *devicerepo.Repository) *Service {
	return &Service{jwt: jwt, repo: repo}
}

// Login 设备登录。
//
// 1. 用 mid 查设备（wm_device.mid 唯一）
// 2. 校验设备状态必须是 active
// 3. 校验密码（当前 scaffold：password == device_password_hash；正式用 bcrypt 比对）
// 4. 签发 device-api audience 的 token，Principal.Type = "device"
func (s *Service) Login(ctx context.Context, req model.DeviceLoginRequest) (*auth.TokenPair, error) {
	if s.repo == nil {
		return nil, ErrServiceUnavailable
	}

	// 1. 用 mid 查设备
	device, err := s.repo.FindByMid(ctx, req.MID)
	if err != nil {
		return nil, fmt.Errorf("find device by mid: %w", err)
	}
	if device == nil {
		return nil, ErrInvalidCredential // 不暴露"设备不存在" vs "密码错误"的差异
	}

	// 2. 状态校验
	if device.Status != "active" {
		return nil, ErrDeviceDisabled
	}

	// 3. 密码校验
	if req.Password != device.DevicePasswordHash {
		return nil, ErrInvalidCredential
	}

	// 4. 签发 Token
	principal := auth.Principal{
		ID:          fmt.Sprintf("%d", device.ID),
		Type:        "device",
		Audience:    auth.AudienceDevice,
		MerchantID:  "",
		Permissions: nil, // device 主体没有 RBAC 权限
	}
	// 设备需要 shop_id 用于后续通信接口查询自己归属的门店
	if device.ShopID != 0 {
		// ShopIDs 虽然是 []string，但 device 只有一个 shop
		principal.ShopIDs = []string{fmt.Sprintf("%d", device.ShopID)}
	}
	// 不把 client_version 放进 Token —— 放 heartbeat 上报

	return s.jwt.SignPair(principal)
}

// Refresh 刷新设备 token。
func (s *Service) Refresh(refreshToken string) (*auth.TokenPair, error) {
	p, err := s.jwt.VerifyRefresh(refreshToken, auth.AudienceDevice)
	if err != nil {
		return nil, ErrRefreshInvalid
	}
	return s.jwt.SignPair(*p)
}

// Logout 设备登出。
//
// 文档 §7 说设备可以长期保持在线，登出主要是客户端主动放弃 token。
// 当前为 no-op，同 platform/merchant 的 Logout。
func (s *Service) Logout(_ *auth.Principal) error {
	return nil
}
