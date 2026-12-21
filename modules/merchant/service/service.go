// Package service 封装 merchant 模块的业务逻辑。
//
// 设计要点：
//   - Service 层不依赖 gin.Context
//   - 通过构造函数注入 Repository
//   - 所有方法接收 merchantID 参数（由上层中间件从 Principal 提取传入）
//     Repository 层也强制带 merchant_id 条件 —— 双重数据隔离
package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/youyun/dms-server-api/modules/merchant/model"
	"github.com/youyun/dms-server-api/modules/merchant/repository"
)

// 哨兵错误
var (
	ErrServiceUnavailable = errors.New("merchant service is unavailable")
	ErrInvalidPaginationPage = errors.New("page must be positive")
	ErrInvalidPaginationSize = errors.New("size must be positive and <= 100")
)

// Service 封装 merchant 模块业务逻辑。
type Service struct {
	repo *repository.Repository
}

func New(repo *repository.Repository) *Service { return &Service{repo: repo} }

// GetProfile 获取商家资料。
func (s *Service) GetProfile(ctx context.Context, merchantID uint64) (*model.Merchant, error) {
	if s.repo == nil {
		return nil, ErrServiceUnavailable
	}
	m, err := s.repo.FindMerchantByID(ctx, merchantID)
	if err != nil {
		return nil, fmt.Errorf("find merchant: %w", err)
	}
	return m, nil
}

// UpdateProfile 更新商家资料。
func (s *Service) UpdateProfile(ctx context.Context, merchantID uint64, req model.UpdateProfileRequest) (*model.Merchant, error) {
	if s.repo == nil {
		return nil, ErrServiceUnavailable
	}
	updates := make(map[string]any)
	if req.Name != nil {
		updates["name"] = *req.Name
	}
	if req.ContactName != nil {
		updates["contact_name"] = *req.ContactName
	}
	if req.ContactPhone != nil {
		updates["contact_phone"] = *req.ContactPhone
	}
	if req.ContactEmail != nil {
		updates["contact_email"] = *req.ContactEmail
	}
	if req.Address != nil {
		updates["address"] = *req.Address
	}
	if len(updates) == 0 {
		return s.GetProfile(ctx, merchantID)
	}
	m, err := s.repo.UpdateMerchant(ctx, merchantID, updates)
	if err != nil {
		return nil, fmt.Errorf("update merchant: %w", err)
	}
	return m, nil
}

// ListMembers 列出商家成员。
func (s *Service) ListMembers(ctx context.Context, merchantID uint64, page, size int) (*model.ListMerchantMembersResponse, error) {
	if page <= 0 {
		return nil, ErrInvalidPaginationPage
	}
	if size <= 0 || size > 100 {
		return nil, ErrInvalidPaginationSize
	}
	if s.repo == nil {
		return nil, ErrServiceUnavailable
	}
	items, total, err := s.repo.ListMembers(ctx, merchantID, page, size)
	if err != nil {
		return nil, fmt.Errorf("list members: %w", err)
	}
	return &model.ListMerchantMembersResponse{Items: items, Total: total}, nil
}

// AddMember 邀请成员。
func (s *Service) AddMember(ctx context.Context, merchantID uint64, req model.AddMemberRequest) (*model.MerchantMember, error) {
	if s.repo == nil {
		return nil, ErrServiceUnavailable
	}

	// 1. 用户是否存在
	userID, _, err := s.repo.FindUserByEmail(ctx, req.Email)
	if err != nil {
		return nil, fmt.Errorf("find user: %w", err)
	}
	if userID == 0 {
		return nil, errors.New("user not found")
	}

	// 2. 是否已在商家
	existing, err := s.repo.FindMemberByUserEmail(ctx, merchantID, req.Email)
	if err != nil {
		return nil, fmt.Errorf("check existing: %w", err)
	}
	if existing != nil {
		return nil, repository.ErrMemberExists
	}

	member := &model.MerchantMember{
		MerchantID: merchantID,
		UserID:     userID,
		Role:       req.Role,
		Status:     "active",
	}
	if err := s.repo.CreateMember(ctx, member); err != nil {
		return nil, fmt.Errorf("create member: %w", err)
	}
	return member, nil
}

// UpdateMemberRole 更新成员角色。
func (s *Service) UpdateMemberRole(ctx context.Context, merchantID, memberID uint64, req model.UpdateMemberRequest) error {
	if s.repo == nil {
		return ErrServiceUnavailable
	}
	return s.repo.UpdateMemberRole(ctx, merchantID, memberID, req.Role)
}

// RemoveMember 移除成员。
func (s *Service) RemoveMember(ctx context.Context, merchantID, memberID uint64) error {
	if s.repo == nil {
		return ErrServiceUnavailable
	}
	return s.repo.DeleteMember(ctx, merchantID, memberID)
}

// ResolveMerchantID 用于 merchant 登录后根据 userID 解析 merchantID。
// 返回 0 表示该用户不属于任何商家。
func (s *Service) ResolveMerchantID(ctx context.Context, userID uint) (uint64, string, error) {
	if s.repo == nil {
		return 0, "", ErrServiceUnavailable
	}
	return s.repo.FindMerchantByMemberUserID(ctx, userID)
}
