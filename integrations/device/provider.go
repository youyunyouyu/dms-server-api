// Package device 定义第三方（自动售货机厂商）设备的接入契约。
//
// 设计要点：
//   - 只定义 Provider 接口与厂商无关的数据结构，不依赖 Gin / GORM。
//   - 金额统一用 float64 表达（厂商 JSON 为数值），由业务层落 DECIMAL 列。
//   - 时间统一用 UTC time.Time；厂商返回的「调用方本地时间」由适配器解析后转换。
package device

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// ErrNotConfigured 厂商接入未配置（base_url 等缺失）。
var ErrNotConfigured = errors.New("device provider is not configured")

// Provider 是第三方设备厂商的接入契约。
//
// 所有方法都必须校验厂商业务响应码，不能只看 HTTP 状态。
type Provider interface {
	// Profile 获取当前凭证对应的厂商账号信息。
	Profile(ctx context.Context) (*Account, error)
	// Machines 获取账号下全部设备（厂商不分页）。
	Machines(ctx context.Context) ([]Machine, error)
	// Boxes 分页获取设备货道。
	Boxes(ctx context.Context, machineNum string, pageIndex, pageSize int) (*Page[Box], error)
	// Args 获取设备参数（按类型分组）。
	Args(ctx context.Context, machineNum string) ([]ArgGroup, error)
	// Products 分页获取商品。
	Products(ctx context.Context, pageIndex, pageSize int) (*Page[Product], error)
	// Orders 分页获取订单。
	Orders(ctx context.Context, query OrderQuery) (*Page[Order], error)
	// Incomes 分页获取分时收益。
	Incomes(ctx context.Context, query IncomeQuery) (*Page[Income], error)
	// Faults 获取最近 7 天故障。
	Faults(ctx context.Context, query FaultQuery) ([]Fault, error)

	// BatchUpdateBoxes 批量更新货道（全部字段同一组值）。
	BatchUpdateBoxes(ctx context.Context, req BoxBatchUpdate) (bool, error)
	// FillFull 一键补满所有货道。
	FillFull(ctx context.Context, machineNum string) (bool, error)
	// PowerTest 货道通电测试。
	PowerTest(ctx context.Context, machineNum string, boxNums []string) (bool, error)
	// BatchUpdateArgs 批量更新参数值。
	BatchUpdateArgs(ctx context.Context, machineNum string, args []ArgUpdate) (bool, error)
	// Output 驱动设备出货，结果通过回调返回。
	Output(ctx context.Context, req OutputRequest) (bool, error)

	// Revoke 撤销当前访问令牌。
	Revoke(ctx context.Context) error
}

// Account 厂商账号信息。
type Account struct {
	ID       uint64
	Name     string
	Mobile   string
	Email    string
	Timezone int
}

// Machine 厂商设备。
type Machine struct {
	ID          uint64
	MachineNum  string
	Status      int // 0 离线，1 在线
	AddressID   int64
	AddressName string
	Address     string
}

// Box 厂商货道。
type Box struct {
	ID        uint64
	BoxNum    string
	Title     string
	ImgURL    string
	Sort      int
	Price     float64
	Cost      float64
	Remainder int
	MaxSize   int
	Status    int  // 1 启用，0 停用
	IsBad     bool // true 正常，false 故障
}

// ArgGroup 参数类型分组。
type ArgGroup struct {
	TypeID   string
	TypeName string
	TypeCode string
	TypeSort int
	Args     []Arg
}

// Arg 设备参数。
type Arg struct {
	ID         uint64
	FieldName  string
	FieldText  string
	FieldValue string
}

// Product 厂商商品。
type Product struct {
	ID            uint64
	Title         string
	ImgURL        string
	SellPrice     float64
	CostPrice     float64
	Stock         int
	Sort          int
	ProductType   string
	ProductTypeID string
}

// Order 厂商订单（非支付流水）。
type Order struct {
	ID          uint64
	MachineNum  string
	AddressID   int64
	OrderNo     string
	Amount      float64
	Count       int
	Payway      string
	PayTime     time.Time
	Items       []OrderItem
	RawData     []byte
}

// OrderItem 订单行。
type OrderItem struct {
	Title     string
	SellPrice float64
	Count     int
}

// Income 分时收益。
type Income struct {
	MachineNum     string
	MachineType    string
	AddressName    string
	GroupTime      time.Time
	Amount         float64
	Cost           float64
	Profit         float64
	BankCardAmount float64
	CashAmount     float64
	RefundAmount   float64
	CoinAmount     float64
	OnlineAmount   float64
}

// Fault 设备故障。
type Fault struct {
	MachineNum      string
	BoxNum          string
	FaultType       int
	FaultTypeText   string
	FaultTypeTextEn string
	ContentTime     time.Time
}

// OrderQuery 订单查询条件。
type OrderQuery struct {
	MachineNum string
	BeginTime  time.Time
	EndTime    time.Time
	PageIndex  int
	PageSize   int
}

// IncomeQuery 收益查询条件。
type IncomeQuery struct {
	MachineNum string
	BeginTime  time.Time
	EndTime    time.Time
	PageIndex  int
	PageSize   int
}

// FaultQuery 故障查询条件（厂商只支持最近 7 天）。
type FaultQuery struct {
	MachineNum string
	BeginTime  time.Time
	EndTime    time.Time
}

// BoxBatchUpdate 货道批量更新请求（厂商语义：所有字段必填并应用到全部选中货道）。
type BoxBatchUpdate struct {
	MachineNum string
	BoxIDs     []uint64
	Price      float64
	Remainder  int
	MaxSize    int
	Cost       float64
	Title      string
}

// ArgUpdate 参数更新项。
type ArgUpdate struct {
	ID         uint64
	FieldValue string
}

// OutputRequest 出货请求。
type OutputRequest struct {
	MachineNum  string
	RequestID   string
	CallbackURL string
	BuyInfos    []BuyInfo
}

// BuyInfo 出货明细。
type BuyInfo struct {
	BoxNum string
	Count  int
}

// Page 分页结构。
type Page[T any] struct {
	Total     int
	PageIndex int
	PageSize  int
	Items     []T
}

// APIError 厂商业务错误（code != 0）。
type APIError struct {
	Code    int
	Message string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("provider error %d: %s", e.Code, e.Message)
}

// IsTokenExpired 判断是否 token 失效类错误，适配器据此刷新后重试一次。
func (e *APIError) IsTokenExpired() bool {
	return e.Code == 2003 || e.Code == 2004
}
