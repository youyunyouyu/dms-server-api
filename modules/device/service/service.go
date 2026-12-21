// Package service 封装 device 模块的业务逻辑。
//
// 设计要点（与架构原则对齐）：
//   - Service 层**不接收** `*gin.Context`。
//     所有方法参数都是 `context.Context` + 普通 Go struct / 基本类型。
//   - 通过构造函数注入 Repository，不持有全局变量。
//   - 参数验证、唯一约束检查、错误映射都在 Service 层完成。
//   - 返回值使用本包定义的哨兵错误，Handler 层用 errors.Is 判断后映射 HTTP 状态码。
package service

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/youyun/dms-server-api/modules/device/model"
	"github.com/youyun/dms-server-api/modules/device/repository"
)

// Service 封装 device 模块的业务逻辑。
type Service struct {
	repo *repository.Repository
}

// New 通过构造函数注入 Repository。
func New(repo *repository.Repository) *Service {
	return &Service{repo: repo}
}

// 本包定义的哨兵错误，供 Handler 层用 errors.Is 映射 HTTP 状态码。
var (
	// ErrDeviceNotFound device 不存在 → Handler 映射为 404。
	ErrDeviceNotFound = repository.ErrDeviceNotFound

	// ErrMidConflict 创建时 mid 已存在 → Handler 映射为 409。
	ErrMidConflict = errors.New("mid already exists")

	// ErrServiceUnavailable Repository / DB 未初始化 → Handler 映射为 503。
	ErrServiceUnavailable = errors.New("device service is unavailable")

	// ErrInvalidPaginationPage page <= 0 → 400。
	ErrInvalidPaginationPage = errors.New("page must be positive")
	// ErrInvalidPaginationSize size <= 0 或 size > 100 → 400。
	ErrInvalidPaginationSize = errors.New("size must be positive and <= 100")
)

// CreateDevice 创建 device。
func (s *Service) CreateDevice(ctx context.Context, req model.CreateDeviceRequest) (*model.Device, error) {
	if s.repo == nil {
		return nil, ErrServiceUnavailable
	}

	// mid 唯一检查
	existing, err := s.repo.FindByMid(ctx, req.Mid)
	if err != nil {
		return nil, fmt.Errorf("find by mid: %w", err)
	}
	if existing != nil {
		return nil, ErrMidConflict
	}

	device := &model.Device{
		ShopID:             req.ShopID,
		Mid:                req.Mid,
		DeviceName:         req.DeviceName,
		DeviceType:         req.DeviceType,
		DeviceMAC:          req.DeviceMAC,
		DevicePasswordHash: req.DevicePasswordHash,
		ProductionDate:     req.ProductionDate,
		InstallDate:        req.InstallDate,
		WarrantyEndDate:    req.WarrantyEndDate,
		OnlineStatus:       req.OnlineStatus,
		ClientVersion:      req.ClientVersion,
		LastHeartbeatAt:    req.LastHeartbeatAt,
		LastLoginIP:        req.LastLoginIP,
		Latitude:           req.Latitude,
		Longitude:          req.Longitude,
		Address:            req.Address,
		ContactName:        req.ContactName,
		ContactPhone:       req.ContactPhone,
		ContactEmail:       req.ContactEmail,
		ContactURL:         req.ContactURL,
		Status:             req.Status,
	}
	created, err := s.repo.Create(ctx, device)
	if err != nil {
		return nil, fmt.Errorf("create device: %w", err)
	}
	return created, nil
}

// GetDevice 根据 ID 查询。
func (s *Service) GetDevice(ctx context.Context, id uint64) (*model.Device, error) {
	if s.repo == nil {
		return nil, ErrServiceUnavailable
	}
	device, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	return device, nil
}

// GetDeviceByIDStr 供 Handler 层用，把 path param 字符串解析后调用 GetDevice。
func (s *Service) GetDeviceByIDStr(ctx context.Context, idStr string) (*model.Device, error) {
	id, err := strconv.ParseUint(idStr, 10, 0)
	if err != nil {
		return nil, ErrDeviceNotFound
	}
	return s.GetDevice(ctx, uint64(id))
}

// ListDevice 分页查询。
func (s *Service) ListDevice(ctx context.Context, page, size int) (*model.ListDeviceResponse, error) {
	if page <= 0 {
		return nil, ErrInvalidPaginationPage
	}
	if size <= 0 || size > 100 {
		return nil, ErrInvalidPaginationSize
	}
	if s.repo == nil {
		return nil, ErrServiceUnavailable
	}

	items, total, err := s.repo.FindPage(ctx, page, size)
	if err != nil {
		return nil, fmt.Errorf("list device: %w", err)
	}
	return &model.ListDeviceResponse{
		Items: items,
		Total: total,
		Page:  page,
		Size:  size,
	}, nil
}

// UpdateDevice 按 ID 更新。支持只更新部分字段。
func (s *Service) UpdateDevice(ctx context.Context, id uint64, req model.UpdateDeviceRequest) (*model.Device, error) {
	if s.repo == nil {
		return nil, ErrServiceUnavailable
	}

	updates := make(map[string]any)
	if req.ShopID != nil {
		updates["shop_id"] = *req.ShopID
	}
	if req.Mid != nil {
		updates["mid"] = *req.Mid
	}
	if req.DeviceName != nil {
		updates["device_name"] = *req.DeviceName
	}
	if req.DeviceType != nil {
		updates["device_type"] = *req.DeviceType
	}
	if req.DeviceMAC != nil {
		updates["device_mac"] = *req.DeviceMAC
	}
	if req.DevicePasswordHash != nil {
		updates["device_password_hash"] = *req.DevicePasswordHash
	}
	if req.ProductionDate != nil {
		updates["production_date"] = *req.ProductionDate
	}
	if req.InstallDate != nil {
		updates["install_date"] = *req.InstallDate
	}
	if req.WarrantyEndDate != nil {
		updates["warranty_end_date"] = *req.WarrantyEndDate
	}
	if req.OnlineStatus != nil {
		updates["online_status"] = *req.OnlineStatus
	}
	if req.ClientVersion != nil {
		updates["client_version"] = *req.ClientVersion
	}
	if req.LastHeartbeatAt != nil {
		updates["last_heartbeat_at"] = *req.LastHeartbeatAt
	}
	if req.LastLoginIP != nil {
		updates["last_login_ip"] = *req.LastLoginIP
	}
	if req.Latitude != nil {
		updates["latitude"] = *req.Latitude
	}
	if req.Longitude != nil {
		updates["longitude"] = *req.Longitude
	}
	if req.Address != nil {
		updates["address"] = *req.Address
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
	if req.ContactURL != nil {
		updates["contact_url"] = *req.ContactURL
	}
	if req.Status != nil {
		updates["status"] = *req.Status
	}

	// mid 冲突检查
	if req.Mid != nil {
		existing, err := s.repo.FindByMid(ctx, *req.Mid)
		if err != nil {
			return nil, fmt.Errorf("find by mid: %w", err)
		}
		if existing != nil && existing.ID != id {
			return nil, ErrMidConflict
		}
	}

	if len(updates) == 0 {
		return s.GetDevice(ctx, id)
	}

	device, err := s.repo.Update(ctx, id, updates)
	if err != nil {
		return nil, err
	}
	return device, nil
}

// UpdateDeviceByIDStr Handler 层友好版本。
func (s *Service) UpdateDeviceByIDStr(ctx context.Context, idStr string, req model.UpdateDeviceRequest) (*model.Device, error) {
	id, err := strconv.ParseUint(idStr, 10, 0)
	if err != nil {
		return nil, ErrDeviceNotFound
	}
	return s.UpdateDevice(ctx, uint64(id), req)
}

// DeleteDevice 按 ID 删除。
func (s *Service) DeleteDevice(ctx context.Context, id uint64) error {
	if s.repo == nil {
		return ErrServiceUnavailable
	}
	return s.repo.Delete(ctx, id)
}

// DeleteDeviceByIDStr Handler 层友好版本。
func (s *Service) DeleteDeviceByIDStr(ctx context.Context, idStr string) error {
	id, err := strconv.ParseUint(idStr, 10, 0)
	if err != nil {
		return ErrDeviceNotFound
	}
	return s.DeleteDevice(ctx, uint64(id))
}
