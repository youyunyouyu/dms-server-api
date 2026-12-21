// Package service 封装 identity 模块的业务逻辑。
//
// 设计要点：
//   - Service 层不依赖 gin.Context
//   - 通过构造函数注入 auth.Manager + user.Repository
//   - Login 根据 email 查用户 → 验密码（当前 dev 模式下 password == email）→ 签 Token
//   - 可选 MerchantResolver：商家端登录时解析 merchant_id 写入 Principal
//     （identity 模块不知道 merchant 表结构，用接口解耦，避免依赖环）
package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/youyun/dms-server-api/internal/auth"
	identitymodel "github.com/youyun/dms-server-api/modules/identity/model"
	usermodel "github.com/youyun/dms-server-api/modules/user/model"
	userrepo "github.com/youyun/dms-server-api/modules/user/repository"
)

// 哨兵错误，Handler 层映射 HTTP 状态码。
var (
	ErrInvalidCredential = errors.New("invalid email or password")
	ErrRefreshInvalid    = errors.New("refresh token invalid")
	ErrUserNotBound      = errors.New("user is not bound to any merchant")
)

// MerchantResolver 可选接口：解析 userID → merchantID。
// identity 模块不依赖 merchant 表结构，由 merchant 模块注册时传入实现。
type MerchantResolver interface {
	ResolveMerchantID(ctx context.Context, userID uint) (uint64, string, error)
}

// Service 封装 identity 模块业务逻辑。
type Service struct {
	jwt              *auth.Manager
	userRepo         *userrepo.Repository
	merchantResolver MerchantResolver // 商家端专用，platform 端为 nil
}

// New 构造 identity Service（平台端 / 默认）。
func New(jwt *auth.Manager, userRepo *userrepo.Repository) *Service {
	return &Service{jwt: jwt, userRepo: userRepo}
}

// NewMerchant 构造带 MerchantResolver 的 identity Service（商家端专用）。
func NewMerchant(jwt *auth.Manager, userRepo *userrepo.Repository, resolver MerchantResolver) *Service {
	return &Service{jwt: jwt, userRepo: userRepo, merchantResolver: resolver}
}

// Login 验证凭证并签发 TokenPair。
// audience 必须由调用方（各端独立 routes）传入 —— 同一套 identity 逻辑可以被 platform 和 merchant 两端复用，
// 但签发的 Token Audience 不同。
func (s *Service) Login(ctx context.Context, email, password, audience string) (*auth.TokenPair, error) {
	if s.userRepo == nil {
		return nil, ErrInvalidCredential // DB disabled 时假装认证失败（不暴露 Service 不可用）
	}

	user, err := s.userRepo.FindByEmail(ctx, email)
	if err != nil {
		return nil, fmt.Errorf("find user: %w", err)
	}
	if user == nil {
		return nil, ErrInvalidCredential
	}

	// TODO: 正式密码校验 —— 当前 dev 模式用 email 作为 password（临时）
	// 接入生产时应替换为 bcrypt(user.PasswordHash) 比对
	if password != email {
		return nil, ErrInvalidCredential
	}

	principal := auth.Principal{
		ID:       fmt.Sprintf("%d", user.ID),
		Type:     "user",
		Audience: audience,
	}

	// 商家端：登录时解析 merchant_id 写入 Token
	if s.merchantResolver != nil {
		merchantID, _, err := s.merchantResolver.ResolveMerchantID(ctx, user.ID)
		if err != nil {
			return nil, fmt.Errorf("resolve merchant: %w", err)
		}
		if merchantID == 0 {
			return nil, ErrUserNotBound
		}
		principal.MerchantID = fmt.Sprintf("%d", merchantID)
	}

	return s.jwt.SignPair(principal)
}

// Refresh 用 refresh token 换一套新 token。
// 新 Token 保持原 Token 的 Audience（由 refresh 自身携带）。
func (s *Service) Refresh(refreshToken, expectedAudience string) (*auth.TokenPair, error) {
	p, err := s.jwt.VerifyRefresh(refreshToken, expectedAudience)
	if err != nil {
		return nil, ErrRefreshInvalid
	}
	// refresh 后产生一套全新的 access + refresh token（rotation）
	return s.jwt.SignPair(*p)
}

// Logout 登出。
//
// 当前实现为 no-op（客户端删除 token 即可）。
// 若需服务端强制失效，应在此处集成 Redis 黑名单（refresh token 写入 Redis，TTL=RefreshTTL）。
func (s *Service) Logout(_ context.Context, _ string) error {
	return nil
}

// Me 根据 Principal 返回当前用户信息。
func (s *Service) Me(ctx context.Context, p *auth.Principal) (*identitymodel.MeResponse, error) {
	resp := &identitymodel.MeResponse{
		ID:          p.ID,
		Audience:    p.Audience,
		MerchantID:  p.MerchantID,
		Permissions: p.Permissions,
	}

	if s.userRepo != nil {
		var id uint
		if _, err := fmt.Sscanf(p.ID, "%d", &id); err == nil {
			user, err := s.userRepo.FindByID(ctx, id)
			if err == nil && user != nil {
				resp.Name = user.Name
				resp.Email = user.Email
			}
		}
	}

	return resp, nil
}

// UserID 返回 Principal 中的用户 ID（uint），供上层调用。
func UserID(p *auth.Principal) (uint, error) {
	var id uint
	if _, err := fmt.Sscanf(p.ID, "%d", &id); err != nil {
		return 0, fmt.Errorf("invalid principal id %q", p.ID)
	}
	return id, nil
}

// 编译期断言
var _ = usermodel.User{}
