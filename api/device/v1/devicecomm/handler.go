// Package devicecomm 是设备端的设备通信接入层。
//
// URL 前缀：/api/device/v1（由调用方挂载 device-api 认证中间件）
//
// 职责：心跳 / 配置 / 状态 / 事件 / 日志上报。
// 所有接口按幂等设计（同一份数据重复上报不应产生副作用）。
//
// 设计要点：
//   - 本包只负责 HTTP 协议相关工作；业务逻辑位于 modules/devicecomm/service。
//   - 指令下发走 Centrifugo WebSocket，不走 HTTP API。
package devicecomm

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"dms-server-api/internal/auth"
	devicecommmodel "dms-server-api/modules/devicecomm/model"
	"dms-server-api/modules/devicecomm/service"
	"dms-server-api/pkg/response"
)

// Handler 封装 devicecomm 模块 HTTP Handler。
// 所有 Handler 依赖 device-api 认证中间件已执行，Principal 类型 = "device"。
type Handler struct {
	svc *service.Service
}

// New 通过构造函数注入 Service。
func New(svc *service.Service) *Handler { return &Handler{svc: svc} }

func deviceIDFromContext(c *gin.Context) (uint64, bool) {
	p, err := auth.GetPrincipal(c)
	if err != nil {
		return 0, false
	}
	if p.Type != "device" {
		return 0, false
	}
	id, err := strconv.ParseUint(p.ID, 10, 64)
	if err != nil {
		return 0, false
	}
	return id, true
}

// Heartbeat POST /api/device/v1/heartbeat
//
//	@Summary		设备心跳
//	@Description	设备定时上报心跳（幂等）。
//	@Tags			device-comm
//	@Accept			json
//	@Produce		json
//	@Param			req	body		devicecommmodel.HeartbeatRequest	true	"心跳请求"
//	@Success		200	{object}	response.Response{data=devicecommmodel.HeartbeatResponse}
//	@Failure		400	{object}	response.Response
//	@Failure		401	{object}	response.Response
//	@Failure		404	{object}	response.Response
//	@Failure		503	{object}	response.Response
//	@Router			/api/device/v1/heartbeat [post]
func (h *Handler) Heartbeat(c *gin.Context) {
	deviceID, ok := deviceIDFromContext(c)
	if !ok {
		response.Error(c, http.StatusUnauthorized, http.StatusUnauthorized, "invalid device principal")
		return
	}
	var req devicecommmodel.HeartbeatRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, http.StatusBadRequest, err.Error())
		return
	}
	resp, err := h.svc.Heartbeat(c.Request.Context(), deviceID, req)
	if err != nil {
		h.mapError(c, err)
		return
	}
	response.OK(c, resp)
}

// GetConfig GET /api/device/v1/config
//
//	@Summary		拉取设备配置
//	@Description	设备拉取最新配置（幂等）。
//	@Tags			device-comm
//	@Produce		json
//	@Success		200	{object}	response.Response{data=devicecommmodel.ConfigResponse}
//	@Failure		401	{object}	response.Response
//	@Router			/api/device/v1/config [get]
func (h *Handler) GetConfig(c *gin.Context) {
	deviceID, ok := deviceIDFromContext(c)
	if !ok {
		response.Error(c, http.StatusUnauthorized, http.StatusUnauthorized, "invalid device principal")
		return
	}
	cfg, err := h.svc.GetConfig(c.Request.Context(), deviceID)
	if err != nil {
		h.mapError(c, err)
		return
	}
	response.OK(c, cfg)
}

// AckConfig POST /api/device/v1/config/ack
//
//	@Summary		配置确认
//	@Description	设备确认已应用某版本配置（幂等）。
//	@Tags			device-comm
//	@Accept			json
//	@Produce		json
//	@Param			req	body		devicecommmodel.ConfigAckRequest	true	"确认请求"
//	@Success		200	{object}	response.Response
//	@Failure		400	{object}	response.Response
//	@Failure		401	{object}	response.Response
//	@Router			/api/device/v1/config/ack [post]
func (h *Handler) AckConfig(c *gin.Context) {
	deviceID, ok := deviceIDFromContext(c)
	if !ok {
		response.Error(c, http.StatusUnauthorized, http.StatusUnauthorized, "invalid device principal")
		return
	}
	var req devicecommmodel.ConfigAckRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, http.StatusBadRequest, err.Error())
		return
	}
	if err := h.svc.AckConfig(c.Request.Context(), deviceID, req); err != nil {
		h.mapError(c, err)
		return
	}
	response.OK(c, nil)
}

// ReportStatus POST /api/device/v1/status
//
//	@Summary		上报设备状态
//	@Description	设备上报当前运行状态（幂等）。
//	@Tags			device-comm
//	@Accept			json
//	@Produce		json
//	@Param			req	body		devicecommmodel.StatusRequest	true	"状态请求"
//	@Success		200	{object}	response.Response
//	@Failure		400	{object}	response.Response
//	@Failure		401	{object}	response.Response
//	@Router			/api/device/v1/status [post]
func (h *Handler) ReportStatus(c *gin.Context) {
	deviceID, ok := deviceIDFromContext(c)
	if !ok {
		response.Error(c, http.StatusUnauthorized, http.StatusUnauthorized, "invalid device principal")
		return
	}
	var req devicecommmodel.StatusRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, http.StatusBadRequest, err.Error())
		return
	}
	if err := h.svc.ReportStatus(c.Request.Context(), deviceID, req); err != nil {
		h.mapError(c, err)
		return
	}
	response.OK(c, nil)
}

// ReportEvent POST /api/device/v1/events
//
//	@Summary		上报设备事件
//	@Description	设备上报事件（event_id 去重，幂等）。
//	@Tags			device-comm
//	@Accept			json
//	@Produce		json
//	@Param			req	body		devicecommmodel.EventRequest	true	"事件请求"
//	@Success		200	{object}	response.Response
//	@Failure		400	{object}	response.Response
//	@Failure		401	{object}	response.Response
//	@Router			/api/device/v1/events [post]
func (h *Handler) ReportEvent(c *gin.Context) {
	deviceID, ok := deviceIDFromContext(c)
	if !ok {
		response.Error(c, http.StatusUnauthorized, http.StatusUnauthorized, "invalid device principal")
		return
	}
	var req devicecommmodel.EventRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, http.StatusBadRequest, err.Error())
		return
	}
	if err := h.svc.ReportEvent(c.Request.Context(), deviceID, req); err != nil {
		h.mapError(c, err)
		return
	}
	response.OK(c, nil)
}

// ReportLog POST /api/device/v1/logs
//
//	@Summary		上报设备日志
//	@Description	设备上报日志（非幂等，每次都会写入）。
//	@Tags			device-comm
//	@Accept			json
//	@Produce		json
//	@Param			req	body		devicecommmodel.LogRequest	true	"日志请求"
//	@Success		200	{object}	response.Response
//	@Failure		400	{object}	response.Response
//	@Failure		401	{object}	response.Response
//	@Router			/api/device/v1/logs [post]
func (h *Handler) ReportLog(c *gin.Context) {
	deviceID, ok := deviceIDFromContext(c)
	if !ok {
		response.Error(c, http.StatusUnauthorized, http.StatusUnauthorized, "invalid device principal")
		return
	}
	var req devicecommmodel.LogRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, http.StatusBadRequest, err.Error())
		return
	}
	if err := h.svc.ReportLog(c.Request.Context(), deviceID, req); err != nil {
		h.mapError(c, err)
		return
	}
	response.OK(c, nil)
}

func (h *Handler) mapError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, service.ErrDeviceNotFound):
		response.Error(c, http.StatusNotFound, http.StatusNotFound, err.Error())
	case errors.Is(err, service.ErrServiceUnavailable):
		response.Error(c, http.StatusServiceUnavailable, http.StatusServiceUnavailable, err.Error())
	default:
		response.Fail(c, err)
	}
}
