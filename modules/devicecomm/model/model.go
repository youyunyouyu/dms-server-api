// Package model 定义 devicecomm 模块的请求/响应 DTO。
//
// 文档 §7.4 兼容性约束：
//   - 保留旧设备仍在使用的请求字段
//   - 不随意修改字段类型
//   - 不随意修改响应结构
//   - 新增字段必须可选（向后兼容）
//
// 当前 scaffold 版本：字段精简，正式接入时应先盘点真实设备协议再对齐。
package model

import "time"

// HeartbeatRequest 设备心跳。
//
// 幂等设计：同一设备短时间内多次上报心跳，服务端只更新最后一次时间戳。
// - 设备重连时可能连续上报多次
// - 网络抖动导致重发
type HeartbeatRequest struct {
	ClientVersion string `json:"client_version"`
	OnlineStatus  string `json:"online_status"` // online / offline
	LastLoginIP   string `json:"last_login_ip"`
}

// HeartbeatResponse 心跳响应（拉配置版本号 + 待下发指令计数）。
// 设备收到后判断是否需要调 /config。
type HeartbeatResponse struct {
	ConfigVersion    string `json:"config_version"`   // 当前配置版本，设备本地版本低于此值时调 /config
	PendingCommandCnt int   `json:"pending_commands"` // 待下发指令数（实际指令由 Centrifugo 推送）
	ServerTime       int64  `json:"server_time"`
}

// ConfigResponse 设备拉配置响应。
type ConfigResponse struct {
	Version   string `json:"version"`
	Content   string `json:"content"` // JSON 配置串，保持原样让设备自己解析
	Signature string `json:"signature"`
}

// ConfigAckRequest 设备确认已应用配置。
type ConfigAckRequest struct {
	Version   string `json:"version" binding:"required"`
	AppliedAt int64  `json:"applied_at"` // 设备端应用时间（Unix ms）
	Status    string `json:"status"`     // success / failed
}

// StatusRequest 设备状态上报（比 heartbeat 更完整）。
// 幂等：按 device_id + timestamp 去重（同一时刻同状态重复上报只记一次）。
type StatusRequest struct {
	OnlineStatus  string    `json:"online_status"`
	Latitude      float64   `json:"latitude"`
	Longitude     float64   `json:"longitude"`
	Address       string    `json:"address"`
	ClientVersion string    `json:"client_version"`
	ReportedAt    time.Time `json:"reported_at"` // 设备端时间戳（幂等去重用）
}

// EventRequest 设备事件上报（交易/告警等业务事件）。
// 幂等：按 event_id 去重。
type EventRequest struct {
	EventID   string          `json:"event_id" binding:"required"` // 设备生成的幂等 ID
	EventType string          `json:"event_type" binding:"required"`
	Payload   string          `json:"payload"` // 业务 payload，JSON 串
	OccurredAt time.Time      `json:"occurred_at"`
}

// LogRequest 设备日志上报。
type LogRequest struct {
	Level    string    `json:"level"`    // debug / info / warn / error
	Content  string    `json:"content"`  // 日志内容
	LogAt    time.Time `json:"log_at"`
}
