package service

import (
	"context"
	"fmt"
	"time"

	"go.uber.org/zap"

	identitymodel "dms-server-api/modules/deviceidentity/model"
	identityrepo "dms-server-api/modules/deviceidentity/repository"
	"dms-server-api/modules/integration/model"
)

// 同步分页上限：厂商上限 200，避免单次 tick 占用过久。
const (
	syncPageSize  = 200
	syncMaxPages  = 50
	syncPageLimit = 1000
	// faultMaxLookback 厂商故障查询只接受最近 7 天，窗口内缩 1 分钟规避边界判定。
	faultMaxLookback = 7*24*time.Hour - time.Minute
)

// SyncDue 执行一轮到期同步，返回执行的任务数。由 worker 周期调用。
func (s *Service) SyncDue(ctx context.Context) int {
	if !s.syncEnabled || s.repo == nil {
		return 0
	}
	due, err := s.repo.DueSyncs(ctx, s.now(), 5)
	if err != nil {
		s.log.Error("list due syncs", zap.Error(err))
		return 0
	}
	handled := 0
	for i := range due {
		sync := due[i]
		claimed, err := s.repo.ClaimSync(ctx, sync.ID, syncOwner(), s.now().Add(2*time.Minute))
		if err != nil || !claimed {
			continue
		}
		if err := s.runSync(ctx, &sync); err != nil {
			s.log.Warn("sync failed", zap.Uint64("account_id", sync.AccountID), zap.String("type", sync.SyncType), zap.Error(err))
			next := s.now().Add(time.Minute)
			_ = s.repo.CompleteSync(ctx, sync.ID, model.SyncStatusFailed, nil, next, truncate(err.Error()))
			continue
		}
		next := s.now().Add(time.Duration(sync.IntervalSeconds) * time.Second)
		_ = s.repo.CompleteSync(ctx, sync.ID, model.SyncStatusSuccess, nil, next, "")
		handled++
	}
	return handled
}

func syncOwner() string {
	return fmt.Sprintf("worker-%d", time.Now().UnixNano())
}

// runSync 按同步类型执行一次拉取。
func (s *Service) runSync(ctx context.Context, sync *model.Sync) error {
	account, err := s.repo.AccountByID(ctx, sync.AccountID)
	if err != nil {
		return err
	}
	if account == nil {
		return fmt.Errorf("account %d not found", sync.AccountID)
	}
	client, err := s.clientFor(account)
	if err != nil {
		return err
	}
	switch sync.SyncType {
	case model.SyncTypeDevices:
		return s.syncDevices(ctx, account, client)
	case model.SyncTypeBoxes:
		return s.syncBoxes(ctx, account, client)
	case model.SyncTypeArgs:
		return s.syncArgs(ctx, account, client)
	case model.SyncTypeProducts:
		return s.syncProducts(ctx, account, client)
	case model.SyncTypeOrders:
		return s.syncOrders(ctx, account, client, sync.LastSuccessAt)
	case model.SyncTypeIncomes:
		return s.syncIncomes(ctx, account, client, sync.LastSuccessAt)
	case model.SyncTypeFaults:
		return s.syncFaults(ctx, account, client, sync.LastSuccessAt)
	default:
		return fmt.Errorf("unknown sync type %q", sync.SyncType)
	}
}

// syncDevices 同步设备并补齐本地设备。
func (s *Service) syncDevices(ctx context.Context, account *model.Account, client providerClient) error {
	machines, err := client.Machines(ctx)
	if err != nil {
		return err
	}
	now := s.now()
	for _, machine := range machines {
		online := "offline"
		if machine.Status == 1 {
			online = "online"
		}
		mapping, err := s.repo.MappingByMachine(ctx, account.ID, machine.MachineNum)
		if err != nil {
			return err
		}
		if mapping == nil {
			deviceID, err := s.createDevice(ctx, account.MerchantID, machine.ID, machine.MachineNum, machine.AddressName, online)
			if err != nil {
				return err
			}
			mapping = &model.DeviceMapping{
				AccountID: account.ID, DeviceID: deviceID, MachineNum: machine.MachineNum,
			}
		}
		mapping.MachineID = machine.ID
		mapping.AddressID = machine.AddressID
		mapping.AddressName = machine.AddressName
		mapping.Address = machine.Address
		mapping.OnlineStatus = online
		mapping.LastSyncedAt = &now
		if err := s.repo.SaveMapping(ctx, mapping); err != nil {
			return err
		}
		if err := s.repo.UpdateDeviceOnlineStatus(ctx, mapping.DeviceID, online); err != nil {
			return err
		}
	}
	return nil
}

// createDevice 在事务内分配 MID 并写入 wm_device。
func (s *Service) createDevice(ctx context.Context, merchantID, providerDeviceID uint64, machineNum, name, online string) (uint64, error) {
	if name == "" {
		name = "彩云卷设备"
	}
	var deviceID uint64
	err := s.identity.Transaction(ctx, func(tx *identityrepo.Repository) error {
		seq, err := tx.NextMIDSequence(ctx)
		if err != nil {
			return err
		}
		dev := &identitymodel.DeviceInsert{
			MerchantID:       merchantID,
			ShopID:           0,
			Mid:              fmt.Sprintf("CYJ6%05d", seq),
			DeviceName:       name,
			DeviceType:       model.ProviderCodeCaiyunjuan,
			ProviderCode:     model.ProviderCodeCaiyunjuan,
			ProviderMID:      machineNum,
			ProviderDeviceID: fmt.Sprintf("%d", providerDeviceID),
			OnlineStatus:     online,
			Status:           "active",
		}
		if err := tx.CreateDevice(ctx, dev); err != nil {
			return err
		}
		deviceID = dev.ID
		return nil
	})
	if err != nil {
		s.log.Error("create device failed", zap.String("machine_num", machineNum), zap.Error(err))
	}
	return deviceID, err
}

// syncBoxes 全量同步货道。
func (s *Service) syncBoxes(ctx context.Context, account *model.Account, client providerClient) error {
	mappings, err := s.allMappings(ctx, account.ID)
	if err != nil {
		return err
	}
	now := s.now()
	for _, m := range mappings {
		for page := 1; page <= syncMaxPages; page++ {
			result, err := client.Boxes(ctx, m.MachineNum, page, syncPageSize)
			if err != nil {
				return err
			}
			rows := make([]model.DeviceBox, 0, len(result.Items))
			for _, b := range result.Items {
				boxID := b.ID
				rows = append(rows, model.DeviceBox{
					DeviceID: m.DeviceID, TemplateID: 0, BoxNumber: b.BoxNum, BoxID: &boxID,
					Title: b.Title, ImgURL: b.ImgURL, Price: b.Price, Cost: b.Cost,
					Remainder: b.Remainder, MaxSize: b.MaxSize, Sort: b.Sort,
					IsBad: boolToInt(b.IsBad), BoxStatus: b.Status, LastSyncedAt: &now,
				})
			}
			if err := s.repo.UpsertBoxes(ctx, rows); err != nil {
				return err
			}
			if len(result.Items) < syncPageSize {
				break
			}
		}
	}
	return nil
}

// syncArgs 全量覆盖设备参数。
func (s *Service) syncArgs(ctx context.Context, account *model.Account, client providerClient) error {
	mappings, err := s.allMappings(ctx, account.ID)
	if err != nil {
		return err
	}
	now := s.now()
	for _, m := range mappings {
		groups, err := client.Args(ctx, m.MachineNum)
		if err != nil {
			return err
		}
		rows := make([]model.DeviceArg, 0)
		for _, g := range groups {
			for _, a := range g.Args {
				rows = append(rows, model.DeviceArg{
					AccountID: account.ID, DeviceID: m.DeviceID, MachineNum: m.MachineNum,
					ArgID: a.ID, TypeID: g.TypeID, TypeName: g.TypeName, TypeCode: g.TypeCode,
					TypeSort: g.TypeSort, FieldName: a.FieldName, FieldText: a.FieldText,
					FieldValue: a.FieldValue, LastSyncedAt: &now,
				})
			}
		}
		if err := s.repo.ReplaceArgs(ctx, m.DeviceID, rows); err != nil {
			return err
		}
	}
	return nil
}

// syncProducts 同步商品。
func (s *Service) syncProducts(ctx context.Context, account *model.Account, client providerClient) error {
	now := s.now()
	for page := 1; page <= syncMaxPages; page++ {
		result, err := client.Products(ctx, page, syncPageSize)
		if err != nil {
			return err
		}
		rows := make([]model.Product, 0, len(result.Items))
		for _, p := range result.Items {
			rows = append(rows, model.Product{
				AccountID: account.ID, ProductID: p.ID, Title: p.Title, ImgURL: p.ImgURL,
				SellPrice: p.SellPrice, CostPrice: p.CostPrice, Stock: p.Stock, Sort: p.Sort,
				ProductType: p.ProductType, ProductTypeID: p.ProductTypeID, LastSyncedAt: &now,
			})
		}
		if err := s.repo.UpsertProducts(ctx, rows); err != nil {
			return err
		}
		if len(result.Items) < syncPageSize {
			break
		}
	}
	return nil
}

// syncOrders 同步订单（窗口：上次成功前 10 分钟 ~ 现在，首次取 24 小时）。
func (s *Service) syncOrders(ctx context.Context, account *model.Account, client providerClient, lastSuccess *time.Time) error {
	begin, end := syncWindow(lastSuccess, s.now(), 24*time.Hour)
	devices := s.deviceIndex(ctx, account.ID)
	now := s.now()
	for page := 1; page <= syncMaxPages; page++ {
		result, err := client.Orders(ctx, orderQuery(begin, end, page))
		if err != nil {
			return err
		}
		for _, o := range result.Items {
			payTime := o.PayTime
			var payPtr *time.Time
			if !payTime.IsZero() {
				payPtr = &payTime
			}
			order := &model.Order{
				AccountID: account.ID, DeviceID: devices[o.MachineNum], OrderID: o.ID,
				OrderNo: o.OrderNo, MachineNum: o.MachineNum, AddressID: o.AddressID,
				Amount: o.Amount, ItemCount: o.Count, Payway: o.Payway, PayTime: payPtr,
				LastSyncedAt: &now, ProviderRawData: o.RawData,
			}
			items := make([]model.OrderItem, 0, len(o.Items))
			for i, it := range o.Items {
				items = append(items, model.OrderItem{Seq: i + 1, Title: it.Title, SellPrice: it.SellPrice, Count: it.Count})
			}
			if err := s.repo.UpsertOrder(ctx, order, items); err != nil {
				return err
			}
		}
		if len(result.Items) < syncPageSize {
			break
		}
	}
	return nil
}

// syncIncomes 同步收益。
func (s *Service) syncIncomes(ctx context.Context, account *model.Account, client providerClient, lastSuccess *time.Time) error {
	begin, end := syncWindow(lastSuccess, s.now(), 24*time.Hour)
	devices := s.deviceIndex(ctx, account.ID)
	now := s.now()
	for page := 1; page <= syncMaxPages; page++ {
		result, err := client.Incomes(ctx, incomeQuery(begin, end, page))
		if err != nil {
			return err
		}
		rows := make([]model.Income, 0, len(result.Items))
		for _, in := range result.Items {
			rows = append(rows, model.Income{
				AccountID: account.ID, DeviceID: devices[in.MachineNum], MachineNum: in.MachineNum,
				MachineType: in.MachineType, AddressName: in.AddressName, GroupTime: in.GroupTime,
				Amount: in.Amount, Cost: in.Cost, Profit: in.Profit, BankCardAmount: in.BankCardAmount,
				CashAmount: in.CashAmount, RefundAmount: in.RefundAmount, CoinAmount: in.CoinAmount,
				OnlineAmount: in.OnlineAmount, LastSyncedAt: &now,
			})
		}
		if err := s.repo.UpsertIncome(ctx, rows); err != nil {
			return err
		}
		if len(result.Items) < syncPageSize {
			break
		}
	}
	return nil
}

// syncFaults 同步故障（厂商仅支持最近 7 天）。
func (s *Service) syncFaults(ctx context.Context, account *model.Account, client providerClient, lastSuccess *time.Time) error {
	begin, end := syncWindow(lastSuccess, s.now(), 7*24*time.Hour)
	if min := end.Add(-faultMaxLookback); begin.Before(min) {
		begin = min
	}
	devices := s.deviceIndex(ctx, account.ID)
	now := s.now()
	rows := make([]model.Fault, 0)
	for machineNum, deviceID := range devices {
		faults, err := client.Faults(ctx, faultQuery(begin, end, machineNum))
		if err != nil {
			return err
		}
		for _, f := range faults {
			rows = append(rows, model.Fault{
				AccountID: account.ID, DeviceID: deviceID, MachineNum: f.MachineNum, BoxNum: f.BoxNum,
				FaultType: f.FaultType, FaultTypeText: f.FaultTypeText, FaultTypeTextEn: f.FaultTypeTextEn,
				ContentTime: f.ContentTime, LastSyncedAt: &now,
			})
		}
	}
	return s.repo.UpsertFaults(ctx, rows)
}

// allMappings 账号下全部设备映射。
func (s *Service) allMappings(ctx context.Context, accountID uint64) ([]model.DeviceMapping, error) {
	rows, _, err := s.repo.ListMappings(ctx, accountID, model.DeviceQuery{Page: 1, Size: syncPageLimit})
	if err != nil {
		return nil, err
	}
	out := make([]model.DeviceMapping, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.DeviceMapping)
	}
	return out, nil
}

// deviceIndex machine_num -> device_id。
func (s *Service) deviceIndex(ctx context.Context, accountID uint64) map[string]uint64 {
	index := map[string]uint64{}
	mappings, err := s.allMappings(ctx, accountID)
	if err != nil {
		return index
	}
	for _, m := range mappings {
		index[m.MachineNum] = m.DeviceID
	}
	return index
}

// syncWindow 计算同步窗口：上次成功前 10 分钟到当前，首次取 fallback。
func syncWindow(lastSuccess *time.Time, now time.Time, fallback time.Duration) (time.Time, time.Time) {
	end := now
	if lastSuccess != nil && !lastSuccess.IsZero() {
		begin := lastSuccess.Add(-10 * time.Minute)
		if end.Sub(begin) > fallback {
			begin = end.Add(-fallback)
		}
		return begin, end
	}
	return end.Add(-fallback), end
}

func truncate(msg string) string {
	if len(msg) > 1000 {
		return msg[:1000]
	}
	return msg
}

func boolToInt(v bool) int {
	if v {
		return 1
	}
	return 0
}
