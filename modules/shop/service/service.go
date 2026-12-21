// Package service 封装 shop 模块业务逻辑。
package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/youyun/dms-server-api/modules/shop/model"
	"github.com/youyun/dms-server-api/modules/shop/repository"
)

var (
	ErrServiceUnavailable    = errors.New("shop service is unavailable")
	ErrInvalidPaginationPage = errors.New("page must be positive")
	ErrInvalidPaginationSize = errors.New("size must be positive and <= 100")
)

// Service 封装 shop 模块业务逻辑。
type Service struct {
	repo *repository.Repository
}

func New(repo *repository.Repository) *Service { return &Service{repo: repo} }

// CreateShop 创建设备（merchantID 由上层中间件注入，Repository 层再强校验一次）。
func (s *Service) CreateShop(ctx context.Context, merchantID uint64, req model.CreateShopRequest) (*model.Shop, error) {
	if s.repo == nil {
		return nil, ErrServiceUnavailable
	}
	shop := &model.Shop{
		MerchantID: merchantID,
		Name:       req.Name,
		Code:       req.Code,
		Address:    req.Address,
		Phone:      req.Phone,
		Status:     "active",
	}
	if err := s.repo.Create(ctx, shop); err != nil {
		return nil, fmt.Errorf("create shop: %w", err)
	}
	return shop, nil
}

// GetShop 获取单个门店。
func (s *Service) GetShop(ctx context.Context, merchantID, shopID uint64) (*model.Shop, error) {
	if s.repo == nil {
		return nil, ErrServiceUnavailable
	}
	return s.repo.FindByID(ctx, merchantID, shopID)
}

// ListShops 分页列表。
func (s *Service) ListShops(ctx context.Context, merchantID uint64, page, size int) (*model.ListShopsResponse, error) {
	if page <= 0 {
		return nil, ErrInvalidPaginationPage
	}
	if size <= 0 || size > 100 {
		return nil, ErrInvalidPaginationSize
	}
	if s.repo == nil {
		return nil, ErrServiceUnavailable
	}
	items, total, err := s.repo.FindPage(ctx, merchantID, page, size)
	if err != nil {
		return nil, fmt.Errorf("list shops: %w", err)
	}
	return &model.ListShopsResponse{Items: items, Total: total}, nil
}

// UpdateShop 更新门店。
func (s *Service) UpdateShop(ctx context.Context, merchantID, shopID uint64, req model.UpdateShopRequest) (*model.Shop, error) {
	if s.repo == nil {
		return nil, ErrServiceUnavailable
	}
	updates := make(map[string]any)
	if req.Name != nil {
		updates["name"] = *req.Name
	}
	if req.Code != nil {
		updates["code"] = *req.Code
	}
	if req.Address != nil {
		updates["address"] = *req.Address
	}
	if req.Phone != nil {
		updates["phone"] = *req.Phone
	}
	if len(updates) == 0 {
		return s.GetShop(ctx, merchantID, shopID)
	}
	return s.repo.Update(ctx, merchantID, shopID, updates)
}

// DeleteShop 删除门店。
func (s *Service) DeleteShop(ctx context.Context, merchantID, shopID uint64) error {
	if s.repo == nil {
		return ErrServiceUnavailable
	}
	return s.repo.Delete(ctx, merchantID, shopID)
}
