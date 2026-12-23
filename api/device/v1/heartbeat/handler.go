// Package heartbeat 是设备端心跳上报接入层。
//
// URL：POST /api/device/v1/heartbeat（device-api 认证，幂等）
package heartbeat

import (
	"net/http"

	"github.com/gin-gonic/gin"

	devhttpx "dms-server-api/api/device/v1/internal/httpx"
	devicecommmodel "dms-server-api/modules/devicecomm/model"
	"dms-server-api/modules/devicecomm/service"
	"dms-server-api/pkg/response"
)

// Handler 封装设备心跳接口。
type Handler struct {
	svc *service.Service
}

// New 通过构造函数注入 Service。
func New(svc *service.Service) *Handler { return &Handler{svc: svc} }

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
	deviceID, ok := devhttpx.DeviceID(c)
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
		devhttpx.MapCommError(c, err)
		return
	}
	response.OK(c, resp)
}
