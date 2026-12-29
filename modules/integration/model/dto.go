package model

import (
	"encoding/json"
	"time"
)

// BindAccountRequest 绑定厂商账号请求。
type BindAccountRequest struct {
	AppID     string `json:"app_id" binding:"required,max=64"`
	AppSecret string `json:"app_secret" binding:"required,max=128"`
	Timezone  *int   `json:"timezone" binding:"omitempty,min=-12,max=14"`
}

// AccountResponse 账号绑定信息（不含密钥）。
type AccountResponse struct {
	ID           uint64     `json:"id"`
	ProviderCode string     `json:"provider_code"`
	AccountID    uint64     `json:"account_id"`
	AppID        string     `json:"app_id"`
	AccountName  string     `json:"account_name"`
	Mobile       string     `json:"mobile"`
	Email        string     `json:"email"`
	Timezone     int        `json:"timezone"`
	Status       string     `json:"status"`
	BoundAt      *time.Time `json:"bound_at"`
}

// DeviceQuery 设备列表查询条件。
type DeviceQuery struct {
	Page         int
	Size         int
	Keyword      string
	OnlineStatus string
}

// DeviceItem 设备列表/详情项（不回传厂商机器编号）。
type DeviceItem struct {
	DeviceID     uint64     `json:"device_id"`
	DeviceName   string     `json:"device_name"`
	Mid          string     `json:"mid"`
	OnlineStatus string     `json:"online_status"`
	AddressID    int64      `json:"address_id"`
	AddressName  string     `json:"address_name"`
	Address      string     `json:"address"`
	LastSyncedAt *time.Time `json:"last_synced_at"`
}

// DevicePage 设备分页响应。
type DevicePage struct {
	Items []DeviceItem `json:"items"`
	Total int64        `json:"total"`
	Page  int          `json:"page"`
	Size  int          `json:"size"`
}

// BoxItem 货道响应项（不暴露厂商 boxId）。
type BoxItem struct {
	BoxNumber string  `json:"box_number"`
	Title     string  `json:"title"`
	ImgURL    string  `json:"img_url"`
	Sort      int     `json:"sort"`
	Price     float64 `json:"price"`
	Cost      float64 `json:"cost"`
	Remainder int     `json:"remainder"`
	MaxSize   int     `json:"max_size"`
	Status    int     `json:"status"`
	IsBad     int     `json:"is_bad"`
}

// ArgItem 参数项。
type ArgItem struct {
	ArgID      uint64 `json:"arg_id"`
	FieldName  string `json:"fieldname"`
	FieldText  string `json:"fieldtext"`
	FieldValue string `json:"fieldvalue"`
}

// ArgGroupItem 参数分组。
type ArgGroupItem struct {
	TypeName string    `json:"type_name"`
	TypeCode string    `json:"type_code"`
	TypeSort int       `json:"type_sort"`
	Args     []ArgItem `json:"args"`
}

// ProductItem 商品项。
type ProductItem struct {
	ProductID   uint64  `json:"product_id"`
	Title       string  `json:"title"`
	ImgURL      string  `json:"img_url"`
	SellPrice   float64 `json:"sell_price"`
	CostPrice   float64 `json:"cost_price"`
	Stock       int     `json:"stock"`
	Sort        int     `json:"sort"`
	ProductType string  `json:"product_type"`
}

// OrderProduct 订单行。
type OrderProduct struct {
	Title     string  `json:"title"`
	SellPrice float64 `json:"sell_price"`
	Count     int     `json:"count"`
}

// OrderItemView 订单视图。
type OrderItemView struct {
	OrderID   uint64         `json:"order_id"`
	OrderNo   string         `json:"order_no"`
	DeviceID  uint64         `json:"device_id"`
	Amount    float64        `json:"amount"`
	ItemCount int            `json:"item_count"`
	Payway    string         `json:"payway"`
	PayTime   *time.Time     `json:"pay_time"`
	Products  []OrderProduct `json:"products"`
}

// IncomeItemView 收益视图。
type IncomeItemView struct {
	DeviceID       uint64    `json:"device_id"`
	AddressName    string    `json:"address_name"`
	MachineType    string    `json:"machine_type"`
	GroupTime      time.Time `json:"group_time"`
	Amount         float64   `json:"amount"`
	Cost           float64   `json:"cost"`
	Profit         float64   `json:"profit"`
	BankCardAmount float64   `json:"bank_card_amount"`
	CashAmount     float64   `json:"cash_amount"`
	RefundAmount   float64   `json:"refund_amount"`
	CoinAmount     float64   `json:"coin_amount"`
	OnlineAmount   float64   `json:"online_amount"`
}

// FaultItemView 故障视图。
type FaultItemView struct {
	DeviceID        uint64    `json:"device_id"`
	BoxNum          string    `json:"box_num"`
	FaultType       int       `json:"fault_type"`
	FaultTypeText   string    `json:"fault_type_text"`
	FaultTypeTextEn string    `json:"fault_type_text_en"`
	ContentTime     time.Time `json:"content_time"`
}

// OperationResult 操作受理结果。
type OperationResult struct {
	CommandID uint64 `json:"command_id"`
	Action    string `json:"action"`
	Status    string `json:"status"`
}

// CommandItemView 命令视图。
type CommandItemView struct {
	ID           uint64     `json:"id"`
	Action       string     `json:"action"`
	Status       string     `json:"status"`
	ErrorMessage string     `json:"error_message"`
	CreatedAt    time.Time  `json:"created_at"`
	FinishedAt   *time.Time `json:"finished_at"`
}

// BatchUpdateBoxesRequest 货道批量修改（厂商语义：同一组值应用到全部选中货道）。
type BatchUpdateBoxesRequest struct {
	BoxNums   []string `json:"box_nums" binding:"required,min=1,max=100"`
	Price     *float64 `json:"price" binding:"required,min=0,max=99999999"`
	Remainder *int     `json:"remainder" binding:"required,min=0,max=32767"`
	MaxSize   *int     `json:"max_size" binding:"required,min=1,max=32767"`
	Cost      *float64 `json:"cost" binding:"required,min=0,max=99999999"`
	Title     *string  `json:"title" binding:"required,max=64"`
}

// PowerTestRequest 货道通电测试。
type PowerTestRequest struct {
	BoxNums []string `json:"box_nums" binding:"required,min=1,max=100"`
}

// ArgValue 参数值。
type ArgValue struct {
	ID         uint64  `json:"arg_id" binding:"required"`
	FieldValue *string `json:"fieldvalue" binding:"required,max=512"`
}

// UpdateArgsRequest 参数批量修改。
type UpdateArgsRequest struct {
	Args []ArgValue `json:"args" binding:"required,min=1,max=100"`
}

// OutputItemView 出货项。
type OutputItemView struct {
	BoxNum string `json:"box_num" binding:"required,max=4"`
	Count  int    `json:"count" binding:"required,min=1"`
}

// OutputRequest 出货请求。
type OutputRequest struct {
	Items []OutputItemView `json:"items" binding:"required,min=1,max=5"`
}

// CallbackPayload 厂商出货回调报文。
// box_s / box_f 结构厂商未定稿，原样保存，不做字段解析。
type CallbackPayload struct {
	Action     string          `json:"action"`
	RequestID  string          `json:"requestId"`
	MachineNum string          `json:"machineNum"`
	BoxS       json.RawMessage `json:"box_s"`
	BoxF       json.RawMessage `json:"box_f"`
	Raw        []byte          `json:"-"`
}
