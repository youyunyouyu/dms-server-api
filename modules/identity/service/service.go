// Package service 封装 identity 模块的业务逻辑。
//
// 设计要点：
//   - Service 层不依赖 gin.Context
//   - 通过构造函数注入 auth.Manager + user.Repository
//   - Login 根据 email 查用户 → 验密码（当前 dev 模式下 password == email）→ 签 Token
//   - 平台端与商家端使用独立 Claims：PlatformClaims / MerchantClaims
//   - MerchantResolver：商家端登录时解析 merchant_id 写入 MerchantClaims
//     （identity 模块不知道 merchant 表结构，用接口解耦，避免依赖环）
package service

import (
	"context"
	"errors"
	"fmt"

	"golang.org/x/crypto/bcrypt"

	"dms-server-api/internal/auth"
	identitymodel "dms-server-api/modules/identity/model"
	usermodel "dms-server-api/modules/user/model"
	userrepo "dms-server-api/modules/user/repository"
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
//
// 签发端由 merchantResolver 是否存在决定：
//   - 存在 → 商家端（MerchantClaims，aud = merchant-api）
//   - 不存在 → 平台端（PlatformClaims，aud = platform-api）
func (s *Service) Login(ctx context.Context, email, password string) (*auth.TokenPair, error) {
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
	// wm_users.status：只有 active 允许登录，disabled 按凭证错误返回（不泄露账号状态）
	if user.Status != usermodel.UserStatusActive {
		return nil, ErrInvalidCredential
	}

	// password_hash 存 bcrypt 摘要；空串（无密码账号）无法登录
	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)) != nil {
		return nil, ErrInvalidCredential
	}

	userID := fmt.Sprintf("%d", user.ID)

	// 商家端：登录时解析 merchant_id 写入 Token
	if s.merchantResolver != nil {
		merchantID, _, err := s.merchantResolver.ResolveMerchantID(ctx, user.ID)
		if err != nil {
			return nil, fmt.Errorf("resolve merchant: %w", err)
		}
		if merchantID == 0 {
			return nil, ErrUserNotBound
		}
		return s.jwt.SignMerchantPair(auth.MerchantClaims{
			BaseClaims: auth.BaseClaims{Subject: userID},
			MerchantID: fmt.Sprintf("%d", merchantID),
		})
	}

	// 平台端
	return s.jwt.SignPlatformPair(auth.PlatformClaims{
		BaseClaims: auth.BaseClaims{Subject: userID},
	})
}

// Refresh 用 refresh token 换一套新 token。
//
// 新 Token 保持原 Token 的端（由 refresh 自身携带的 audience 决定）。
// 调用方根据自己所属端选择 Verify*Refresh 入口；这里按 merchantResolver 是否存在分派。
func (s *Service) Refresh(refreshToken string) (*auth.TokenPair, error) {
	var sub string
	var err error

	if s.merchantResolver != nil {
		sub, err = s.jwt.VerifyMerchantRefresh(refreshToken)
	} else {
		sub, err = s.jwt.VerifyPlatformRefresh(refreshToken)
	}
	if err != nil {
		return nil, ErrRefreshInvalid
	}

	// refresh 后产生一套全新的 access + refresh token（rotation）
	if s.merchantResolver != nil {
		// 商家端需要重新解析 merchant_id（用户可能已被解绑）
		var userID uint
		if _, scanErr := fmt.Sscanf(sub, "%d", &userID); scanErr != nil {
			return nil, ErrRefreshInvalid
		}
		merchantID, _, resolveErr := s.merchantResolver.ResolveMerchantID(context.Background(), userID)
		if resolveErr != nil || merchantID == 0 {
			return nil, ErrUserNotBound
		}
		return s.jwt.SignMerchantPair(auth.MerchantClaims{
			BaseClaims: auth.BaseClaims{Subject: sub},
			MerchantID: fmt.Sprintf("%d", merchantID),
		})
	}

	return s.jwt.SignPlatformPair(auth.PlatformClaims{
		BaseClaims: auth.BaseClaims{Subject: sub},
	})
}

// Logout 登出。
//
// 当前实现为 no-op（客户端删除 token 即可）。
// 若需服务端强制失效，应在此处集成 Redis 黑名单（refresh token 写入 Redis，TTL=RefreshTTL）。
func (s *Service) Logout(_ context.Context, _ string) error {
	return nil
}

// MePlatform 根据 PlatformClaims 返回当前平台端用户信息。
func (s *Service) MePlatform(ctx context.Context, claims *auth.PlatformClaims) (*identitymodel.MeResponse, error) {
	resp := &identitymodel.MeResponse{
		ID:          claims.Subject,
		Audience:    claims.Audience,
		Permissions: claims.Permissions,
	}
	s.fillUserProfile(ctx, claims.Subject, resp)
	return resp, nil
}

// MeMerchant 根据 MerchantClaims 返回当前商家端用户信息。
func (s *Service) MeMerchant(ctx context.Context, claims *auth.MerchantClaims) (*identitymodel.MeResponse, error) {
	resp := &identitymodel.MeResponse{
		ID:          claims.Subject,
		Audience:    claims.Audience,
		MerchantID:  claims.MerchantID,
		Permissions: claims.Permissions,
	}
	s.fillUserProfile(ctx, claims.Subject, resp)
	return resp, nil
}

// fillUserProfile 从 userRepo 补充当前用户资料（DB disabled 时静默跳过）。
func (s *Service) fillUserProfile(ctx context.Context, subject string, resp *identitymodel.MeResponse) {
	if s.userRepo == nil {
		return
	}
	var id uint
	if _, err := fmt.Sscanf(subject, "%d", &id); err != nil {
		return
	}
	if user, err := s.userRepo.FindByID(ctx, id); err == nil && user != nil {
		resp.Name = user.Name
		resp.Email = user.Email
		resp.Phone = user.Phone
		resp.Type = user.Type
		resp.Role = user.Role
		resp.Status = user.Status
	}
}

// 编译期断言：identity 依赖 user 模块的模型定义
var _ = usermodel.User{}
