package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"dms-server-api/integrations/device"
	"dms-server-api/modules/integration/model"
)

// ErrBoxNotFound 货道编号不属于该设备。
var ErrBoxNotFound = errors.New("box not found")

// UpdateBoxes 货道批量修改。
func (s *Service) UpdateBoxes(ctx context.Context, merchantID, accountID, deviceID uint64, req model.BatchUpdateBoxesRequest) (*model.OperationResult, error) {
	a, m, err := s.deviceContext(ctx, merchantID, accountID, deviceID)
	if err != nil {
		return nil, err
	}
	boxes, err := s.repo.ListBoxes(ctx, deviceID)
	if err != nil {
		return nil, err
	}
	byNum := make(map[string]uint64, len(boxes))
	for _, b := range boxes {
		if b.BoxID != nil {
			byNum[b.BoxNumber] = *b.BoxID
		}
	}
	ids := make([]uint64, 0, len(req.BoxNums))
	for _, num := range req.BoxNums {
		id, ok := byNum[num]
		if !ok {
			return nil, fmt.Errorf("%w: %s", ErrBoxNotFound, num)
		}
		ids = append(ids, id)
	}
	params := device.BoxBatchUpdate{
		MachineNum: m.MachineNum,
		BoxIDs:     ids,
		Price:      *req.Price,
		Remainder:  *req.Remainder,
		MaxSize:    *req.MaxSize,
		Cost:       *req.Cost,
		Title:      *req.Title,
	}
	cmd, err := s.newCommand(ctx, a, deviceID, model.CommandActionUpdateBoxes, params, nil)
	if err != nil {
		return nil, err
	}
	client, err := s.clientFor(a)
	if err != nil {
		return nil, err
	}
	ok, callErr := client.BatchUpdateBoxes(ctx, params)
	return s.settle(ctx, cmd, ok, callErr)
}

// FillFull 一键补满。
func (s *Service) FillFull(ctx context.Context, merchantID, accountID, deviceID uint64) (*model.OperationResult, error) {
	a, m, err := s.deviceContext(ctx, merchantID, accountID, deviceID)
	if err != nil {
		return nil, err
	}
	cmd, err := s.newCommand(ctx, a, deviceID, model.CommandActionFillFull, map[string]string{"machine_num": m.MachineNum}, nil)
	if err != nil {
		return nil, err
	}
	client, err := s.clientFor(a)
	if err != nil {
		return nil, err
	}
	ok, callErr := client.FillFull(ctx, m.MachineNum)
	return s.settle(ctx, cmd, ok, callErr)
}

// PowerTest 货道通电测试。
func (s *Service) PowerTest(ctx context.Context, merchantID, accountID, deviceID uint64, boxNums []string) (*model.OperationResult, error) {
	a, m, err := s.deviceContext(ctx, merchantID, accountID, deviceID)
	if err != nil {
		return nil, err
	}
	cmd, err := s.newCommand(ctx, a, deviceID, model.CommandActionPowerTest,
		map[string]any{"machine_num": m.MachineNum, "box_nums": boxNums}, nil)
	if err != nil {
		return nil, err
	}
	client, err := s.clientFor(a)
	if err != nil {
		return nil, err
	}
	ok, callErr := client.PowerTest(ctx, m.MachineNum, boxNums)
	return s.settle(ctx, cmd, ok, callErr)
}

// UpdateArgs 参数批量修改。
func (s *Service) UpdateArgs(ctx context.Context, merchantID, accountID, deviceID uint64, args []model.ArgValue) (*model.OperationResult, error) {
	a, m, err := s.deviceContext(ctx, merchantID, accountID, deviceID)
	if err != nil {
		return nil, err
	}
	updates := make([]device.ArgUpdate, 0, len(args))
	for _, arg := range args {
		updates = append(updates, device.ArgUpdate{ID: arg.ID, FieldValue: *arg.FieldValue})
	}
	cmd, err := s.newCommand(ctx, a, deviceID, model.CommandActionUpdateArgs,
		map[string]any{"machine_num": m.MachineNum, "args": args}, nil)
	if err != nil {
		return nil, err
	}
	client, err := s.clientFor(a)
	if err != nil {
		return nil, err
	}
	ok, callErr := client.BatchUpdateArgs(ctx, m.MachineNum, updates)
	return s.settle(ctx, cmd, ok, callErr)
}

// Output 驱动出货；结果通过厂商回调闭环。
func (s *Service) Output(ctx context.Context, merchantID, accountID, deviceID uint64, req model.OutputRequest) (*model.OperationResult, error) {
	if s.callbackURL == "" {
		return nil, ErrCallbackNotConfigured
	}
	a, m, err := s.deviceContext(ctx, merchantID, accountID, deviceID)
	if err != nil {
		return nil, err
	}
	requestID := uuid.NewString()
	infos := make([]device.BuyInfo, 0, len(req.Items))
	for _, item := range req.Items {
		infos = append(infos, device.BuyInfo{BoxNum: item.BoxNum, Count: item.Count})
	}
	out := device.OutputRequest{
		MachineNum:  m.MachineNum,
		RequestID:   requestID,
		CallbackURL: s.callbackURL,
		BuyInfos:    infos,
	}
	cmd, err := s.newCommand(ctx, a, deviceID, model.CommandActionOutput,
		map[string]any{"machine_num": m.MachineNum, "items": req.Items}, &requestID)
	if err != nil {
		return nil, err
	}
	client, err := s.clientFor(a)
	if err != nil {
		return nil, err
	}
	ok, callErr := client.Output(ctx, out)
	if callErr == nil && !ok {
		// 出货命令即便返回 true 也仍需等回调；false 直接判失败。
		callErr = fmt.Errorf("provider rejected output command")
	}
	if callErr != nil {
		return s.settle(ctx, cmd, false, callErr)
	}
	// 出货成功下发后保持 dispatched，等待回调或超时补偿。
	if err := s.repo.UpdateCommand(ctx, cmd.ID, model.CommandStatusPending, model.CommandStatusDispatched, "api", nil, "", nil); err != nil {
		return nil, err
	}
	return &model.OperationResult{CommandID: cmd.ID, Action: cmd.Action, Status: model.CommandStatusDispatched}, nil
}

// deviceContext 解析账号 + 设备映射。
func (s *Service) deviceContext(ctx context.Context, merchantID, accountID, deviceID uint64) (*model.Account, *model.DeviceMapping, error) {
	a, err := s.activeAccount(ctx, merchantID, accountID)
	if err != nil {
		return nil, nil, err
	}
	m, err := s.mappingOf(ctx, a.ID, deviceID)
	if err != nil {
		return nil, nil, err
	}
	return a, m, nil
}

// newCommand 先落库 pending 命令。
func (s *Service) newCommand(ctx context.Context, a *model.Account, deviceID uint64, action string, params any, requestID *string) (*model.DeviceCommand, error) {
	raw, err := json.Marshal(params)
	if err != nil {
		return nil, err
	}
	cmd := &model.DeviceCommand{
		ShopID:        0,
		DeviceID:      deviceID,
		RequestID:     requestID,
		Action:        action,
		RequestParams: raw,
		NeedResult:    needResult(action),
		Status:        model.CommandStatusPending,
	}
	if err := s.repo.CreateCommand(ctx, cmd); err != nil {
		return nil, err
	}
	return cmd, nil
}

func needResult(action string) string {
	if action == model.CommandActionOutput {
		return "yes"
	}
	return "no"
}

// settle 根据厂商调用结果推进命令状态。
func (s *Service) settle(ctx context.Context, cmd *model.DeviceCommand, ok bool, callErr error) (*model.OperationResult, error) {
	if callErr != nil {
		_ = s.repo.UpdateCommand(ctx, cmd.ID, model.CommandStatusPending, model.CommandStatusFailed, "api", nil, callErr.Error(), nil)
		return nil, callErr
	}
	if !ok {
		msg := "provider returned data=false"
		_ = s.repo.UpdateCommand(ctx, cmd.ID, model.CommandStatusPending, model.CommandStatusFailed, "api", nil, msg, nil)
		return &model.OperationResult{CommandID: cmd.ID, Action: cmd.Action, Status: model.CommandStatusFailed}, nil
	}
	if err := s.repo.UpdateCommand(ctx, cmd.ID, model.CommandStatusPending, model.CommandStatusDispatched, "api", nil, "", nil); err != nil {
		return nil, err
	}
	return &model.OperationResult{CommandID: cmd.ID, Action: cmd.Action, Status: model.CommandStatusDispatched}, nil
}
