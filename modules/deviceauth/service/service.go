// Package service 封装 deviceauth 模块业务逻辑。
//
// 设计要点（对齐文档 §7.4 兼容性要求）：
//   - 设备使用独立身份体系（DeviceClaims）
//   - Token Audience = "device-api"，与 platform/merchant 完全隔离
//   - 验密码时用 wm_device.device_password_hash 字段
//   - 登录成功后把 device 的 MID 写入 DeviceClaims
package service

import (
	"context"
	"errors"
	"fmt"

	"dms-server-api/internal/auth"
	"dms-server-api/modules/deviceauth/model"
	devicerepo "dms-server-api/modules/device/repository"
)

var (
	ErrDeviceNotFound    = errors.New("device not found")
	ErrInvalidCredential = errors.New("invalid device credential")
	ErrDeviceDisabled    = errors.New("device is disabled")
	ErrRefreshInvalid    = errors.New("refresh token invalid")
	ErrServiceUnavailable = errors.New("device auth service is unavailable")
)

// Service 封装设备认证业务逻辑。
type Service struct {
	jwt  *auth.Manager
	repo *devicerepo.Repository
}

func New(jwt *auth.Manager, repo *devicerepo.Repository) *Service {
	return &Service{jwt: jwt, repo: repo}
}

// Login 设备登录。
//
// 1. 用 mid 查设备（wm_device.mid 唯一）
// 2. 校验设备状态必须是 active
// 3. 校验密码（当前 scaffold：password == device_password_hash；正式用 bcrypt 比对）
// 4. 签发 device-api audience 的 token，DeviceClaims.MID = mid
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

	// 4. 签发 Token —— sub 保持数字设备 ID（兼容 devicecomm 以 id 查询），MID 承载设备标识
	return s.jwt.SignDevicePair(auth.DeviceClaims{
		BaseClaims: auth.BaseClaims{Subject: fmt.Sprintf("%d", device.ID)},
		MID:        req.MID,
	})
}

// Refresh 刷新设备 token。
func (s *Service) Refresh(refreshToken string) (*auth.TokenPair, error) {
	sub, err := s.jwt.VerifyDeviceRefresh(refreshToken)
	if err != nil {
		return nil, ErrRefreshInvalid
	}
	// refresh token 只携带 sub；MID 需要根据 sub（设备 ID）反查以重签
	mid, err := s.lookupMIDBySub(sub)
	if err != nil {
		return nil, ErrRefreshInvalid
	}
	return s.jwt.SignDevicePair(auth.DeviceClaims{
		BaseClaims: auth.BaseClaims{Subject: sub},
		MID:        mid,
	})
}

// lookupMIDBySub 根据 sub（设备数字 ID）反查设备 MID。
func (s *Service) lookupMIDBySub(sub string) (string, error) {
	if s.repo == nil {
		return "", ErrServiceUnavailable
	}
	var id uint64
	if _, err := fmt.Sscanf(sub, "%d", &id); err != nil {
		return "", ErrRefreshInvalid
	}
	device, err := s.repo.FindByID(context.Background(), id)
	if err != nil || device == nil {
		return "", ErrRefreshInvalid
	}
	return device.Mid, nil
}

// Logout 设备登出。
//
// 文档 §7 说设备可以长期保持在线，登出主要是客户端主动放弃 token。
// 当前为 no-op，同 platform/merchant 的 Logout。
func (s *Service) Logout(_ *auth.DeviceClaims) error {
	return nil
}
