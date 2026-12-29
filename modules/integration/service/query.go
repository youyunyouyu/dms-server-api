package service

import (
	"context"
	"time"

	"dms-server-api/modules/integration/model"
)

// ResolveDeviceID 把对外 MID 解析为设备 ID，并校验属于当前商家账号。
func (s *Service) ResolveDeviceID(ctx context.Context, merchantID, accountID uint64, mid string) (uint64, error) {
	a, err := s.activeAccount(ctx, merchantID, accountID)
	if err != nil {
		return 0, err
	}
	d, err := s.repo.DeviceByMid(ctx, mid)
	if err != nil {
		return 0, err
	}
	if d == nil {
		return 0, ErrDeviceNotFound
	}
	if _, err := s.mappingOf(ctx, a.ID, d.ID); err != nil {
		return 0, err
	}
	return d.ID, nil
}

// ListDevices 商家账号下设备分页。
func (s *Service) ListDevices(ctx context.Context, merchantID, accountID uint64, q model.DeviceQuery) (*model.DevicePage, error) {
	a, err := s.activeAccount(ctx, merchantID, accountID)
	if err != nil {
		return nil, err
	}
	if q.Page <= 0 {
		q.Page = 1
	}
	if q.Size <= 0 || q.Size > 100 {
		q.Size = 20
	}
	rows, total, err := s.repo.ListMappings(ctx, a.ID, q)
	if err != nil {
		return nil, err
	}
	items := make([]model.DeviceItem, 0, len(rows))
	for _, r := range rows {
		items = append(items, model.DeviceItem{
			DeviceID:     r.DeviceID,
			DeviceName:   r.DeviceName,
			Mid:          r.Mid,
			OnlineStatus: r.OnlineStatus,
			AddressID:    r.AddressID,
			AddressName:  r.AddressName,
			Address:      r.Address,
			LastSyncedAt: r.LastSyncedAt,
		})
	}
	return &model.DevicePage{Items: items, Total: total, Page: q.Page, Size: q.Size}, nil
}

// GetDevice 设备详情。
func (s *Service) GetDevice(ctx context.Context, merchantID, accountID, deviceID uint64) (*model.DeviceItem, error) {
	a, err := s.activeAccount(ctx, merchantID, accountID)
	if err != nil {
		return nil, err
	}
	m, err := s.mappingOf(ctx, a.ID, deviceID)
	if err != nil {
		return nil, err
	}
	item := &model.DeviceItem{
		DeviceID:     m.DeviceID,
		OnlineStatus: m.OnlineStatus,
		AddressID:    m.AddressID,
		AddressName:  m.AddressName,
		Address:      m.Address,
		LastSyncedAt: m.LastSyncedAt,
	}
	if d, err := s.repo.DeviceByID(ctx, m.DeviceID); err == nil && d != nil {
		item.DeviceName = d.DeviceName
		item.Mid = d.Mid
	}
	return item, nil
}

// ListBoxes 设备货道。
func (s *Service) ListBoxes(ctx context.Context, merchantID, accountID, deviceID uint64) ([]model.BoxItem, error) {
	a, err := s.activeAccount(ctx, merchantID, accountID)
	if err != nil {
		return nil, err
	}
	if _, err := s.mappingOf(ctx, a.ID, deviceID); err != nil {
		return nil, err
	}
	boxes, err := s.repo.ListBoxes(ctx, deviceID)
	if err != nil {
		return nil, err
	}
	out := make([]model.BoxItem, 0, len(boxes))
	for _, b := range boxes {
		out = append(out, model.BoxItem{
			BoxNumber: b.BoxNumber, Title: b.Title, ImgURL: b.ImgURL, Sort: b.Sort,
			Price: b.Price, Cost: b.Cost, Remainder: b.Remainder, MaxSize: b.MaxSize,
			Status: b.BoxStatus, IsBad: b.IsBad,
		})
	}
	return out, nil
}

// ListArgs 设备参数（按类型分组）。
func (s *Service) ListArgs(ctx context.Context, merchantID, accountID, deviceID uint64) ([]model.ArgGroupItem, error) {
	a, err := s.activeAccount(ctx, merchantID, accountID)
	if err != nil {
		return nil, err
	}
	if _, err := s.mappingOf(ctx, a.ID, deviceID); err != nil {
		return nil, err
	}
	args, err := s.repo.ListArgs(ctx, deviceID)
	if err != nil {
		return nil, err
	}
	groups := make([]model.ArgGroupItem, 0)
	index := map[string]int{}
	for _, arg := range args {
		key := arg.TypeCode + "|" + arg.TypeName
		idx, ok := index[key]
		if !ok {
			groups = append(groups, model.ArgGroupItem{
				TypeName: arg.TypeName, TypeCode: arg.TypeCode, TypeSort: arg.TypeSort,
			})
			idx = len(groups) - 1
			index[key] = idx
		}
		groups[idx].Args = append(groups[idx].Args, model.ArgItem{
			ArgID: arg.ArgID, FieldName: arg.FieldName, FieldText: arg.FieldText, FieldValue: arg.FieldValue,
		})
	}
	return groups, nil
}

// ListProducts 商品分页（厂商商品为账号级，不区分设备）。
func (s *Service) ListProducts(ctx context.Context, merchantID, accountID uint64, page, size int) ([]model.ProductItem, int64, error) {
	a, err := s.activeAccount(ctx, merchantID, accountID)
	if err != nil {
		return nil, 0, err
	}
	if page <= 0 {
		page = 1
	}
	if size <= 0 || size > 100 {
		size = 20
	}
	rows, total, err := s.repo.ListProducts(ctx, a.ID, page, size)
	if err != nil {
		return nil, 0, err
	}
	items := make([]model.ProductItem, 0, len(rows))
	for _, p := range rows {
		items = append(items, model.ProductItem{
			ProductID: p.ProductID, Title: p.Title, ImgURL: p.ImgURL, SellPrice: p.SellPrice,
			CostPrice: p.CostPrice, Stock: p.Stock, Sort: p.Sort, ProductType: p.ProductType,
		})
	}
	return items, total, nil
}

// ListOrders 订单分页（deviceID=0 表示账号全部设备）。
func (s *Service) ListOrders(ctx context.Context, merchantID, accountID, deviceID uint64, page, size int) ([]model.OrderItemView, int64, error) {
	a, err := s.activeAccount(ctx, merchantID, accountID)
	if err != nil {
		return nil, 0, err
	}
	if deviceID > 0 {
		if _, err := s.mappingOf(ctx, a.ID, deviceID); err != nil {
			return nil, 0, err
		}
	}
	if page <= 0 {
		page = 1
	}
	if size <= 0 || size > 100 {
		size = 20
	}
	rows, total, err := s.repo.ListOrders(ctx, a.ID, deviceID, page, size)
	if err != nil {
		return nil, 0, err
	}
	ids := make([]uint64, 0, len(rows))
	for _, o := range rows {
		ids = append(ids, o.ID)
	}
	lineRows, err := s.repo.ListOrderItems(ctx, ids)
	if err != nil {
		return nil, 0, err
	}
	lines := map[uint64][]model.OrderProduct{}
	for _, l := range lineRows {
		lines[l.OrderID] = append(lines[l.OrderID], model.OrderProduct{
			Title: l.Title, SellPrice: l.SellPrice, Count: l.Count,
		})
	}
	items := make([]model.OrderItemView, 0, len(rows))
	for _, o := range rows {
		products := lines[o.ID]
		if products == nil {
			products = []model.OrderProduct{}
		}
		items = append(items, model.OrderItemView{
			OrderID: o.OrderID, OrderNo: o.OrderNo, DeviceID: o.DeviceID, Amount: o.Amount,
			ItemCount: o.ItemCount, Payway: o.Payway, PayTime: o.PayTime, Products: products,
		})
	}
	return items, total, nil
}

// ListIncomes 收益列表（默认最近 24 小时）。
func (s *Service) ListIncomes(ctx context.Context, merchantID, accountID, deviceID uint64, begin, end time.Time) ([]model.IncomeItemView, error) {
	a, err := s.activeAccount(ctx, merchantID, accountID)
	if err != nil {
		return nil, err
	}
	if deviceID > 0 {
		if _, err := s.mappingOf(ctx, a.ID, deviceID); err != nil {
			return nil, err
		}
	}
	begin, end = defaultWindow(begin, end, s.now())
	rows, err := s.repo.ListIncomes(ctx, a.ID, deviceID, begin, end)
	if err != nil {
		return nil, err
	}
	items := make([]model.IncomeItemView, 0, len(rows))
	for _, r := range rows {
		items = append(items, model.IncomeItemView{
			DeviceID: r.DeviceID, AddressName: r.AddressName, MachineType: r.MachineType,
			GroupTime: r.GroupTime, Amount: r.Amount, Cost: r.Cost, Profit: r.Profit,
			BankCardAmount: r.BankCardAmount, CashAmount: r.CashAmount, RefundAmount: r.RefundAmount,
			CoinAmount: r.CoinAmount, OnlineAmount: r.OnlineAmount,
		})
	}
	return items, nil
}

// ListFaults 故障列表（默认最近 7 天）。
func (s *Service) ListFaults(ctx context.Context, merchantID, accountID, deviceID uint64, begin, end time.Time) ([]model.FaultItemView, error) {
	a, err := s.activeAccount(ctx, merchantID, accountID)
	if err != nil {
		return nil, err
	}
	if deviceID > 0 {
		if _, err := s.mappingOf(ctx, a.ID, deviceID); err != nil {
			return nil, err
		}
	}
	now := s.now()
	if end.IsZero() {
		end = now
	}
	if begin.IsZero() {
		begin = end.AddDate(0, 0, -7)
	}
	rows, err := s.repo.ListFaults(ctx, a.ID, deviceID, begin, end)
	if err != nil {
		return nil, err
	}
	items := make([]model.FaultItemView, 0, len(rows))
	for _, r := range rows {
		items = append(items, model.FaultItemView{
			DeviceID: r.DeviceID, BoxNum: r.BoxNum, FaultType: r.FaultType,
			FaultTypeText: r.FaultTypeText, FaultTypeTextEn: r.FaultTypeTextEn, ContentTime: r.ContentTime,
		})
	}
	return items, nil
}

// ListCommands 设备命令流水。
func (s *Service) ListCommands(ctx context.Context, merchantID, accountID, deviceID uint64, limit int) ([]model.CommandItemView, error) {
	a, err := s.activeAccount(ctx, merchantID, accountID)
	if err != nil {
		return nil, err
	}
	if _, err := s.mappingOf(ctx, a.ID, deviceID); err != nil {
		return nil, err
	}
	rows, err := s.repo.CommandsByDevice(ctx, deviceID, limit)
	if err != nil {
		return nil, err
	}
	items := make([]model.CommandItemView, 0, len(rows))
	for _, c := range rows {
		msg := ""
		if c.ErrorMessage != nil {
			msg = *c.ErrorMessage
		}
		items = append(items, model.CommandItemView{
			ID: c.ID, Action: c.Action, Status: c.Status, ErrorMessage: msg,
			CreatedAt: c.CreatedAt, FinishedAt: c.FinishedAt,
		})
	}
	return items, nil
}

// defaultWindow 未传时间时取最近 24 小时。
func defaultWindow(begin, end, now time.Time) (time.Time, time.Time) {
	if end.IsZero() {
		end = now
	}
	if begin.IsZero() {
		begin = end.Add(-24 * time.Hour)
	}
	return begin, end
}
