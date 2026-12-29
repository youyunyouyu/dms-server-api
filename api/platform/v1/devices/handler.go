// Package devices 是平台管理端的设备管理接入层。
//
// URL 前缀：/api/platform/v1/devices
//
// 职责：
//   - 设备 CRUD（handler.go，modules/device/service）
//   - 设备治理：凭证 / 指纹 / 启停（credential.go，modules/deviceidentity/service）
//
// 设计要点：
//   - 本包只负责 HTTP 协议相关工作；业务逻辑位于 modules/*。
//   - 通过构造函数注入 Service，不持有全局变量。
//   - 路径参数统一使用 :id（规避 gin wildcard 命名冲突）。
package devices

import (
	"github.com/gin-gonic/gin"

	"dms-server-api/modules/device/model"
	"dms-server-api/modules/device/service"
	"dms-server-api/pkg/ginx"
)

// Handler 封装 device 模块的 CRUD HTTP Handler。
type Handler struct {
	svc *service.Service
}

// New 通过构造函数注入 Service。
func New(svc *service.Service) *Handler {
	return &Handler{svc: svc}
}

// Create 处理 POST /api/platform/v1/devices。
//
//	@Summary		创建 device
//	@Description	创建新 device
//	@Tags			device
//	@Accept			json
//	@Produce		json
//	@Param			device	body		model.CreateDeviceRequest	true	"请求体"
//	@Success		200		{object} ginx.Response{data=model.Device}
//	@Failure		400		{object} ginx.Response
//	@Failure		409		{object} ginx.Response
//	@Router			/api/platform/v1/devices [post]
func (h *Handler) Create(c *gin.Context) {
	ctx := ginx.Wrap(c)

	var req model.CreateDeviceRequest
	if !ctx.DecodeJSON(&req) {
		return
	}

	device, err := h.svc.CreateDevice(ctx.Request.Context(), req)
	h.respond(ctx, device, err)
}

// Get 处理 GET /api/platform/v1/devices/:id。
//
//	@Summary		获取单个 device
//	@Description	按 ID 获取 device
//	@Tags			device
//	@Produce		json
//	@Param			id	path		int	true	"ID"
//	@Success		200	{object} ginx.Response{data=model.Device}
//	@Failure		404	{object} ginx.Response
//	@Router			/api/platform/v1/devices/{id} [get]
func (h *Handler) Get(c *gin.Context) {
	ctx := ginx.Wrap(c)
	device, err := h.svc.GetDeviceByIDStr(ctx.Request.Context(), ctx.Param("id"))
	h.respond(ctx, device, err)
}

// List 处理 GET /api/platform/v1/devices?page=1&size=10。
// 参数缺失时使用默认 page=1 / size=10。
//
//	@Summary		分页查询 devices
//	@Description	支持按 page/size 分页
//	@Tags			device
//	@Produce		json
//	@Param			page	query		int		false	"页码"
//	@Param			size	query		int		false	"每页数量"
//	@Success		200		{object} ginx.Response{data=model.ListDeviceResponse}
//	@Router			/api/platform/v1/devices [get]
func (h *Handler) List(c *gin.Context) {
	ctx := ginx.Wrap(c)

	page, size := ctx.Pagination(1, 10)

	resp, err := h.svc.ListDevice(ctx.Request.Context(), page, size)
	h.respond(ctx, resp, err)
}

// Update 处理 PUT /api/platform/v1/devices/:id。
//
//	@Summary		更新 device
//	@Description	按 ID 更新字段，支持部分更新
//	@Tags			device
//	@Accept			json
//	@Produce		json
//	@Param			id		path						int					true	"ID"
//	@Param			device	body						model.UpdateDeviceRequest	true	"更新字段"
//	@Success		200		{object} ginx.Response{data=model.Device}
//	@Failure		404		{object} ginx.Response
//	@Router			/api/platform/v1/devices/{id} [put]
func (h *Handler) Update(c *gin.Context) {
	ctx := ginx.Wrap(c)

	var req model.UpdateDeviceRequest
	if !ctx.DecodeJSON(&req) {
		return
	}

	device, err := h.svc.UpdateDeviceByIDStr(ctx.Request.Context(), ctx.Param("id"), req)
	h.respond(ctx, device, err)
}

// Delete 处理 DELETE /api/platform/v1/devices/:id。
//
//	@Summary		删除 device
//	@Description	按 ID 删除
//	@Tags			device
//	@Produce		json
//	@Param			id	path		int	true	"ID"
//	@Success		200	{object} ginx.Response
//	@Failure		404	{object} ginx.Response
//	@Router			/api/platform/v1/devices/{id} [delete]
func (h *Handler) Delete(c *gin.Context) {
	ctx := ginx.Wrap(c)
	err := h.svc.DeleteDeviceByIDStr(ctx.Request.Context(), ctx.Param("id"))
	h.respond(ctx, nil, err)
}
