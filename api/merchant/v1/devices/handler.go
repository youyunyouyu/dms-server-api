// Package devices 是商家管理端的第三方设备接入层。
//
// URL 前缀：/api/merchant/v1/devices
//
// 路径参数使用对外 MID（/devices/{mid}），厂商机器编号与货道 ID 均不对外暴露。
package devices

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	devicelib "dms-server-api/integrations/device"
	"dms-server-api/modules/integration/model"
	"dms-server-api/modules/integration/service"
	"dms-server-api/pkg/ginx"
)

// Handler 第三方设备查询与操作接口。
type Handler struct {
	svc *service.Service
}

// New 构造 Handler。
func New(svc *service.Service) *Handler { return &Handler{svc: svc} }

// List GET /devices
//
//	@Summary		第三方设备列表
//	@Tags			integration-device
//	@Produce		json
//	@Param			page			query		int		false	"页码"
//	@Param			size			query		int		false	"每页数量"
//	@Param			keyword			query		string	false	"名称/地址/MID 关键字"
//	@Param			online_status	query		string	false	"online/offline/unknown"
//	@Param			account_id		query		int		false	"绑定账号 ID，缺省取当前商家唯一绑定"
//	@Success		200				{object}	ginx.Response{data=model.DevicePage}
//	@Router			/api/merchant/v1/devices [get]
func (h *Handler) List(c *gin.Context) {
	ctx := ginx.Wrap(c)
	merchantID, ok := merchantIDFromContext(ctx)
	if !ok {
		ctx.FailWith(http.StatusInternalServerError, "merchant context missing")
		return
	}
	page, size := ctx.Pagination(1, 20)
	q := model.DeviceQuery{
		Page:         page,
		Size:         size,
		Keyword:      ctx.Query("keyword"),
		OnlineStatus: ctx.Query("online_status"),
	}
	result, err := h.svc.ListDevices(ctx.Request.Context(), merchantID, accountIDParam(ctx), q)
	if err != nil {
		mapError(ctx, err)
		return
	}
	ctx.Success(result)
}

// Get GET /devices/:mid
//
//	@Summary		第三方设备详情
//	@Tags			integration-device
//	@Produce		json
//	@Param			mid	path		string	true	"设备 MID"
//	@Success		200	{object}	ginx.Response{data=model.DeviceItem}
//	@Router			/api/merchant/v1/devices/{mid} [get]
func (h *Handler) Get(c *gin.Context) {
	ctx := ginx.Wrap(c)
	d, ok := h.resolve(ctx)
	if !ok {
		return
	}
	item, err := h.svc.GetDevice(ctx.Request.Context(), d.merchantID, d.accountID, d.deviceID)
	if err != nil {
		mapError(ctx, err)
		return
	}
	ctx.Success(item)
}

// Boxes GET /devices/:mid/boxes
//
//	@Summary		设备货道
//	@Tags			integration-device
//	@Produce		json
//	@Param			mid	path		string	true	"设备 MID"
//	@Success		200	{object}	ginx.Response{data=[]model.BoxItem}
//	@Router			/api/merchant/v1/devices/{mid}/boxes [get]
func (h *Handler) Boxes(c *gin.Context) {
	ctx := ginx.Wrap(c)
	d, ok := h.resolve(ctx)
	if !ok {
		return
	}
	items, err := h.svc.ListBoxes(ctx.Request.Context(), d.merchantID, d.accountID, d.deviceID)
	if err != nil {
		mapError(ctx, err)
		return
	}
	ctx.Success(gin.H{"items": items})
}

// Args GET /devices/:mid/args
//
//	@Summary		设备参数
//	@Tags			integration-device
//	@Produce		json
//	@Param			mid	path		string	true	"设备 MID"
//	@Success		200	{object}	ginx.Response{data=[]model.ArgGroupItem}
//	@Router			/api/merchant/v1/devices/{mid}/args [get]
func (h *Handler) Args(c *gin.Context) {
	ctx := ginx.Wrap(c)
	d, ok := h.resolve(ctx)
	if !ok {
		return
	}
	items, err := h.svc.ListArgs(ctx.Request.Context(), d.merchantID, d.accountID, d.deviceID)
	if err != nil {
		mapError(ctx, err)
		return
	}
	ctx.Success(gin.H{"items": items})
}

// Products GET /devices/:mid/products
//
//	@Summary		商品列表（厂商商品为账号级）
//	@Tags			integration-device
//	@Produce		json
//	@Param			mid		path		string	true	"设备 MID"
//	@Param			page	query		int		false	"页码"
//	@Param			size	query		int		false	"每页数量"
//	@Success		200		{object}	ginx.Response
//	@Router			/api/merchant/v1/devices/{mid}/products [get]
func (h *Handler) Products(c *gin.Context) {
	ctx := ginx.Wrap(c)
	d, ok := h.resolve(ctx)
	if !ok {
		return
	}
	page, size := ctx.Pagination(1, 20)
	items, total, err := h.svc.ListProducts(ctx.Request.Context(), d.merchantID, d.accountID, page, size)
	if err != nil {
		mapError(ctx, err)
		return
	}
	ctx.Success(gin.H{"items": items, "total": total})
}

// Orders GET /devices/:mid/orders
//
//	@Summary		设备订单
//	@Tags			integration-device
//	@Produce		json
//	@Param			mid		path		string	true	"设备 MID"
//	@Param			page	query		int		false	"页码"
//	@Param			size	query		int		false	"每页数量"
//	@Success		200		{object}	ginx.Response
//	@Router			/api/merchant/v1/devices/{mid}/orders [get]
func (h *Handler) Orders(c *gin.Context) {
	ctx := ginx.Wrap(c)
	d, ok := h.resolve(ctx)
	if !ok {
		return
	}
	page, size := ctx.Pagination(1, 20)
	items, total, err := h.svc.ListOrders(ctx.Request.Context(), d.merchantID, d.accountID, d.deviceID, page, size)
	if err != nil {
		mapError(ctx, err)
		return
	}
	ctx.Success(gin.H{"items": items, "total": total})
}

// Incomes GET /devices/:mid/incomes
//
//	@Summary		设备分时收益
//	@Tags			integration-device
//	@Produce		json
//	@Param			mid			path		string	true	"设备 MID"
//	@Param			begin_time	query		string	false	"开始时间（RFC3339 或 2006-01-02 15:04:05，默认 24 小时前）"
//	@Param			end_time	query		string	false	"结束时间（默认当前）"
//	@Success		200			{object}	ginx.Response
//	@Router			/api/merchant/v1/devices/{mid}/incomes [get]
func (h *Handler) Incomes(c *gin.Context) {
	ctx := ginx.Wrap(c)
	d, ok := h.resolve(ctx)
	if !ok {
		return
	}
	begin, end, err := parseTimeRange(ctx)
	if err != nil {
		ctx.FailWith(http.StatusBadRequest, err.Error())
		return
	}
	items, err := h.svc.ListIncomes(ctx.Request.Context(), d.merchantID, d.accountID, d.deviceID, begin, end)
	if err != nil {
		mapError(ctx, err)
		return
	}
	ctx.Success(gin.H{"items": items})
}

// Faults GET /devices/:mid/faults
//
//	@Summary		设备故障
//	@Tags			integration-device
//	@Produce		json
//	@Param			mid			path		string	true	"设备 MID"
//	@Param			begin_time	query		string	false	"开始时间（默认 7 天前）"
//	@Param			end_time	query		string	false	"结束时间（默认当前）"
//	@Success		200			{object}	ginx.Response
//	@Router			/api/merchant/v1/devices/{mid}/faults [get]
func (h *Handler) Faults(c *gin.Context) {
	ctx := ginx.Wrap(c)
	d, ok := h.resolve(ctx)
	if !ok {
		return
	}
	begin, end, err := parseTimeRange(ctx)
	if err != nil {
		ctx.FailWith(http.StatusBadRequest, err.Error())
		return
	}
	items, err := h.svc.ListFaults(ctx.Request.Context(), d.merchantID, d.accountID, d.deviceID, begin, end)
	if err != nil {
		mapError(ctx, err)
		return
	}
	ctx.Success(gin.H{"items": items})
}

// Commands GET /devices/:mid/commands
//
//	@Summary		设备命令流水
//	@Tags			integration-device
//	@Produce		json
//	@Param			mid		path		string	true	"设备 MID"
//	@Param			limit	query		int		false	"返回条数，默认 20"
//	@Success		200		{object}	ginx.Response
//	@Router			/api/merchant/v1/devices/{mid}/commands [get]
func (h *Handler) Commands(c *gin.Context) {
	ctx := ginx.Wrap(c)
	d, ok := h.resolve(ctx)
	if !ok {
		return
	}
	items, err := h.svc.ListCommands(ctx.Request.Context(), d.merchantID, d.accountID, d.deviceID, queryInt(ctx, "limit", 20))
	if err != nil {
		mapError(ctx, err)
		return
	}
	ctx.Success(gin.H{"items": items})
}

// UpdateBoxes POST /devices/:mid/boxes/batch-update
//
//	@Summary		批量修改货道
//	@Tags			integration-device
//	@Accept			json
//	@Produce		json
//	@Param			mid	path		string								true	"设备 MID"
//	@Param			req	body		model.BatchUpdateBoxesRequest	true	"批量修改请求"
//	@Success		200	{object}	ginx.Response{data=model.OperationResult}
//	@Router			/api/merchant/v1/devices/{mid}/boxes/batch-update [post]
func (h *Handler) UpdateBoxes(c *gin.Context) {
	ctx := ginx.Wrap(c)
	d, ok := h.resolve(ctx)
	if !ok {
		return
	}
	var req model.BatchUpdateBoxesRequest
	if !ctx.DecodeJSON(&req) {
		return
	}
	result, err := h.svc.UpdateBoxes(ctx.Request.Context(), d.merchantID, d.accountID, d.deviceID, req)
	if err != nil {
		mapError(ctx, err)
		return
	}
	ctx.Success(result)
}

// FillFull POST /devices/:mid/boxes/fill-full
//
//	@Summary		一键补满
//	@Tags			integration-device
//	@Produce		json
//	@Param			mid	path		string	true	"设备 MID"
//	@Success		200	{object}	ginx.Response{data=model.OperationResult}
//	@Router			/api/merchant/v1/devices/{mid}/boxes/fill-full [post]
func (h *Handler) FillFull(c *gin.Context) {
	ctx := ginx.Wrap(c)
	d, ok := h.resolve(ctx)
	if !ok {
		return
	}
	result, err := h.svc.FillFull(ctx.Request.Context(), d.merchantID, d.accountID, d.deviceID)
	if err != nil {
		mapError(ctx, err)
		return
	}
	ctx.Success(result)
}

// PowerTest POST /devices/:mid/boxes/power-test
//
//	@Summary		货道通电测试
//	@Tags			integration-device
//	@Accept			json
//	@Produce		json
//	@Param			mid	path		string						true	"设备 MID"
//	@Param			req	body		model.PowerTestRequest	true	"通电测试请求"
//	@Success		200	{object}	ginx.Response{data=model.OperationResult}
//	@Router			/api/merchant/v1/devices/{mid}/boxes/power-test [post]
func (h *Handler) PowerTest(c *gin.Context) {
	ctx := ginx.Wrap(c)
	d, ok := h.resolve(ctx)
	if !ok {
		return
	}
	var req model.PowerTestRequest
	if !ctx.DecodeJSON(&req) {
		return
	}
	result, err := h.svc.PowerTest(ctx.Request.Context(), d.merchantID, d.accountID, d.deviceID, req.BoxNums)
	if err != nil {
		mapError(ctx, err)
		return
	}
	ctx.Success(result)
}

// UpdateArgs POST /devices/:mid/args/batch-update
//
//	@Summary		批量修改参数
//	@Tags			integration-device
//	@Accept			json
//	@Produce		json
//	@Param			mid	path		string						true	"设备 MID"
//	@Param			req	body		model.UpdateArgsRequest	true	"参数批量修改请求"
//	@Success		200	{object}	ginx.Response{data=model.OperationResult}
//	@Router			/api/merchant/v1/devices/{mid}/args/batch-update [post]
func (h *Handler) UpdateArgs(c *gin.Context) {
	ctx := ginx.Wrap(c)
	d, ok := h.resolve(ctx)
	if !ok {
		return
	}
	var req model.UpdateArgsRequest
	if !ctx.DecodeJSON(&req) {
		return
	}
	result, err := h.svc.UpdateArgs(ctx.Request.Context(), d.merchantID, d.accountID, d.deviceID, req.Args)
	if err != nil {
		mapError(ctx, err)
		return
	}
	ctx.Success(result)
}

// Output POST /devices/:mid/output
//
//	@Summary		驱动出货
//	@Description	返回命令处于 dispatched，最终结果通过厂商回调更新。
//	@Tags			integration-device
//	@Accept			json
//	@Produce		json
//	@Param			mid	path		string					true	"设备 MID"
//	@Param			req	body		model.OutputRequest	true	"出货请求"
//	@Success		200	{object}	ginx.Response{data=model.OperationResult}
//	@Router			/api/merchant/v1/devices/{mid}/output [post]
func (h *Handler) Output(c *gin.Context) {
	ctx := ginx.Wrap(c)
	d, ok := h.resolve(ctx)
	if !ok {
		return
	}
	var req model.OutputRequest
	if !ctx.DecodeJSON(&req) {
		return
	}
	result, err := h.svc.Output(ctx.Request.Context(), d.merchantID, d.accountID, d.deviceID, req)
	if err != nil {
		mapError(ctx, err)
		return
	}
	ctx.Success(result)
}

// resolved 请求上下文中的商家/账号/设备。
type resolved struct {
	merchantID uint64
	accountID  uint64
	deviceID   uint64
}

// resolve 统一解析商家身份与 :mid。
func (h *Handler) resolve(ctx *ginx.Context) (resolved, bool) {
	merchantID, ok := merchantIDFromContext(ctx)
	if !ok {
		ctx.FailWith(http.StatusInternalServerError, "merchant context missing")
		return resolved{}, false
	}
	accountID := accountIDParam(ctx)
	deviceID, err := h.svc.ResolveDeviceID(ctx.Request.Context(), merchantID, accountID, ctx.Param("mid"))
	if err != nil {
		mapError(ctx, err)
		return resolved{}, false
	}
	return resolved{merchantID: merchantID, accountID: accountID, deviceID: deviceID}, true
}

func merchantIDFromContext(ctx *ginx.Context) (uint64, bool) {
	v, ok := ctx.Get("merchant_id")
	if !ok {
		return 0, false
	}
	id, ok := v.(uint64)
	return id, ok
}

func accountIDParam(ctx *ginx.Context) uint64 {
	id, err := strconv.ParseUint(ctx.Query("account_id"), 10, 64)
	if err != nil {
		return 0
	}
	return id
}

func queryInt(ctx *ginx.Context, key string, def int) int {
	v := ctx.Query(key)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}

// parseTimeRange 解析可选的 begin_time / end_time。
func parseTimeRange(ctx *ginx.Context) (time.Time, time.Time, error) {
	parse := func(key string) (time.Time, error) {
		raw := ctx.Query(key)
		if raw == "" {
			return time.Time{}, nil
		}
		return devicelib.ParseTime(raw, 8)
	}
	begin, err := parse("begin_time")
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	end, err := parse("end_time")
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	return begin, end, nil
}
