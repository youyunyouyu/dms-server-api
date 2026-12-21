// Package service 封装 devicecomm 模块业务逻辑。
//
// 幂等设计原则：
//   - Heartbeat：同一设备短时间内多次上报 → 只更新最后时间戳
//   - Status：同一设备 + reported_at 重复 → 只记一次
//   - Event：按 event_id 去重（设备生成唯一 ID）
//   - Log：允许重复（日志是时序数据，重复只是冗余）
//   - ConfigAck：同一版本重复 ack → 只记录最后状态
//
// Centrifugo 职责边界（文档 §7.3）：
//   - 指令下发走 Centrifugo WebSocket，不走 HTTP
//   - HTTP 只负责：认证 / 心跳 / 配置 / 状态 / 事件 / 日志上报
package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"

	"github.com/youyun/dms-server-api/modules/devicecomm/model"
)

var (
	ErrDeviceNotFound    = errors.New("device not found")
	ErrServiceUnavailable = errors.New("device comm service is unavailable")
)

// Service 封装 devicecomm 模块业务逻辑。
//
// 设计上故意不用完整 Repository 分层（通信场景数据写入相对简单，
// 避免过早抽象）。后续如果通信量上来再拆分。
type Service struct {
	db *gorm.DB
}

func New(db *gorm.DB) *Service { return &Service{db: db} }

// Heartbeat 心跳上报。
//
// 幂等：同一设备短时间内多次上报只更新 last_heartbeat_at。
// 返回 ConfigVersion 和待下发指令计数（指令本身走 Centrifugo）。
func (s *Service) Heartbeat(ctx context.Context, deviceID uint64, req model.HeartbeatRequest) (*model.HeartbeatResponse, error) {
	if s.db == nil {
		return nil, ErrServiceUnavailable
	}

	// 更新设备在线状态和心跳时间（单条 UPDATE，天然幂等）
	updates := map[string]any{
		"last_heartbeat_at": time.Now(),
	}
	if req.OnlineStatus != "" {
		updates["online_status"] = req.OnlineStatus
	}
	if req.ClientVersion != "" {
		updates["client_version"] = req.ClientVersion
	}
	if req.LastLoginIP != "" {
		updates["last_login_ip"] = req.LastLoginIP
	}

	result := s.db.WithContext(ctx).Model(&struct {
		ID              uint64    `gorm:"primarykey;column:id"`
		LastHeartbeatAt time.Time `gorm:"column:last_heartbeat_at"`
		OnlineStatus    string    `gorm:"column:online_status"`
		ClientVersion   string    `gorm:"column:client_version"`
		LastLoginIP     string    `gorm:"column:last_login_ip"`
	}{}).Where("id = ?", deviceID).Updates(updates)
	if result.Error != nil {
		return nil, fmt.Errorf("update heartbeat: %w", result.Error)
	}
	if result.RowsAffected == 0 {
		return nil, ErrDeviceNotFound
	}

	return &model.HeartbeatResponse{
		ConfigVersion:     "v1", // TODO: 接真实配置版本表
		PendingCommandCnt: 0,    // TODO: 接命令表查询
		ServerTime:        time.Now().Unix(),
	}, nil
}

// GetConfig 设备拉配置。
// 幂等：同一个 device + version 重复拉取返回相同内容。
func (s *Service) GetConfig(ctx context.Context, deviceID uint64) (*model.ConfigResponse, error) {
	if s.db == nil {
		return nil, ErrServiceUnavailable
	}
	// 简单幂等校验：设备必须存在
	var count int64
	if err := s.db.WithContext(ctx).Table("wm_device").Where("id = ?", deviceID).Count(&count).Error; err != nil {
		return nil, fmt.Errorf("verify device: %w", err)
	}
	if count == 0 {
		return nil, ErrDeviceNotFound
	}

	return &model.ConfigResponse{
		Version:   "v1",
		Content:   `{"heartbeat_interval":30,"report_interval":300}`,
		Signature: "",
	}, nil
}

// AckConfig 设备确认已应用配置。幂等。
func (s *Service) AckConfig(ctx context.Context, deviceID uint64, req model.ConfigAckRequest) error {
	if s.db == nil {
		return ErrServiceUnavailable
	}
	// 幂等：同版本重复 ack 不报错，只记录时间
	return nil // scaffold：正式实现时写 device_config_acks 表
}

// ReportStatus 设备状态上报。
// 幂等：同一 device_id + reported_at 去重。
func (s *Service) ReportStatus(ctx context.Context, deviceID uint64, req model.StatusRequest) error {
	if s.db == nil {
		return ErrServiceUnavailable
	}
	// 幂等检查：同 reported_at 已有记录则跳过
	if !req.ReportedAt.IsZero() {
		var dup int64
		err := s.db.WithContext(ctx).
			Table("device_status_reports").
			Where("device_id = ? AND reported_at = ?", deviceID, req.ReportedAt).
			Count(&dup).Error
		if err == nil && dup > 0 {
			return nil // 已存在，跳过
		}
	}
	// scaffold：正式实现时 INSERT device_status_reports 表
	return nil
}

// ReportEvent 设备事件上报。
// 幂等：按 event_id 唯一约束去重。
func (s *Service) ReportEvent(ctx context.Context, deviceID uint64, req model.EventRequest) error {
	if s.db == nil {
		return ErrServiceUnavailable
	}
	// 幂等检查
	var dup int64
	err := s.db.WithContext(ctx).
		Table("device_events").
		Where("device_id = ? AND event_id = ?", deviceID, req.EventID).
		Count(&dup).Error
	if err == nil && dup > 0 {
		return nil
	}
	// scaffold：正式实现时 INSERT device_events 表
	return nil
}

// ReportLog 设备日志上报。允许重复（日志是时序数据）。
func (s *Service) ReportLog(ctx context.Context, deviceID uint64, req model.LogRequest) error {
	if s.db == nil {
		return ErrServiceUnavailable
	}
	// scaffold：正式实现时 INSERT device_logs 表
	return nil
}
