// Package repository 封装第三方设备接入模块的数据访问。
//
// 约定：
//   - 所有查询强制带 account_id，商家隔离在 service 层先解析出 account_id；
//   - 第三方表按业务唯一键幂等 upsert，重复同步不产生脏数据。
package repository

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	devicemodel "dms-server-api/modules/device/model"
	"dms-server-api/modules/integration/model"
)

// ErrUnavailable DB 未初始化。
var ErrUnavailable = errors.New("integration repository is unavailable")

// Repository 第三方设备接入数据访问。
type Repository struct {
	db *gorm.DB
}

// New 构造 Repository。
func New(db *gorm.DB) *Repository { return &Repository{db: db} }

func (r *Repository) DB() *gorm.DB { return r.db }

// ============================================================================
// 厂商 / 账号
// ============================================================================

// ProviderByCode 按厂商编码查询。
func (r *Repository) ProviderByCode(ctx context.Context, code string) (*model.Provider, error) {
	if r == nil || r.db == nil {
		return nil, ErrUnavailable
	}
	var p model.Provider
	if err := r.db.WithContext(ctx).Where("provider_code = ?", code).First(&p).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &p, nil
}

// ActiveAccountByMerchant 查商家在某厂商下的有效绑定。
func (r *Repository) ActiveAccountByMerchant(ctx context.Context, providerID, merchantID uint64) (*model.Account, error) {
	if r == nil || r.db == nil {
		return nil, ErrUnavailable
	}
	var a model.Account
	err := r.db.WithContext(ctx).
		Where("provider_id = ? AND merchant_id = ? AND deleted_at = 0 AND status = ?", providerID, merchantID, model.AccountStatusActive).
		First(&a).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

// AccountByID 按主键查询有效绑定。
func (r *Repository) AccountByID(ctx context.Context, id uint64) (*model.Account, error) {
	if r == nil || r.db == nil {
		return nil, ErrUnavailable
	}
	var a model.Account
	err := r.db.WithContext(ctx).Where("id = ? AND deleted_at = 0", id).First(&a).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

// AccountByProviderAccountID 回调按厂商账号 ID 反查绑定。
func (r *Repository) AccountByProviderAccountID(ctx context.Context, providerID, accountID uint64) (*model.Account, error) {
	if r == nil || r.db == nil {
		return nil, ErrUnavailable
	}
	var a model.Account
	err := r.db.WithContext(ctx).
		Where("provider_id = ? AND account_id = ? AND deleted_at = 0 AND status = ?", providerID, accountID, model.AccountStatusActive).
		First(&a).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

// CreateAccount 新建绑定。
func (r *Repository) CreateAccount(ctx context.Context, a *model.Account) error {
	if r == nil || r.db == nil {
		return ErrUnavailable
	}
	return r.db.WithContext(ctx).Create(a).Error
}

// UnbindAccount 解绑：写 deleted_at 释放唯一键，保留历史数据。
func (r *Repository) UnbindAccount(ctx context.Context, id uint64, now time.Time) error {
	if r == nil || r.db == nil {
		return ErrUnavailable
	}
	return r.db.WithContext(ctx).Model(&model.Account{}).
		Where("id = ? AND deleted_at = 0", id).
		Updates(map[string]any{
			"status":     model.AccountStatusUnbound,
			"deleted_at": now.Unix(),
			"unbound_at": now,
		}).Error
}

// ActiveAccounts 全部有效绑定，供 worker 调度。
func (r *Repository) ActiveAccounts(ctx context.Context) ([]model.Account, error) {
	if r == nil || r.db == nil {
		return nil, ErrUnavailable
	}
	var out []model.Account
	if err := r.db.WithContext(ctx).
		Where("deleted_at = 0 AND status = ?", model.AccountStatusActive).
		Find(&out).Error; err != nil {
		return nil, err
	}
	return out, nil
}

// ============================================================================
// 同步调度
// ============================================================================

// CreateSyncs 为账号初始化全部同步类型（已存在则忽略）。
func (r *Repository) CreateSyncs(ctx context.Context, accountID uint64) error {
	if r == nil || r.db == nil {
		return ErrUnavailable
	}
	now := time.Now()
	rows := make([]model.Sync, 0, len(model.SyncTypes))
	for _, t := range model.SyncTypes {
		rows = append(rows, model.Sync{
			AccountID:       accountID,
			SyncType:        t,
			Status:          model.SyncStatusPending,
			IntervalSeconds: model.SyncInterval(t),
			NextRunAt:       now,
		})
	}
	return r.db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&rows).Error
}

// DueSyncs 取到期且未被锁定的同步任务。
func (r *Repository) DueSyncs(ctx context.Context, now time.Time, limit int) ([]model.Sync, error) {
	if r == nil || r.db == nil {
		return nil, ErrUnavailable
	}
	var out []model.Sync
	err := r.db.WithContext(ctx).
		Where("status <> ? AND next_run_at <= ? AND (locked_until IS NULL OR locked_until < ?)", model.SyncStatusPaused, now, now).
		Order("next_run_at").
		Limit(limit).
		Find(&out).Error
	return out, err
}

// ClaimSync 抢占同步任务，返回是否抢占成功。
func (r *Repository) ClaimSync(ctx context.Context, id uint64, owner string, until time.Time) (bool, error) {
	if r == nil || r.db == nil {
		return false, ErrUnavailable
	}
	res := r.db.WithContext(ctx).Model(&model.Sync{}).
		Where("id = ? AND (locked_until IS NULL OR locked_until < ?)", id, time.Now()).
		Updates(map[string]any{
			"status":       model.SyncStatusRunning,
			"lock_owner":   owner,
			"locked_until": until,
			"last_run_at":  time.Now(),
		})
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected > 0, nil
}

// CompleteSync 结束同步任务并安排下次运行。
func (r *Repository) CompleteSync(ctx context.Context, id uint64, status string, cursor []byte, nextRun time.Time, errMsg string) error {
	if r == nil || r.db == nil {
		return ErrUnavailable
	}
	updates := map[string]any{
		"status":       status,
		"locked_until": nil,
		"lock_owner":   "",
		"next_run_at":  nextRun,
		"last_error":   errMsg,
	}
	if cursor != nil {
		updates["cursor_json"] = cursor
	}
	if status == model.SyncStatusSuccess {
		updates["last_success_at"] = time.Now()
		updates["consecutive_failures"] = 0
		return r.db.WithContext(ctx).Model(&model.Sync{}).Where("id = ?", id).Updates(updates).Error
	}
	updates["consecutive_failures"] = gorm.Expr("consecutive_failures + 1")
	return r.db.WithContext(ctx).Model(&model.Sync{}).Where("id = ?", id).UpdateColumns(updates).Error
}

// ============================================================================
// 设备映射 / 设备
// ============================================================================

// MappingByMachine 按厂商机器编号查映射。
func (r *Repository) MappingByMachine(ctx context.Context, accountID uint64, machineNum string) (*model.DeviceMapping, error) {
	if r == nil || r.db == nil {
		return nil, ErrUnavailable
	}
	var m model.DeviceMapping
	err := r.db.WithContext(ctx).
		Where("account_id = ? AND machine_num = ? AND deleted_at = 0", accountID, machineNum).
		First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &m, nil
}

// MappingByMachineAny 回调场景：厂商不传账号，按机器编号反查映射与账号。
func (r *Repository) MappingByMachineAny(ctx context.Context, providerID uint64, machineNum string) (*model.DeviceMapping, *model.Account, error) {
	if r == nil || r.db == nil {
		return nil, nil, ErrUnavailable
	}
	var row struct {
		model.DeviceMapping
		AccountMerchantID uint64 `gorm:"column:account_merchant_id"`
	}
	err := r.db.WithContext(ctx).Table("wm_integration_device_mappings m").
		Joins("JOIN wm_integration_accounts a ON a.id = m.account_id").
		Where("m.machine_num = ? AND m.deleted_at = 0 AND a.deleted_at = 0 AND a.status = ? AND a.provider_id = ?",
			machineNum, model.AccountStatusActive, providerID).
		Select("m.*, a.merchant_id AS account_merchant_id").
		Scan(&row).Error
	if err != nil {
		return nil, nil, err
	}
	if row.ID == 0 {
		return nil, nil, nil
	}
	mapping := row.DeviceMapping
	account := &model.Account{ID: mapping.AccountID, MerchantID: row.AccountMerchantID}
	return &mapping, account, nil
}

// MappingByDevice 按本地设备查映射。
func (r *Repository) MappingByDevice(ctx context.Context, accountID, deviceID uint64) (*model.DeviceMapping, error) {
	if r == nil || r.db == nil {
		return nil, ErrUnavailable
	}
	var m model.DeviceMapping
	err := r.db.WithContext(ctx).
		Where("account_id = ? AND device_id = ? AND deleted_at = 0", accountID, deviceID).
		First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &m, nil
}

// SaveMapping 幂等写入映射（唯一键 account_id + machine_num）。
func (r *Repository) SaveMapping(ctx context.Context, m *model.DeviceMapping) error {
	if r == nil || r.db == nil {
		return ErrUnavailable
	}
	return r.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "account_id"}, {Name: "machine_num"}},
		DoUpdates: clause.AssignmentColumns([]string{
			"device_id", "machine_id", "address_id", "address_name", "address",
			"online_status", "last_synced_at", "provider_raw_data", "deleted_at",
		}),
	}).Create(m).Error
}

// MappingRow 设备映射 + 本地设备字段。
type MappingRow struct {
	model.DeviceMapping
	DeviceName   string `gorm:"column:device_name" json:"device_name"`
	Mid          string `gorm:"column:mid" json:"mid"`
	DeviceExists bool   `gorm:"column:device_exists" json:"device_exists"`
}

// ListMappings 商家账号下设备分页。
func (r *Repository) ListMappings(ctx context.Context, accountID uint64, q model.DeviceQuery) ([]MappingRow, int64, error) {
	if r == nil || r.db == nil {
		return nil, 0, ErrUnavailable
	}
	base := r.db.WithContext(ctx).Table("wm_integration_device_mappings m").
		Joins("LEFT JOIN wm_device d ON d.id = m.device_id AND d.deleted_at = 0").
		Where("m.account_id = ? AND m.deleted_at = 0", accountID)
	if q.OnlineStatus != "" {
		base = base.Where("m.online_status = ?", q.OnlineStatus)
	}
	if q.Keyword != "" {
		like := "%" + q.Keyword + "%"
		base = base.Where("(m.address_name LIKE ? OR m.address LIKE ? OR d.device_name LIKE ? OR d.mid LIKE ?)", like, like, like, like)
	}
	var total int64
	if err := base.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []MappingRow
	err := base.Select("m.*, d.device_name, d.mid, (d.id IS NOT NULL) AS device_exists").
		Order("m.id DESC").
		Offset((q.Page - 1) * q.Size).Limit(q.Size).
		Scan(&rows).Error
	return rows, total, err
}

// DeviceByID 查询本地设备（含品牌设备字段）。
func (r *Repository) DeviceByID(ctx context.Context, id uint64) (*devicemodel.Device, error) {
	if r == nil || r.db == nil {
		return nil, ErrUnavailable
	}
	var d devicemodel.Device
	err := r.db.WithContext(ctx).Where("id = ? AND deleted_at = 0", id).First(&d).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &d, nil
}

// DeviceByMid 按对外 MID 查询本地设备。
func (r *Repository) DeviceByMid(ctx context.Context, mid string) (*devicemodel.Device, error) {
	if r == nil || r.db == nil {
		return nil, ErrUnavailable
	}
	var d devicemodel.Device
	err := r.db.WithContext(ctx).Where("mid = ? AND deleted_at = 0", mid).First(&d).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &d, nil
}

// CreateDevice 新建本地设备，跳过可空日期列避免写入零值日期。
func (r *Repository) CreateDevice(ctx context.Context, tx *gorm.DB, d *devicemodel.Device) error {
	db := r.db
	if tx != nil {
		db = tx
	}
	if db == nil {
		return ErrUnavailable
	}
	return db.WithContext(ctx).
		Omit("ProductionDate", "InstallDate", "WarrantyEndDate", "LastHeartbeatAt").
		Create(d).Error
}

// UpdateDeviceOnlineStatus 回写设备在线状态。
func (r *Repository) UpdateDeviceOnlineStatus(ctx context.Context, deviceID uint64, onlineStatus string) error {
	if r == nil || r.db == nil {
		return ErrUnavailable
	}
	return r.db.WithContext(ctx).Model(&devicemodel.Device{}).
		Where("id = ?", deviceID).Update("online_status", onlineStatus).Error
}

// ============================================================================
// 货道
// ============================================================================

// UpsertBoxes 幂等写入货道（唯一键 device_id + box_id）。
func (r *Repository) UpsertBoxes(ctx context.Context, boxes []model.DeviceBox) error {
	if r == nil || r.db == nil {
		return ErrUnavailable
	}
	if len(boxes) == 0 {
		return nil
	}
	return r.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "device_id"}, {Name: "box_id"}},
		DoUpdates: clause.AssignmentColumns([]string{
			"box_number", "title", "img_url", "price", "cost", "remainder", "max_size",
			"sort", "is_bad", "box_status", "last_synced_at", "provider_raw_data",
		}),
	}).Create(&boxes).Error
}

// ListBoxes 设备货道列表。
func (r *Repository) ListBoxes(ctx context.Context, deviceID uint64) ([]model.DeviceBox, error) {
	if r == nil || r.db == nil {
		return nil, ErrUnavailable
	}
	var out []model.DeviceBox
	err := r.db.WithContext(ctx).Where("device_id = ?", deviceID).Order("sort, box_number").Find(&out).Error
	return out, err
}

// ============================================================================
// 参数
// ============================================================================

// ReplaceArgs 全量覆盖设备参数（按 device_id）。
func (r *Repository) ReplaceArgs(ctx context.Context, deviceID uint64, args []model.DeviceArg) error {
	if r == nil || r.db == nil {
		return ErrUnavailable
	}
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("device_id = ?", deviceID).Delete(&model.DeviceArg{}).Error; err != nil {
			return err
		}
		if len(args) == 0 {
			return nil
		}
		return tx.Create(&args).Error
	})
}

// ListArgs 设备参数列表。
func (r *Repository) ListArgs(ctx context.Context, deviceID uint64) ([]model.DeviceArg, error) {
	if r == nil || r.db == nil {
		return nil, ErrUnavailable
	}
	var out []model.DeviceArg
	err := r.db.WithContext(ctx).Where("device_id = ?", deviceID).Order("type_sort, arg_id").Find(&out).Error
	return out, err
}

// ============================================================================
// 商品 / 订单 / 收益 / 故障
// ============================================================================

// UpsertProducts 商品幂等写入。
func (r *Repository) UpsertProducts(ctx context.Context, products []model.Product) error {
	if r == nil || r.db == nil {
		return ErrUnavailable
	}
	if len(products) == 0 {
		return nil
	}
	return r.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "account_id"}, {Name: "product_id"}},
		DoUpdates: clause.AssignmentColumns([]string{
			"title", "img_url", "sell_price", "cost_price", "stock", "sort",
			"product_type", "product_type_id", "last_synced_at", "provider_raw_data",
		}),
	}).Create(&products).Error
}

// ListProducts 商品分页。
func (r *Repository) ListProducts(ctx context.Context, accountID uint64, page, size int) ([]model.Product, int64, error) {
	if r == nil || r.db == nil {
		return nil, 0, ErrUnavailable
	}
	base := r.db.WithContext(ctx).Model(&model.Product{}).Where("account_id = ? AND deleted_at = 0", accountID)
	var total int64
	if err := base.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var out []model.Product
	err := base.Order("sort, product_id").Offset((page - 1) * size).Limit(size).Find(&out).Error
	return out, total, err
}

// UpsertOrder 订单幂等写入并覆盖订单行。
func (r *Repository) UpsertOrder(ctx context.Context, o *model.Order, items []model.OrderItem) error {
	if r == nil || r.db == nil {
		return ErrUnavailable
	}
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "account_id"}, {Name: "order_id"}},
			DoUpdates: clause.AssignmentColumns([]string{
				"device_id", "order_no", "machine_num", "address_id", "amount",
				"item_count", "payway", "pay_time", "last_synced_at", "provider_raw_data", "deleted_at",
			}),
		}).Create(o).Error; err != nil {
			return err
		}
		var local model.Order
		if err := tx.Where("account_id = ? AND order_id = ?", o.AccountID, o.OrderID).First(&local).Error; err != nil {
			return err
		}
		if err := tx.Where("order_id = ?", local.ID).Delete(&model.OrderItem{}).Error; err != nil {
			return err
		}
		if len(items) == 0 {
			return nil
		}
		for i := range items {
			items[i].OrderID = local.ID
			items[i].AccountID = o.AccountID
		}
		return tx.Create(&items).Error
	})
}

// ListOrders 订单分页（recent first）。
func (r *Repository) ListOrders(ctx context.Context, accountID, deviceID uint64, page, size int) ([]model.Order, int64, error) {
	if r == nil || r.db == nil {
		return nil, 0, ErrUnavailable
	}
	base := r.db.WithContext(ctx).Model(&model.Order{}).Where("account_id = ? AND deleted_at = 0", accountID)
	if deviceID > 0 {
		base = base.Where("device_id = ?", deviceID)
	}
	var total int64
	if err := base.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var out []model.Order
	err := base.Order("pay_time DESC, id DESC").Offset((page - 1) * size).Limit(size).Find(&out).Error
	return out, total, err
}

// ListOrderItems 批量取订单行。
func (r *Repository) ListOrderItems(ctx context.Context, orderIDs []uint64) ([]model.OrderItem, error) {
	if r == nil || r.db == nil {
		return nil, ErrUnavailable
	}
	if len(orderIDs) == 0 {
		return nil, nil
	}
	var out []model.OrderItem
	err := r.db.WithContext(ctx).Where("order_id IN ?", orderIDs).Order("order_id, seq").Find(&out).Error
	return out, err
}

// UpsertIncome 收益幂等写入（唯一键 account_id + machine_num + group_time）。
func (r *Repository) UpsertIncome(ctx context.Context, incomes []model.Income) error {
	if r == nil || r.db == nil {
		return ErrUnavailable
	}
	if len(incomes) == 0 {
		return nil
	}
	return r.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "account_id"}, {Name: "machine_num"}, {Name: "group_time"}},
		DoUpdates: clause.AssignmentColumns([]string{
			"device_id", "machine_type", "address_name", "amount", "cost", "profit",
			"bank_card_amount", "cash_amount", "refund_amount", "coin_amount",
			"online_amount", "last_synced_at", "provider_raw_data",
		}),
	}).Create(&incomes).Error
}

// ListIncomes 收益列表。
func (r *Repository) ListIncomes(ctx context.Context, accountID, deviceID uint64, begin, end time.Time) ([]model.Income, error) {
	if r == nil || r.db == nil {
		return nil, ErrUnavailable
	}
	base := r.db.WithContext(ctx).Where("account_id = ? AND deleted_at = 0 AND group_time >= ? AND group_time <= ?", accountID, begin, end)
	if deviceID > 0 {
		base = base.Where("device_id = ?", deviceID)
	}
	var out []model.Income
	err := base.Order("group_time DESC").Limit(1000).Find(&out).Error
	return out, err
}

// UpsertFaults 故障幂等写入（业务键去重）。
func (r *Repository) UpsertFaults(ctx context.Context, faults []model.Fault) error {
	if r == nil || r.db == nil {
		return ErrUnavailable
	}
	if len(faults) == 0 {
		return nil
	}
	return r.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns: []clause.Column{
			{Name: "account_id"}, {Name: "machine_num"}, {Name: "box_num"},
			{Name: "fault_type"}, {Name: "content_time"},
		},
		DoUpdates: clause.AssignmentColumns([]string{
			"device_id", "fault_type_text", "fault_type_text_en", "last_synced_at", "provider_raw_data",
		}),
	}).Create(&faults).Error
}

// ListFaults 故障列表。
func (r *Repository) ListFaults(ctx context.Context, accountID, deviceID uint64, begin, end time.Time) ([]model.Fault, error) {
	if r == nil || r.db == nil {
		return nil, ErrUnavailable
	}
	base := r.db.WithContext(ctx).Where("account_id = ? AND deleted_at = 0 AND content_time >= ? AND content_time <= ?", accountID, begin, end)
	if deviceID > 0 {
		base = base.Where("device_id = ?", deviceID)
	}
	var out []model.Fault
	err := base.Order("content_time DESC").Limit(1000).Find(&out).Error
	return out, err
}

// ============================================================================
// 回调 / 命令
// ============================================================================

// InsertCallbackEvent 幂等落库，返回是否首次接收。
func (r *Repository) InsertCallbackEvent(ctx context.Context, e *model.CallbackEvent) (bool, error) {
	if r == nil || r.db == nil {
		return false, ErrUnavailable
	}
	res := r.db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(e)
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected > 0, nil
}

// UpdateCallbackEvent 回写处理结果。
func (r *Repository) UpdateCallbackEvent(ctx context.Context, id uint64, status string, commandID int64, errMsg string, processedAt time.Time) error {
	if r == nil || r.db == nil {
		return ErrUnavailable
	}
	return r.db.WithContext(ctx).Model(&model.CallbackEvent{}).Where("id = ?", id).Updates(map[string]any{
		"process_status": status,
		"command_id":     commandID,
		"error_message":  errMsg,
		"processed_at":   processedAt,
	}).Error
}

// CreateCommand 建命令（先落库再调厂商）。
func (r *Repository) CreateCommand(ctx context.Context, c *model.DeviceCommand) error {
	if r == nil || r.db == nil {
		return ErrUnavailable
	}
	return r.db.WithContext(ctx).Create(c).Error
}

// CommandByRequestID 回调用 requestId 关联命令。
func (r *Repository) CommandByRequestID(ctx context.Context, requestID string) (*model.DeviceCommand, error) {
	if r == nil || r.db == nil {
		return nil, ErrUnavailable
	}
	var c model.DeviceCommand
	err := r.db.WithContext(ctx).Where("request_id = ?", requestID).First(&c).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

// UpdateCommand 更新命令状态并写状态事件。
func (r *Repository) UpdateCommand(ctx context.Context, id uint64, from, to string, source string, result []byte, errMsg string, detail []byte) error {
	if r == nil || r.db == nil {
		return ErrUnavailable
	}
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		updates := map[string]any{"status": to, "result_payload": result, "error_message": errMsg}
		if to == model.CommandStatusSuccess || to == model.CommandStatusFailed || to == model.CommandStatusTimeout {
			updates["finished_at"] = time.Now()
		}
		if err := tx.Model(&model.DeviceCommand{}).Where("id = ?", id).Updates(updates).Error; err != nil {
			return err
		}
		return tx.Create(&model.CommandEvent{
			CommandID: int64(id), FromStatus: from, ToStatus: to, Source: source, Detail: detail,
		}).Error
	})
}

// CommandsByDevice 设备命令列表。
func (r *Repository) CommandsByDevice(ctx context.Context, deviceID uint64, limit int) ([]model.DeviceCommand, error) {
	if r == nil || r.db == nil {
		return nil, ErrUnavailable
	}
	var out []model.DeviceCommand
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	err := r.db.WithContext(ctx).Where("device_id = ?", deviceID).Order("id DESC").Limit(limit).Find(&out).Error
	return out, err
}

// DispatchedCommandsBefore 超时未回调的出货命令。
func (r *Repository) DispatchedCommandsBefore(ctx context.Context, before time.Time, limit int) ([]model.DeviceCommand, error) {
	if r == nil || r.db == nil {
		return nil, ErrUnavailable
	}
	var out []model.DeviceCommand
	err := r.db.WithContext(ctx).
		Where("status = ? AND created_at < ?", model.CommandStatusDispatched, before).
		Order("id").Limit(limit).Find(&out).Error
	return out, err
}
