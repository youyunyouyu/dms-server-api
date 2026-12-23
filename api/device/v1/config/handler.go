// Package config 是设备端配置拉取 / 确认接入层。
//
// URL：
//
//	GET  /api/device/v1/config      （device-api 认证，幂等）
//	POST /api/device/v1/config/ack  （device-api 认证，幂等）
package config

import (
	"net/http"

	"github.com/gin-gonic/gin"

	devhttpx "dms-server-api/api/device/v1/internal/httpx"
	devicecommmodel "dms-server-api/modules/devicecomm/model"
	"dms-server-api/modules/devicecomm/service"
	"dms-server-api/pkg/response"
)

// Handler 封装设备配置接口。
type Handler struct {
	svc *service.Service
}

// New 通过构造函数注入 Service。
func New(svc *service.Service) *Handler { return &Handler{svc: svc} }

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
	deviceID, ok := devhttpx.DeviceID(c)
	if !ok {
		response.Error(c, http.StatusUnauthorized, http.StatusUnauthorized, "invalid device principal")
		return
	}
	cfg, err := h.svc.GetConfig(c.Request.Context(), deviceID)
	if err != nil {
		devhttpx.MapCommError(c, err)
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
	deviceID, ok := devhttpx.DeviceID(c)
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
		devhttpx.MapCommError(c, err)
		return
	}
	response.OK(c, nil)
}
