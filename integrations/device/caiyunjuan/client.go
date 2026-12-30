// Package caiyunjuan 实现彩云卷 Open API 适配器。
//
// 契约说明：
//   - 厂商统一响应信封为 {code, message, traceId, isSuccess, data}，code != 0 即业务失败；
//   - token 失效（code 2003/2004）自动刷新并重试一次；
//   - 厂商时间均为「调用方时区」的本地时间字符串，按账号 timezone 转 UTC。
package caiyunjuan

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	goredis "github.com/redis/go-redis/v9"
	"go.uber.org/zap"

	"dms-server-api/integrations/device"
)

// Config 客户端公共配置（不含账号凭证）。
type Config struct {
	BaseURL string
	Timeout time.Duration
	Redis   *goredis.Client
	Logger  *zap.Logger
}

// Credentials 单个账号的厂商凭证。
type Credentials struct {
	AppID     string
	AppSecret string
	Timezone  int
}

// Client 彩云卷客户端。
type Client struct {
	baseURL string
	http    *http.Client
	creds   Credentials
	tokens  *tokenManager
	log     *zap.Logger
}

// New 构造客户端；base_url 为空返回 device.ErrNotConfigured。
func New(cfg Config, creds Credentials) (*Client, error) {
	if strings.TrimSpace(cfg.BaseURL) == "" {
		return nil, device.ErrNotConfigured
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	log := cfg.Logger
	if log == nil {
		log = zap.NewNop()
	}
	c := &Client{
		baseURL: strings.TrimRight(cfg.BaseURL, "/"),
		http:    &http.Client{Timeout: timeout},
		creds:   creds,
		log:     log,
	}
	c.tokens = &tokenManager{
		appID:     creds.AppID,
		appSecret: creds.AppSecret,
		timezone:  creds.Timezone,
		redis:     cfg.Redis,
		fetch:     c.fetchToken,
	}
	return c, nil
}

// AccountID 返回缓存中已知的厂商账号 ID（未取过 token 时为 0）。
func (c *Client) AccountID() uint64 {
	st := c.tokens.localValid()
	if st == nil {
		return 0
	}
	return st.AccountID
}

// envelope 厂商统一响应信封。
type envelope struct {
	Code      int             `json:"code"`
	Message   string          `json:"message"`
	TraceID   string          `json:"traceId"`
	IsSuccess bool            `json:"isSuccess"`
	Data      json.RawMessage `json:"data"`
}

// call 调用厂商接口，out 可为 nil。
func (c *Client) call(ctx context.Context, method, path string, body, out any) error {
	err := c.do(ctx, method, path, body, out, true)
	var apiErr *device.APIError
	if errors.As(err, &apiErr) && apiErr.IsTokenExpired() {
		c.tokens.Invalidate(ctx)
		err = c.do(ctx, method, path, body, out, true)
	}
	return err
}

func (c *Client) do(ctx context.Context, method, path string, body, out any, auth bool) error {
	url := c.baseURL + path
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("marshal request: %w", err)
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, url, reader)
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if auth {
		st, err := c.tokens.Token(ctx)
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+st.AccessToken)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("call %s: %w", path, err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	var env envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		// 网关/未授权等场景返回非信封体（405、空体、HTML），优先暴露 HTTP 状态与响应片段
		if resp.StatusCode >= http.StatusBadRequest {
			return fmt.Errorf("call %s: http %d: %s", path, resp.StatusCode, bodySnippet(raw))
		}
		return fmt.Errorf("decode %s (http %d): %w", path, resp.StatusCode, err)
	}
	if env.Code != 0 {
		return fmt.Errorf("call %s: %w", path, &device.APIError{Code: env.Code, Message: env.Message})
	}
	if resp.StatusCode >= http.StatusBadRequest {
		return fmt.Errorf("call %s: http %d", path, resp.StatusCode)
	}
	if out != nil && len(env.Data) > 0 && string(env.Data) != "null" {
		if err := json.Unmarshal(env.Data, out); err != nil {
			return fmt.Errorf("decode data of %s: %w", path, err)
		}
	}
	return nil
}

// fetchToken 用 appId/appSecret 换取 accessToken。
func (c *Client) fetchToken(ctx context.Context) (*tokenState, error) {
	appID, err := strconv.ParseInt(c.creds.AppID, 10, 64)
	if err != nil || appID <= 0 {
		return nil, fmt.Errorf("invalid app_id %q", c.creds.AppID)
	}
	payload := map[string]any{
		"appId":     appID,
		"appSecret": c.creds.AppSecret,
		"timestamp": time.Now().Unix(),
		"nonce":     randomHex(16),
		"timezone":  c.creds.Timezone,
	}
	var data struct {
		AccessToken string `json:"accessToken"`
		ExpiresIn   int    `json:"expiresIn"`
		AccountID   uint64 `json:"accountId"`
	}
	if err := c.do(ctx, http.MethodPost, "/api/v1/auth/token", payload, &data, false); err != nil {
		return nil, err
	}
	if data.AccessToken == "" {
		return nil, fmt.Errorf("empty access token")
	}
	expiresIn := data.ExpiresIn
	if expiresIn <= 0 {
		expiresIn = 1800
	}
	return &tokenState{
		AccessToken: data.AccessToken,
		AccountID:   data.AccountID,
		ExpiresAt:   time.Now().Add(time.Duration(expiresIn) * time.Second),
	}, nil
}

// bodySnippet 截断响应体，避免错误信息过长。
func bodySnippet(raw []byte) string {
	s := strings.TrimSpace(string(raw))
	if s == "" {
		return "(empty body)"
	}
	if len(s) > 200 {
		s = s[:200] + "..."
	}
	return s
}

func randomHex(n int) string {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 36)
	}
	return hex.EncodeToString(buf)
}

// 厂商 DTO：字段名与厂商 JSON 保持一致，只在本包内使用。
type accountDTO struct {
	ID       uint64 `json:"id"`
	Name     string `json:"name"`
	Mobile   string `json:"mobile"`
	Email    string `json:"email"`
	Timezone int    `json:"timezone"`
}

type machineDTO struct {
	ID          uint64 `json:"id"`
	MachineNum  string `json:"machineNum"`
	Status      int    `json:"status"`
	AddressID   int64  `json:"addressId"`
	AddressName string `json:"addressName"`
	Address     string `json:"address"`
}

type boxDTO struct {
	ID        uint64  `json:"id"`
	BoxNum    string  `json:"boxNum"`
	Title     string  `json:"title"`
	ImgURL    string  `json:"imgUrl"`
	Sort      int     `json:"sort"`
	Price     float64 `json:"price"`
	Cost      float64 `json:"cost"`
	Remainder int     `json:"remainder"`
	MaxSize   int     `json:"maxSize"`
	Status    int     `json:"status"`
	IsBad     bool    `json:"isBad"`
}

type pageDTO[T any] struct {
	Total     int `json:"total"`
	PageIndex int `json:"pageIndex"`
	PageSize  int `json:"pageSize"`
	Items     []T `json:"items"`
}

type argDTO struct {
	ID         uint64 `json:"id"`
	FieldName  string `json:"fieldname"`
	FieldText  string `json:"fieldtext"`
	FieldValue string `json:"fieldvalue"`
}

type argTypeDTO struct {
	TypeID   *string  `json:"typeId"`
	TypeName string   `json:"typeName"`
	TypeCode string   `json:"typeCode"`
	Sort     int      `json:"sort"`
	Args     []argDTO `json:"args"`
}

type productDTO struct {
	ID            uint64  `json:"id"`
	Title         string  `json:"title"`
	ImgURL        string  `json:"imgUrl"`
	SellPrice     float64 `json:"sellPrice"`
	CostPrice     float64 `json:"costPrice"`
	Stock         int     `json:"stock"`
	Sort          int     `json:"sort"`
	ProductType   string  `json:"productType"`
	ProductTypeID string  `json:"productTypeId"`
}

type orderProductDTO struct {
	Title     string  `json:"title"`
	SellPrice float64 `json:"sellPrice"`
	Count     int     `json:"count"`
}

type orderDTO struct {
	ID         uint64            `json:"id"`
	MachineNum string            `json:"machineNum"`
	AddressID  int64             `json:"addressId"`
	OrderNo    string            `json:"orderNo"`
	Amount     float64           `json:"amount"`
	Count      int               `json:"count"`
	Payway     string            `json:"payway"`
	PayTime    string            `json:"payTime"`
	Products   []orderProductDTO `json:"products"`
}

type incomeDTO struct {
	MachineNum     string  `json:"machineNum"`
	MachineType    string  `json:"machineType"`
	AddressName    string  `json:"addressName"`
	Amount         float64 `json:"amount"`
	Cost           float64 `json:"cost"`
	Profit         float64 `json:"profit"`
	BankCardAmount float64 `json:"bankCardAmount"`
	CashAmount     float64 `json:"cashAmount"`
	RefundAmount   float64 `json:"refundAmount"`
	CionAmount     float64 `json:"cionAmount"`
	OnlineAmount   float64 `json:"onlineAmount"`
	GroupTime      string  `json:"groupTime"`
}

type faultDTO struct {
	MachineNum      string `json:"machineNum"`
	BoxNum          string `json:"boxNum"`
	FaultType       int    `json:"faultType"`
	FaultTypeText   string `json:"faultTypeText"`
	FaultTypeTextEn string `json:"faultTypeTextEn"`
	ContentTime     string `json:"contentTime"`
}

// Profile 获取账号信息。
func (c *Client) Profile(ctx context.Context) (*device.Account, error) {
	var dto accountDTO
	if err := c.call(ctx, http.MethodPost, "/api/v1/account/profile", nil, &dto); err != nil {
		return nil, err
	}
	return &device.Account{
		ID: dto.ID, Name: dto.Name, Mobile: dto.Mobile, Email: dto.Email, Timezone: dto.Timezone,
	}, nil
}

// Machines 获取账号下全部设备。
func (c *Client) Machines(ctx context.Context) ([]device.Machine, error) {
	var dtos []machineDTO
	if err := c.call(ctx, http.MethodPost, "/api/v1/machines", nil, &dtos); err != nil {
		return nil, err
	}
	out := make([]device.Machine, 0, len(dtos))
	for _, d := range dtos {
		out = append(out, device.Machine{
			ID: d.ID, MachineNum: d.MachineNum, Status: d.Status,
			AddressID: d.AddressID, AddressName: d.AddressName, Address: d.Address,
		})
	}
	return out, nil
}

// Boxes 分页查询货道。
func (c *Client) Boxes(ctx context.Context, machineNum string, pageIndex, pageSize int) (*device.Page[device.Box], error) {
	body := map[string]any{"machineNum": machineNum, "pageIndex": pageIndex, "pageSize": pageSize}
	var page pageDTO[boxDTO]
	if err := c.call(ctx, http.MethodPost, "/api/v1/machines/boxes", body, &page); err != nil {
		return nil, err
	}
	items := make([]device.Box, 0, len(page.Items))
	for _, d := range page.Items {
		items = append(items, device.Box{
			ID: d.ID, BoxNum: d.BoxNum, Title: d.Title, ImgURL: d.ImgURL, Sort: d.Sort,
			Price: d.Price, Cost: d.Cost, Remainder: d.Remainder, MaxSize: d.MaxSize,
			Status: d.Status, IsBad: d.IsBad,
		})
	}
	return &device.Page[device.Box]{
		Total: page.Total, PageIndex: page.PageIndex, PageSize: page.PageSize, Items: items,
	}, nil
}

// Args 查询设备参数。
func (c *Client) Args(ctx context.Context, machineNum string) ([]device.ArgGroup, error) {
	var dtos []argTypeDTO
	if err := c.call(ctx, http.MethodPost, "/api/v1/machines/args", map[string]any{"machineNum": machineNum}, &dtos); err != nil {
		return nil, err
	}
	out := make([]device.ArgGroup, 0, len(dtos))
	for _, d := range dtos {
		group := device.ArgGroup{TypeName: d.TypeName, TypeCode: d.TypeCode, TypeSort: d.Sort}
		if d.TypeID != nil {
			group.TypeID = *d.TypeID
		}
		for _, a := range d.Args {
			group.Args = append(group.Args, device.Arg{
				ID: a.ID, FieldName: a.FieldName, FieldText: a.FieldText, FieldValue: a.FieldValue,
			})
		}
		out = append(out, group)
	}
	return out, nil
}

// Products 分页查询商品。
func (c *Client) Products(ctx context.Context, pageIndex, pageSize int) (*device.Page[device.Product], error) {
	body := map[string]any{"pageIndex": pageIndex, "pageSize": pageSize}
	var page pageDTO[productDTO]
	if err := c.call(ctx, http.MethodPost, "/api/v1/products", body, &page); err != nil {
		return nil, err
	}
	items := make([]device.Product, 0, len(page.Items))
	for _, d := range page.Items {
		items = append(items, device.Product{
			ID: d.ID, Title: d.Title, ImgURL: d.ImgURL, SellPrice: d.SellPrice, CostPrice: d.CostPrice,
			Stock: d.Stock, Sort: d.Sort, ProductType: d.ProductType, ProductTypeID: d.ProductTypeID,
		})
	}
	return &device.Page[device.Product]{
		Total: page.Total, PageIndex: page.PageIndex, PageSize: page.PageSize, Items: items,
	}, nil
}

// Orders 分页查询订单。
func (c *Client) Orders(ctx context.Context, q device.OrderQuery) (*device.Page[device.Order], error) {
	body := map[string]any{
		"machineNum": q.MachineNum,
		"beginTime":  device.FormatLocal(q.BeginTime, c.creds.Timezone),
		"endTime":    device.FormatLocal(q.EndTime, c.creds.Timezone),
		"pageIndex":  q.PageIndex,
		"pageSize":   q.PageSize,
	}
	var page pageDTO[orderDTO]
	if err := c.call(ctx, http.MethodPost, "/api/v1/orders", body, &page); err != nil {
		return nil, err
	}
	items := make([]device.Order, 0, len(page.Items))
	for _, d := range page.Items {
		payTime, _ := device.ParseTime(d.PayTime, c.creds.Timezone)
		order := device.Order{
			ID: d.ID, MachineNum: d.MachineNum, AddressID: d.AddressID, OrderNo: d.OrderNo,
			Amount: d.Amount, Count: d.Count, Payway: d.Payway, PayTime: payTime,
		}
		for _, p := range d.Products {
			order.Items = append(order.Items, device.OrderItem{Title: p.Title, SellPrice: p.SellPrice, Count: p.Count})
		}
		order.RawData, _ = json.Marshal(d)
		items = append(items, order)
	}
	return &device.Page[device.Order]{
		Total: page.Total, PageIndex: page.PageIndex, PageSize: page.PageSize, Items: items,
	}, nil
}

// Incomes 分页查询设备分时收益。
func (c *Client) Incomes(ctx context.Context, q device.IncomeQuery) (*device.Page[device.Income], error) {
	body := map[string]any{
		"machineNum": q.MachineNum,
		"beginTime":  device.FormatLocal(q.BeginTime, c.creds.Timezone),
		"endTime":    device.FormatLocal(q.EndTime, c.creds.Timezone),
		"pageIndex":  q.PageIndex,
		"pageSize":   q.PageSize,
	}
	var page pageDTO[incomeDTO]
	if err := c.call(ctx, http.MethodPost, "/api/v1/incomes/list", body, &page); err != nil {
		return nil, err
	}
	items := make([]device.Income, 0, len(page.Items))
	for _, d := range page.Items {
		groupTime, err := device.ParseTime(d.GroupTime, c.creds.Timezone)
		if err != nil {
			c.log.Warn("skip income with bad groupTime", zap.String("machine_num", d.MachineNum), zap.Error(err))
			continue
		}
		items = append(items, device.Income{
			MachineNum: d.MachineNum, MachineType: d.MachineType, AddressName: d.AddressName,
			GroupTime: groupTime, Amount: d.Amount, Cost: d.Cost, Profit: d.Profit,
			BankCardAmount: d.BankCardAmount, CashAmount: d.CashAmount, RefundAmount: d.RefundAmount,
			CoinAmount: d.CionAmount, OnlineAmount: d.OnlineAmount,
		})
	}
	return &device.Page[device.Income]{
		Total: page.Total, PageIndex: page.PageIndex, PageSize: page.PageSize, Items: items,
	}, nil
}

// Faults 查询最近 7 天故障。
func (c *Client) Faults(ctx context.Context, q device.FaultQuery) ([]device.Fault, error) {
	body := map[string]any{
		"machineNum": q.MachineNum,
		"beginTime":  device.FormatLocal(q.BeginTime, c.creds.Timezone),
		"endTime":    device.FormatLocal(q.EndTime, c.creds.Timezone),
	}
	var dtos []faultDTO
	if err := c.call(ctx, http.MethodPost, "/api/v1/machines/faults", body, &dtos); err != nil {
		return nil, err
	}
	out := make([]device.Fault, 0, len(dtos))
	for _, d := range dtos {
		contentTime, err := device.ParseTime(d.ContentTime, c.creds.Timezone)
		if err != nil {
			c.log.Warn("skip fault with bad contentTime", zap.String("machine_num", d.MachineNum), zap.Error(err))
			continue
		}
		out = append(out, device.Fault{
			MachineNum: d.MachineNum, BoxNum: d.BoxNum, FaultType: d.FaultType,
			FaultTypeText: d.FaultTypeText, FaultTypeTextEn: d.FaultTypeTextEn, ContentTime: contentTime,
		})
	}
	return out, nil
}

// BatchUpdateBoxes 批量更新货道。
func (c *Client) BatchUpdateBoxes(ctx context.Context, req device.BoxBatchUpdate) (bool, error) {
	body := map[string]any{
		"machineNum": req.MachineNum,
		"boxIds":     req.BoxIDs,
		"price":      req.Price,
		"remainder":  req.Remainder,
		"maxSize":    req.MaxSize,
		"cost":       req.Cost,
		"title":      req.Title,
	}
	return c.callBool(ctx, http.MethodPost, "/api/v1/machines/boxes/batch-update", body)
}

// FillFull 一键补满。
func (c *Client) FillFull(ctx context.Context, machineNum string) (bool, error) {
	return c.callBool(ctx, http.MethodGet, "/api/v1/machines/boxes/fill-full?machineNum="+url.QueryEscape(machineNum), nil)
}

// PowerTest 货道通电测试。
func (c *Client) PowerTest(ctx context.Context, machineNum string, boxNums []string) (bool, error) {
	body := map[string]any{"machineNum": machineNum, "boxNums": boxNums}
	return c.callBool(ctx, http.MethodPost, "/api/v1/machines/boxes/power-test", body)
}

// BatchUpdateArgs 批量更新参数。
func (c *Client) BatchUpdateArgs(ctx context.Context, machineNum string, args []device.ArgUpdate) (bool, error) {
	items := make([]map[string]any, 0, len(args))
	for _, a := range args {
		items = append(items, map[string]any{"id": a.ID, "fieldvalue": a.FieldValue})
	}
	body := map[string]any{"machineNum": machineNum, "args": items}
	return c.callBool(ctx, http.MethodPost, "/api/v1/machines/args/batch-update", body)
}

// Output 驱动设备出货。
func (c *Client) Output(ctx context.Context, req device.OutputRequest) (bool, error) {
	infos := make([]map[string]any, 0, len(req.BuyInfos))
	for _, b := range req.BuyInfos {
		infos = append(infos, map[string]any{"boxNum": b.BoxNum, "count": b.Count})
	}
	body := map[string]any{
		"machineNum":  req.MachineNum,
		"requestId":   req.RequestID,
		"callbackUrl": req.CallbackURL,
		"buyInfos":    infos,
	}
	return c.callBool(ctx, http.MethodPost, "/api/v1/business/output", body)
}

// Revoke 撤销访问令牌。
func (c *Client) Revoke(ctx context.Context) error {
	if err := c.do(ctx, http.MethodPost, "/api/v1/auth/revoke", nil, nil, true); err != nil {
		return err
	}
	c.tokens.Invalidate(ctx)
	return nil
}

func (c *Client) callBool(ctx context.Context, method, path string, body any) (bool, error) {
	var ok bool
	if err := c.call(ctx, method, path, body, &ok); err != nil {
		return false, err
	}
	return ok, nil
}
