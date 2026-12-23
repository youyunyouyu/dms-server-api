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
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"dms-server-api/modules/device/model"
	"dms-server-api/modules/device/service"
	"dms-server-api/pkg/response"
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
//	@Success		201		{object} response.Response{data=model.Device}
//	@Failure		400		{object} response.Response
//	@Failure		409		{object} response.Response
//	@Router			/api/platform/v1/devices [post]
func (h *Handler) Create(c *gin.Context) {
	var req model.CreateDeviceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, http.StatusBadRequest, err.Error())
		return
	}

	device, err := h.svc.CreateDevice(c.Request.Context(), req)
	if err != nil {
		h.mapError(c, err)
		return
	}

	c.JSON(http.StatusCreated, response.Response{
		Code:    http.StatusCreated,
		Message: "created",
		Data:    device,
	})
}

// Get 处理 GET /api/platform/v1/devices/:id。
//
//	@Summary		获取单个 device
//	@Description	按 ID 获取 device
//	@Tags			device
//	@Produce		json
//	@Param			id	path		int	true	"ID"
//	@Success		200	{object} response.Response{data=model.Device}
//	@Failure		404	{object} response.Response
//	@Router			/api/platform/v1/devices/{id} [get]
func (h *Handler) Get(c *gin.Context) {
	idStr := c.Param("id")
	device, err := h.svc.GetDeviceByIDStr(c.Request.Context(), idStr)
	if err != nil {
		h.mapError(c, err)
		return
	}
	response.OK(c, device)
}

// List 处理 GET /api/platform/v1/devices?page=1&size=10。
//
//	@Summary		分页查询 devices
//	@Description	支持按 page/size 分页
//	@Tags			device
//	@Produce		json
//	@Param			page	query		int		false	"页码"
//	@Param			size	query		int		false	"每页数量"
//	@Success		200		{object} response.Response{data=model.ListDeviceResponse}
//	@Router			/api/platform/v1/devices [get]
func (h *Handler) List(c *gin.Context) {
	page := 1
	size := 10
	if v := c.Query("page"); v != "" {
		if p, err := strconv.Atoi(v); err == nil {
			page = p
		}
	}
	if v := c.Query("size"); v != "" {
		if s, err := strconv.Atoi(v); err == nil {
			size = s
		}
	}

	resp, err := h.svc.ListDevice(c.Request.Context(), page, size)
	if err != nil {
		h.mapError(c, err)
		return
	}
	response.OK(c, resp)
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
//	@Success		200		{object} response.Response{data=model.Device}
//	@Failure		404		{object} response.Response
//	@Router			/api/platform/v1/devices/{id} [put]
func (h *Handler) Update(c *gin.Context) {
	idStr := c.Param("id")
	var req model.UpdateDeviceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, http.StatusBadRequest, err.Error())
		return
	}

	device, err := h.svc.UpdateDeviceByIDStr(c.Request.Context(), idStr, req)
	if err != nil {
		h.mapError(c, err)
		return
	}
	response.OK(c, device)
}

// Delete 处理 DELETE /api/platform/v1/devices/:id。
//
//	@Summary		删除 device
//	@Description	按 ID 删除
//	@Tags			device
//	@Produce		json
//	@Param			id	path		int	true	"ID"
//	@Success		200	{object} response.Response
//	@Failure		404	{object} response.Response
//	@Router			/api/platform/v1/devices/{id} [delete]
func (h *Handler) Delete(c *gin.Context) {
	idStr := c.Param("id")
	if err := h.svc.DeleteDeviceByIDStr(c.Request.Context(), idStr); err != nil {
		h.mapError(c, err)
		return
	}
	response.OK(c, nil)
}

// mapError 将 modules/device/service 的哨兵错误映射为 HTTP 状态码 + 统一响应。
func (h *Handler) mapError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, service.ErrDeviceNotFound):
		response.Error(c, http.StatusNotFound, http.StatusNotFound, err.Error())
	case errors.Is(err, service.ErrMidConflict):
		response.Error(c, http.StatusConflict, http.StatusConflict, err.Error())
	case errors.Is(err, service.ErrServiceUnavailable):
		response.Error(c, http.StatusServiceUnavailable, http.StatusServiceUnavailable, err.Error())
	case errors.Is(err, service.ErrInvalidPaginationPage),
		errors.Is(err, service.ErrInvalidPaginationSize):
		response.Error(c, http.StatusBadRequest, http.StatusBadRequest, err.Error())
	default:
		response.Fail(c, err)
	}
}
