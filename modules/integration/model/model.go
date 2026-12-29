// Package model 定义第三方设备接入模块的 GORM Model 与 API DTO。
//
// 决策：货道统一落 wm_device_box（不单独维护货道副本），第三方私有字段以
// provider_ 前缀或独立表承载；machine_num 绝不出现在对外响应中。
package model

import "time"

// Provider 厂商注册。
type Provider struct {
	ID           uint64    `gorm:"primarykey;column:id" json:"id"`
	ProviderCode string    `gorm:"column:provider_code;not null;size:32" json:"provider_code"`
	ProviderName string    `gorm:"column:provider_name;not null;size:64" json:"provider_name"`
	Status       string    `gorm:"column:status;not null;size:20" json:"status"`
	CreatedAt    time.Time `gorm:"column:created_at" json:"created_at"`
	UpdatedAt    time.Time `gorm:"column:updated_at" json:"updated_at"`
}

// TableName 厂商注册表。
func (Provider) TableName() string { return "wm_integration_providers" }

// ProviderCodeCaiyunjuan 彩云卷厂商编码。
const ProviderCodeCaiyunjuan = "caiyunjuan"

// Account 商家与厂商账号的绑定关系。
type Account struct {
	ID              uint64     `gorm:"primarykey;column:id" json:"id"`
	ProviderID      uint64     `gorm:"column:provider_id;not null" json:"provider_id"`
	MerchantID      uint64     `gorm:"column:merchant_id;not null" json:"merchant_id"`
	AccountID       uint64     `gorm:"column:account_id;not null" json:"account_id"`
	AppID           string     `gorm:"column:app_id;not null;size:64" json:"app_id"`
	AppSecretCipher string     `gorm:"column:app_secret_cipher;not null;size:512" json:"-"`
	AccountName     string     `gorm:"column:account_name;not null;size:128" json:"account_name"`
	Mobile          string     `gorm:"column:mobile;not null;size:32" json:"mobile"`
	Email           string     `gorm:"column:email;not null;size:128" json:"email"`
	Timezone        int        `gorm:"column:timezone;not null" json:"timezone"`
	Status          string     `gorm:"column:status;not null;size:20" json:"status"`
	BoundAt         *time.Time `gorm:"column:bound_at" json:"bound_at"`
	UnboundAt       *time.Time `gorm:"column:unbound_at" json:"unbound_at"`
	CreatedAt       time.Time  `gorm:"column:created_at" json:"created_at"`
	UpdatedAt       time.Time  `gorm:"column:updated_at" json:"updated_at"`
	DeletedAt       int64      `gorm:"column:deleted_at;not null" json:"deleted_at"`
}

// TableName 账号绑定表。
func (Account) TableName() string { return "wm_integration_accounts" }

// 账号状态。
const (
	AccountStatusActive   = "active"
	AccountStatusUnbound  = "unbound"
	AccountStatusDisabled = "disabled"
)

// Sync 同步进度与调度。
type Sync struct {
	ID                  uint64     `gorm:"primarykey;column:id" json:"id"`
	AccountID           uint64     `gorm:"column:account_id;not null" json:"account_id"`
	SyncType            string     `gorm:"column:sync_type;not null;size:32" json:"sync_type"`
	Status              string     `gorm:"column:status;not null;size:20" json:"status"`
	CursorJSON          []byte     `gorm:"column:cursor_json;type:json" json:"cursor_json"`
	IntervalSeconds     int        `gorm:"column:interval_seconds;not null" json:"interval_seconds"`
	LastRunAt           *time.Time `gorm:"column:last_run_at" json:"last_run_at"`
	LastSuccessAt       *time.Time `gorm:"column:last_success_at" json:"last_success_at"`
	NextRunAt           time.Time  `gorm:"column:next_run_at;not null" json:"next_run_at"`
	LockedUntil         *time.Time `gorm:"column:locked_until" json:"locked_until"`
	LockOwner           string     `gorm:"column:lock_owner;not null;size:64" json:"lock_owner"`
	ConsecutiveFailures int        `gorm:"column:consecutive_failures;not null" json:"consecutive_failures"`
	LastError           string     `gorm:"column:last_error;not null;size:1000" json:"last_error"`
	CreatedAt           time.Time  `gorm:"column:created_at" json:"created_at"`
	UpdatedAt           time.Time  `gorm:"column:updated_at" json:"updated_at"`
}

// TableName 同步进度表。
func (Sync) TableName() string { return "wm_integration_syncs" }

// 同步类型。
const (
	SyncTypeDevices  = "devices"
	SyncTypeBoxes    = "boxes"
	SyncTypeArgs     = "args"
	SyncTypeProducts = "products"
	SyncTypeOrders   = "orders"
	SyncTypeIncomes  = "incomes"
	SyncTypeFaults   = "faults"
)

// SyncTypes 全部同步类型，绑定账号时按此顺序建调度行。
var SyncTypes = []string{
	SyncTypeDevices, SyncTypeBoxes, SyncTypeArgs, SyncTypeProducts,
	SyncTypeOrders, SyncTypeIncomes, SyncTypeFaults,
}

// 同步周期（秒）：设备/货道频繁，订单/收益/故障按分钟。
var syncIntervals = map[string]int{
	SyncTypeDevices:  300,
	SyncTypeBoxes:    600,
	SyncTypeArgs:     1800,
	SyncTypeProducts: 3600,
	SyncTypeOrders:   300,
	SyncTypeIncomes:  1800,
	SyncTypeFaults:   600,
}

// SyncInterval 返回同步类型的默认周期（秒）。
func SyncInterval(syncType string) int {
	if v, ok := syncIntervals[syncType]; ok {
		return v
	}
	return 600
}

// 同步状态。
const (
	SyncStatusPending = "pending"
	SyncStatusRunning = "running"
	SyncStatusSuccess = "success"
	SyncStatusFailed  = "failed"
	SyncStatusPaused  = "paused"
)

// DeviceMapping 第三方设备与本地设备映射。
type DeviceMapping struct {
	ID              uint64     `gorm:"primarykey;column:id" json:"id"`
	AccountID       uint64     `gorm:"column:account_id;not null" json:"account_id"`
	DeviceID        uint64     `gorm:"column:device_id;not null" json:"device_id"`
	MachineNum      string     `gorm:"column:machine_num;not null;size:64" json:"machine_num"`
	MachineID       uint64     `gorm:"column:machine_id;not null" json:"machine_id"`
	AddressID       int64      `gorm:"column:address_id;not null" json:"address_id"`
	AddressName     string     `gorm:"column:address_name;not null;size:128" json:"address_name"`
	Address         string     `gorm:"column:address;not null;size:500" json:"address"`
	OnlineStatus    string     `gorm:"column:online_status;not null;size:20" json:"online_status"`
	LastSyncedAt    *time.Time `gorm:"column:last_synced_at" json:"last_synced_at"`
	ProviderRawData []byte     `gorm:"column:provider_raw_data;type:json" json:"-"`
	CreatedAt       time.Time  `gorm:"column:created_at" json:"created_at"`
	UpdatedAt       time.Time  `gorm:"column:updated_at" json:"updated_at"`
	DeletedAt       int64      `gorm:"column:deleted_at;not null" json:"deleted_at"`
}

// TableName 设备映射表。
func (DeviceMapping) TableName() string { return "wm_integration_device_mappings" }

// DeviceArg 设备参数。
type DeviceArg struct {
	ID              uint64     `gorm:"primarykey;column:id" json:"id"`
	AccountID       uint64     `gorm:"column:account_id;not null" json:"account_id"`
	DeviceID        uint64     `gorm:"column:device_id;not null" json:"device_id"`
	MachineNum      string     `gorm:"column:machine_num;not null;size:64" json:"machine_num"`
	ArgID           uint64     `gorm:"column:arg_id;not null" json:"arg_id"`
	TypeID          string     `gorm:"column:type_id;not null;size:64" json:"type_id"`
	TypeName        string     `gorm:"column:type_name;not null;size:64" json:"type_name"`
	TypeCode        string     `gorm:"column:type_code;not null;size:64" json:"type_code"`
	TypeSort        int        `gorm:"column:type_sort;not null" json:"type_sort"`
	FieldName       string     `gorm:"column:fieldname;not null;size:64" json:"fieldname"`
	FieldText       string     `gorm:"column:fieldtext;not null;size:128" json:"fieldtext"`
	FieldValue      string     `gorm:"column:fieldvalue;not null;size:512" json:"fieldvalue"`
	LastSyncedAt    *time.Time `gorm:"column:last_synced_at" json:"last_synced_at"`
	ProviderRawData []byte     `gorm:"column:provider_raw_data;type:json" json:"-"`
	CreatedAt       time.Time  `gorm:"column:created_at" json:"created_at"`
	UpdatedAt       time.Time  `gorm:"column:updated_at" json:"updated_at"`
	DeletedAt       int64      `gorm:"column:deleted_at;not null" json:"deleted_at"`
}

// TableName 设备参数表。
func (DeviceArg) TableName() string { return "wm_integration_device_args" }

// Product 第三方商品。
type Product struct {
	ID              uint64     `gorm:"primarykey;column:id" json:"id"`
	AccountID       uint64     `gorm:"column:account_id;not null" json:"account_id"`
	ProductID       uint64     `gorm:"column:product_id;not null" json:"product_id"`
	Title           string     `gorm:"column:title;not null;size:128" json:"title"`
	ImgURL          string     `gorm:"column:img_url;not null;size:500" json:"img_url"`
	SellPrice       float64    `gorm:"column:sell_price;not null" json:"sell_price"`
	CostPrice       float64    `gorm:"column:cost_price;not null" json:"cost_price"`
	Stock           int        `gorm:"column:stock;not null" json:"stock"`
	Sort            int        `gorm:"column:sort;not null" json:"sort"`
	ProductType     string     `gorm:"column:product_type;not null;size:64" json:"product_type"`
	ProductTypeID   string     `gorm:"column:product_type_id;not null;size:64" json:"product_type_id"`
	LastSyncedAt    *time.Time `gorm:"column:last_synced_at" json:"last_synced_at"`
	ProviderRawData []byte     `gorm:"column:provider_raw_data;type:json" json:"-"`
	CreatedAt       time.Time  `gorm:"column:created_at" json:"created_at"`
	UpdatedAt       time.Time  `gorm:"column:updated_at" json:"updated_at"`
	DeletedAt       int64      `gorm:"column:deleted_at;not null" json:"deleted_at"`
}

// TableName 商品表。
func (Product) TableName() string { return "wm_integration_products" }

// Order 第三方订单。
type Order struct {
	ID              uint64     `gorm:"primarykey;column:id" json:"id"`
	AccountID       uint64     `gorm:"column:account_id;not null" json:"account_id"`
	DeviceID        uint64     `gorm:"column:device_id;not null" json:"device_id"`
	OrderID         uint64     `gorm:"column:order_id;not null" json:"order_id"`
	OrderNo         string     `gorm:"column:order_no;not null;size:64" json:"order_no"`
	MachineNum      string     `gorm:"column:machine_num;not null;size:64" json:"machine_num"`
	AddressID       int64      `gorm:"column:address_id;not null" json:"address_id"`
	Amount          float64    `gorm:"column:amount;not null" json:"amount"`
	ItemCount       int        `gorm:"column:item_count;not null" json:"item_count"`
	Payway          string     `gorm:"column:payway;not null;size:32" json:"payway"`
	PayTime         *time.Time `gorm:"column:pay_time" json:"pay_time"`
	LastSyncedAt    *time.Time `gorm:"column:last_synced_at" json:"last_synced_at"`
	ProviderRawData []byte     `gorm:"column:provider_raw_data;type:json" json:"-"`
	CreatedAt       time.Time  `gorm:"column:created_at" json:"created_at"`
	UpdatedAt       time.Time  `gorm:"column:updated_at" json:"updated_at"`
	DeletedAt       int64      `gorm:"column:deleted_at;not null" json:"deleted_at"`
}

// TableName 订单表。
func (Order) TableName() string { return "wm_integration_orders" }

// OrderItem 订单行。
type OrderItem struct {
	ID        uint64    `gorm:"primarykey;column:id" json:"id"`
	AccountID uint64    `gorm:"column:account_id;not null" json:"account_id"`
	OrderID   uint64    `gorm:"column:order_id;not null" json:"order_id"`
	Seq       int       `gorm:"column:seq;not null" json:"seq"`
	Title     string    `gorm:"column:title;not null;size:128" json:"title"`
	SellPrice float64   `gorm:"column:sell_price;not null" json:"sell_price"`
	Count     int       `gorm:"column:count;not null" json:"count"`
	CreatedAt time.Time `gorm:"column:created_at" json:"created_at"`
	UpdatedAt time.Time `gorm:"column:updated_at" json:"updated_at"`
}

// TableName 订单行表。
func (OrderItem) TableName() string { return "wm_integration_order_items" }

// Income 第三方收益。
type Income struct {
	ID              uint64     `gorm:"primarykey;column:id" json:"id"`
	AccountID       uint64     `gorm:"column:account_id;not null" json:"account_id"`
	DeviceID        uint64     `gorm:"column:device_id;not null" json:"device_id"`
	MachineNum      string     `gorm:"column:machine_num;not null;size:64" json:"machine_num"`
	MachineType     string     `gorm:"column:machine_type;not null;size:32" json:"machine_type"`
	AddressName     string     `gorm:"column:address_name;not null;size:128" json:"address_name"`
	GroupTime       time.Time  `gorm:"column:group_time;not null" json:"group_time"`
	Amount          float64    `gorm:"column:amount;not null" json:"amount"`
	Cost            float64    `gorm:"column:cost;not null" json:"cost"`
	Profit          float64    `gorm:"column:profit;not null" json:"profit"`
	BankCardAmount  float64    `gorm:"column:bank_card_amount;not null" json:"bank_card_amount"`
	CashAmount      float64    `gorm:"column:cash_amount;not null" json:"cash_amount"`
	RefundAmount    float64    `gorm:"column:refund_amount;not null" json:"refund_amount"`
	CoinAmount      float64    `gorm:"column:coin_amount;not null" json:"coin_amount"`
	OnlineAmount    float64    `gorm:"column:online_amount;not null" json:"online_amount"`
	LastSyncedAt    *time.Time `gorm:"column:last_synced_at" json:"last_synced_at"`
	ProviderRawData []byte     `gorm:"column:provider_raw_data;type:json" json:"-"`
	CreatedAt       time.Time  `gorm:"column:created_at" json:"created_at"`
	UpdatedAt       time.Time  `gorm:"column:updated_at" json:"updated_at"`
	DeletedAt       int64      `gorm:"column:deleted_at;not null" json:"deleted_at"`
}

// TableName 收益表。
func (Income) TableName() string { return "wm_integration_incomes" }

// Fault 第三方故障。
type Fault struct {
	ID              uint64     `gorm:"primarykey;column:id" json:"id"`
	AccountID       uint64     `gorm:"column:account_id;not null" json:"account_id"`
	DeviceID        uint64     `gorm:"column:device_id;not null" json:"device_id"`
	MachineNum      string     `gorm:"column:machine_num;not null;size:64" json:"machine_num"`
	BoxNum          string     `gorm:"column:box_num;not null;size:8" json:"box_num"`
	FaultType       int        `gorm:"column:fault_type;not null" json:"fault_type"`
	FaultTypeText   string     `gorm:"column:fault_type_text;not null;size:128" json:"fault_type_text"`
	FaultTypeTextEn string     `gorm:"column:fault_type_text_en;not null;size:128" json:"fault_type_text_en"`
	ContentTime     time.Time  `gorm:"column:content_time;not null" json:"content_time"`
	LastSyncedAt    *time.Time `gorm:"column:last_synced_at" json:"last_synced_at"`
	ProviderRawData []byte     `gorm:"column:provider_raw_data;type:json" json:"-"`
	CreatedAt       time.Time  `gorm:"column:created_at" json:"created_at"`
	UpdatedAt       time.Time  `gorm:"column:updated_at" json:"updated_at"`
	DeletedAt       int64      `gorm:"column:deleted_at;not null" json:"deleted_at"`
}

// TableName 故障表。
func (Fault) TableName() string { return "wm_integration_faults" }

// CallbackEvent 回调原始事件。
type CallbackEvent struct {
	ID            uint64     `gorm:"primarykey;column:id" json:"id"`
	ProviderID    uint64     `gorm:"column:provider_id;not null" json:"provider_id"`
	AccountID     uint64     `gorm:"column:account_id;not null" json:"account_id"`
	Action        string     `gorm:"column:action;not null;size:32" json:"action"`
	RequestID     string     `gorm:"column:request_id;not null;size:64" json:"request_id"`
	MachineNum    string     `gorm:"column:machine_num;not null;size:64" json:"machine_num"`
	BoxSJSON      []byte     `gorm:"column:box_s_json;type:json" json:"box_s_json"`
	BoxFJSON      []byte     `gorm:"column:box_f_json;type:json" json:"box_f_json"`
	Payload       []byte     `gorm:"column:payload;type:json;not null" json:"payload"`
	ProcessStatus string     `gorm:"column:process_status;not null;size:20" json:"process_status"`
	CommandID     int64      `gorm:"column:command_id;not null" json:"command_id"`
	ErrorMessage  string     `gorm:"column:error_message;not null;size:500" json:"error_message"`
	ReceivedAt    time.Time  `gorm:"column:received_at;not null" json:"received_at"`
	ProcessedAt   *time.Time `gorm:"column:processed_at" json:"processed_at"`
	CreatedAt     time.Time  `gorm:"column:created_at" json:"created_at"`
	UpdatedAt     time.Time  `gorm:"column:updated_at" json:"updated_at"`
}

// TableName 回调事件表。
func (CallbackEvent) TableName() string { return "wm_integration_callback_events" }

// 回调处理状态。
const (
	CallbackStatusReceived  = "received"
	CallbackStatusMatched   = "matched"
	CallbackStatusUnmatched = "unmatched"
	CallbackStatusIgnored   = "ignored"
	CallbackStatusError     = "error"
)

// CommandEvent 命令状态变更历史。
type CommandEvent struct {
	ID         uint64    `gorm:"primarykey;column:id" json:"id"`
	CommandID  int64     `gorm:"column:command_id;not null" json:"command_id"`
	FromStatus string    `gorm:"column:from_status;not null;size:20" json:"from_status"`
	ToStatus   string    `gorm:"column:to_status;not null;size:20" json:"to_status"`
	Source     string    `gorm:"column:source;not null;size:20" json:"source"`
	Detail     []byte    `gorm:"column:detail;type:json" json:"detail"`
	CreatedAt  time.Time `gorm:"column:created_at" json:"created_at"`
}

// TableName 命令状态变更事件表。
func (CommandEvent) TableName() string { return "wm_device_command_events" }

// DeviceBox 复用 wm_device_box 承载第三方货道。
type DeviceBox struct {
	ID              uint64     `gorm:"primarykey;column:id" json:"id"`
	ShopID          int64      `gorm:"column:shop_id;not null" json:"shop_id"`
	DeviceID        uint64     `gorm:"column:device_id;not null" json:"device_id"`
	TemplateID      int64      `gorm:"column:template_id;not null" json:"template_id"`
	BoxNumber       string     `gorm:"column:box_number;not null;size:20" json:"box_number"`
	BoxID           *uint64    `gorm:"column:box_id" json:"box_id"`
	Title           string     `gorm:"column:title;not null;size:128" json:"title"`
	ImgURL          string     `gorm:"column:img_url;not null;size:500" json:"img_url"`
	Price           float64    `gorm:"column:price;not null" json:"price"`
	Cost            float64    `gorm:"column:cost;not null" json:"cost"`
	Remainder       int        `gorm:"column:remainder;not null" json:"remainder"`
	MaxSize         int        `gorm:"column:max_size;not null" json:"max_size"`
	Sort            int        `gorm:"column:sort;not null" json:"sort"`
	IsBad           int        `gorm:"column:is_bad;not null" json:"is_bad"`
	BoxStatus       int        `gorm:"column:box_status;not null" json:"box_status"`
	LastSyncedAt    *time.Time `gorm:"column:last_synced_at" json:"last_synced_at"`
	ProviderRawData []byte     `gorm:"column:provider_raw_data;type:json" json:"-"`
	RowPosition     int        `gorm:"column:row_position;not null" json:"row_position"`
	ColPosition     int        `gorm:"column:col_position;not null" json:"col_position"`
	ProductID       int64      `gorm:"column:product_id;not null" json:"product_id"`
	SpecID          int64      `gorm:"column:spec_id;not null" json:"spec_id"`
	CreatedAt       time.Time  `gorm:"column:created_at" json:"created_at"`
	UpdatedAt       time.Time  `gorm:"column:updated_at" json:"updated_at"`
}

// TableName 货道表。
func (DeviceBox) TableName() string { return "wm_device_box" }

// DeviceCommand 复用 wm_device_cmd_log 作为命令日志。
type DeviceCommand struct {
	ID            uint64     `gorm:"primarykey;column:id" json:"id"`
	ShopID        int64      `gorm:"column:shop_id;not null" json:"shop_id"`
	DeviceID      uint64     `gorm:"column:device_id;not null" json:"device_id"`
	RequestID     *string    `gorm:"column:request_id;size:64" json:"request_id"`
	Action        string     `gorm:"column:action;not null;size:50" json:"action"`
	RequestParams []byte     `gorm:"column:request_params;type:json" json:"request_params"`
	NeedResult    string     `gorm:"column:need_result;not null;size:20" json:"need_result"`
	Status        string     `gorm:"column:status;not null;size:20" json:"status"`
	ResultPayload []byte     `gorm:"column:result_payload;type:json" json:"result_payload"`
	ErrorMessage  *string    `gorm:"column:error_message" json:"error_message"`
	CreatedAt     time.Time  `gorm:"column:created_at" json:"created_at"`
	FinishedAt    *time.Time `gorm:"column:finished_at" json:"finished_at"`
}

// TableName 设备命令日志表。
func (DeviceCommand) TableName() string { return "wm_device_cmd_log" }

// 命令状态机：pending -> dispatched -> success/failed/timeout。
const (
	CommandStatusPending    = "pending"
	CommandStatusDispatched = "dispatched"
	CommandStatusSuccess    = "success"
	CommandStatusFailed     = "failed"
	CommandStatusTimeout    = "timeout"
)

// 命令动作。
const (
	CommandActionUpdateBoxes = "boxes.batch_update"
	CommandActionFillFull    = "boxes.fill_full"
	CommandActionPowerTest   = "boxes.power_test"
	CommandActionUpdateArgs  = "args.batch_update"
	CommandActionOutput      = "output"
)
