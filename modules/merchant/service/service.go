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
	"strconv"

	"gorm.io/gorm"

	"dms-server-api/modules/merchant/model"
	"dms-server-api/modules/merchant/repository"
	usermodel "dms-server-api/modules/user/model"
	userrepo "dms-server-api/modules/user/repository"
	userservice "dms-server-api/modules/user/service"
)

// 哨兵错误
var (
	ErrServiceUnavailable    = errors.New("merchant service is unavailable")
	ErrInvalidPaginationPage = errors.New("page must be positive")
	ErrInvalidPaginationSize = errors.New("size must be positive and <= 100")

	// 平台端商户管理
	ErrMerchantNotFound     = repository.ErrMerchantNotFound
	ErrMerchantCodeConflict = errors.New("merchant code already exists")
	ErrInvalidStatus        = errors.New("status must be active or disabled")

	// 店主账号复用 user 模块的校验与密码逻辑，错误直接透出给 Handler 映射
	ErrInvalidName     = userservice.ErrInvalidName
	ErrInvalidEmail    = userservice.ErrInvalidEmail
	ErrInvalidPassword = userservice.ErrInvalidPassword
	ErrEmailConflict   = userservice.ErrEmailConflict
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

// ResolveMerchantID 用于 merchant 登录后根据 userID 解析 merchantID。
// 归属以 wm_users.merchant_id 为准；返回 0 表示该用户未绑定商户。
func (s *Service) ResolveMerchantID(ctx context.Context, userID uint) (uint64, string, error) {
	if s.repo == nil {
		return 0, "", ErrServiceUnavailable
	}
	return s.repo.FindMerchantByUserID(ctx, userID)
}

// ---- 平台端商户管理 ----

// CreateMerchant 平台端创建商户：同一事务内建商户 → 建店主用户 → 回填 merchant.user_id。
// 店主账号由 contact_* 推导（姓名缺省用商户名），密码可选，缺省时自动生成并回传一次。
func (s *Service) CreateMerchant(ctx context.Context, req model.CreateMerchantRequest) (*model.CreateMerchantResponse, error) {
	if req.Name == "" {
		return nil, ErrInvalidName
	}
	if req.Status == "" {
		req.Status = "active"
	}
	if !validMerchantStatus(req.Status) {
		return nil, ErrInvalidStatus
	}
	if s.repo == nil {
		return nil, ErrServiceUnavailable
	}
	if req.Code != "" {
		existing, err := s.repo.FindMerchantByCode(ctx, req.Code)
		if err != nil {
			return nil, fmt.Errorf("find merchant by code: %w", err)
		}
		if existing != nil {
			return nil, ErrMerchantCodeConflict
		}
	}

	ownerName := req.ContactName
	if ownerName == "" {
		ownerName = req.Name
	}

	m := &model.Merchant{
		Name:         req.Name,
		Code:         req.Code,
		ContactName:  req.ContactName,
		ContactPhone: req.ContactPhone,
		ContactEmail: req.ContactEmail,
		Address:      req.Address,
		Status:       req.Status,
	}
	var owner *usermodel.CreateUserResponse
	err := s.repo.Transaction(ctx, func(tx *gorm.DB) error {
		repo := s.repo.WithTx(tx)
		if err := repo.CreateMerchant(ctx, m); err != nil {
			return fmt.Errorf("create merchant: %w", err)
		}

		// 店主：type=merchant、merchant_id 指向新商户，商户端登录据此解析；
		// role 必须是 sys_roles.code（商户负责人）。
		resp, err := userservice.New(userrepo.New(tx)).CreateUser(ctx, usermodel.CreateUserRequest{
			Name:       ownerName,
			Email:      req.ContactEmail,
			Phone:      req.ContactPhone,
			Password:   req.Password,
			Type:       usermodel.UserTypeMerchant,
			Role:       "merchant_owner",
			MerchantID: m.ID,
			Status:     usermodel.UserStatusActive,
		})
		if err != nil {
			return err
		}
		owner = resp

		updated, err := repo.UpdateMerchant(ctx, m.ID, map[string]any{"user_id": resp.ID})
		if err != nil {
			return fmt.Errorf("bind owner user: %w", err)
		}
		m = updated
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &model.CreateMerchantResponse{Merchant: *m, InitialPassword: owner.InitialPassword}, nil
}

// ListMerchants 平台端分页查询商户。
func (s *Service) ListMerchants(ctx context.Context, page, size int) (*model.ListMerchantResponse, error) {
	if page <= 0 {
		return nil, ErrInvalidPaginationPage
	}
	if size <= 0 || size > 100 {
		return nil, ErrInvalidPaginationSize
	}
	if s.repo == nil {
		return nil, ErrServiceUnavailable
	}
	items, total, err := s.repo.FindMerchantPage(ctx, page, size)
	if err != nil {
		return nil, fmt.Errorf("list merchants: %w", err)
	}
	return &model.ListMerchantResponse{Items: items, Total: total, Page: page, Size: size}, nil
}

// GetMerchantByIDStr 平台端按 ID 查询商户。
func (s *Service) GetMerchantByIDStr(ctx context.Context, idStr string) (*model.Merchant, error) {
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil {
		return nil, ErrMerchantNotFound
	}
	if s.repo == nil {
		return nil, ErrServiceUnavailable
	}
	m, err := s.repo.FindMerchantByID(ctx, id)
	if err != nil {
		return nil, err
	}
	return m, nil
}

// UpdateMerchantByIDStr 平台端按 ID 更新商户，nil 字段保持不变。
func (s *Service) UpdateMerchantByIDStr(ctx context.Context, idStr string, req model.UpdateMerchantRequest) (*model.Merchant, error) {
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil {
		return nil, ErrMerchantNotFound
	}

	updates := make(map[string]any)
	if req.Name != nil {
		if *req.Name == "" {
			return nil, ErrInvalidName
		}
		updates["name"] = *req.Name
	}
	if req.Status != nil {
		if !validMerchantStatus(*req.Status) {
			return nil, ErrInvalidStatus
		}
		updates["status"] = *req.Status
	}

	if s.repo == nil {
		return nil, ErrServiceUnavailable
	}

	if req.Code != nil {
		if *req.Code == "" {
			updates["code"] = nil // 清空编码写 NULL，释放唯一键
		} else {
			existing, err := s.repo.FindMerchantByCode(ctx, *req.Code)
			if err != nil {
				return nil, fmt.Errorf("find merchant by code: %w", err)
			}
			if existing != nil && existing.ID != id {
				return nil, ErrMerchantCodeConflict
			}
			updates["code"] = *req.Code
		}
	}
	for column, value := range map[string]*string{
		"contact_name":  req.ContactName,
		"contact_phone": req.ContactPhone,
		"contact_email": req.ContactEmail,
		"address":       req.Address,
	} {
		if value != nil {
			updates[column] = *value
		}
	}

	if len(updates) == 0 {
		return s.GetMerchantByIDStr(ctx, idStr)
	}
	m, err := s.repo.UpdateMerchant(ctx, id, updates)
	if err != nil {
		return nil, err
	}
	return m, nil
}

// DeleteMerchantByIDStr 平台端按 ID 软删除商户。
func (s *Service) DeleteMerchantByIDStr(ctx context.Context, idStr string) error {
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil {
		return ErrMerchantNotFound
	}
	if s.repo == nil {
		return ErrServiceUnavailable
	}
	return s.repo.DeleteMerchant(ctx, id)
}

// validMerchantStatus 枚举校验：active / disabled。
func validMerchantStatus(status string) bool {
	return status == "active" || status == "disabled"
}
