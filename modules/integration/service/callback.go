package service

import (
	"context"
	"strings"
	"time"

	"go.uber.org/zap"

	"dms-server-api/modules/integration/model"
)

// CallbackActionOutput 出货回调动作。
const CallbackActionOutput = "putout_r"

// commandTimeout 出货命令等待回调的上限。
const commandTimeout = 3 * time.Minute

// HandleCallback 处理厂商出货回调：落库 -> 幂等 -> 关联命令 -> 状态机。
//
// 一旦报文已持久化，返回值恒为 nil（HTTP 200），避免厂商无限重试；
// 无法匹配或异常的场景通过 process_status 留痕供人工排查。
func (s *Service) HandleCallback(ctx context.Context, payload model.CallbackPayload) error {
	if payload.Action == "" || payload.RequestID == "" || payload.MachineNum == "" {
		return ErrInvalidCallback
	}
	provider, err := s.repo.ProviderByCode(ctx, model.ProviderCodeCaiyunjuan)
	if err != nil {
		return err
	}
	if provider == nil {
		return ErrProviderNotConfigured
	}

	mapping, account, err := s.repo.MappingByMachineAny(ctx, provider.ID, payload.MachineNum)
	if err != nil {
		return err
	}

	row := &model.CallbackEvent{
		ProviderID: provider.ID,
		Action:     payload.Action,
		RequestID:  payload.RequestID,
		MachineNum: payload.MachineNum,
		BoxSJSON:   payload.BoxS,
		BoxFJSON:   payload.BoxF,
		Payload:    payload.Raw,
		ReceivedAt: s.now(),
	}
	if account != nil {
		row.AccountID = account.ID
	}
	inserted, err := s.repo.InsertCallbackEvent(ctx, row)
	if err != nil {
		return err
	}
	if !inserted {
		// 重复回调：已持久化过，直接成功返回
		return nil
	}

	now := s.now()
	if payload.Action != CallbackActionOutput {
		return s.repo.UpdateCallbackEvent(ctx, row.ID, model.CallbackStatusIgnored, 0, "unsupported action", now)
	}

	cmd, err := s.repo.CommandByRequestID(ctx, payload.RequestID)
	if err != nil {
		return err
	}
	if cmd == nil || cmd.Action != model.CommandActionOutput {
		return s.repo.UpdateCallbackEvent(ctx, row.ID, model.CallbackStatusUnmatched, 0, "command not found", now)
	}
	if mapping == nil || cmd.DeviceID != mapping.DeviceID {
		msg := "device mismatch"
		_ = s.repo.UpdateCommand(ctx, cmd.ID, cmd.Status, model.CommandStatusFailed, "callback", payload.BoxF, msg, payload.BoxF)
		return s.repo.UpdateCallbackEvent(ctx, row.ID, model.CallbackStatusError, int64(cmd.ID), msg, now)
	}
	if cmd.Status == model.CommandStatusSuccess || cmd.Status == model.CommandStatusFailed || cmd.Status == model.CommandStatusTimeout {
		// 命令已终结，回调仅留痕
		return s.repo.UpdateCallbackEvent(ctx, row.ID, model.CallbackStatusIgnored, int64(cmd.ID), "command already finished", now)
	}

	failed := !isEmptyJSON(payload.BoxF)
	target := model.CommandStatusSuccess
	errMsg := ""
	if failed {
		target = model.CommandStatusFailed
		errMsg = "shipment failed"
	}
	if err := s.repo.UpdateCommand(ctx, cmd.ID, cmd.Status, target, "callback", payload.Raw, errMsg, payload.BoxF); err != nil {
		return err
	}
	return s.repo.UpdateCallbackEvent(ctx, row.ID, model.CallbackStatusMatched, int64(cmd.ID), "", s.now())
}

// TimeoutCommands 超时未回调的出货命令置超时，返回处理条数。
func (s *Service) TimeoutCommands(ctx context.Context) (int, error) {
	rows, err := s.repo.DispatchedCommandsBefore(ctx, s.now().Add(-commandTimeout), 200)
	if err != nil {
		return 0, err
	}
	handled := 0
	for _, c := range rows {
		if c.Action != model.CommandActionOutput {
			continue
		}
		if err := s.repo.UpdateCommand(ctx, c.ID, c.Status, model.CommandStatusTimeout, "job", nil, "callback timeout", nil); err != nil {
			s.log.Error("timeout command failed", zap.Uint64("command_id", c.ID), zap.Error(err))
			continue
		}
		handled++
	}
	return handled, nil
}

// isEmptyJSON 判断厂商返回的失败货道是否为空（null / [] / 空串均视为无失败）。
func isEmptyJSON(raw []byte) bool {
	trimmed := strings.TrimSpace(string(raw))
	return trimmed == "" || trimmed == "null" || trimmed == "[]"
}
