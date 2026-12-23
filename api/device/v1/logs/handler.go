// Package logs 是设备端日志上报接入层。
//
// URL：POST /api/device/v1/logs（device-api 认证，非幂等）
package logs

import (
	"net/http"

	"github.com/gin-gonic/gin"

	devhttpx "dms-server-api/api/device/v1/internal/httpx"
	devicecommmodel "dms-server-api/modules/devicecomm/model"
	"dms-server-api/modules/devicecomm/service"
	"dms-server-api/pkg/response"
)

// Handler 封装设备日志上报接口。
type Handler struct {
	svc *service.Service
}

// New 通过构造函数注入 Service。
func New(svc *service.Service) *Handler { return &Handler{svc: svc} }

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
	deviceID, ok := devhttpx.DeviceID(c)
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
		devhttpx.MapCommError(c, err)
		return
	}
	response.OK(c, nil)
}
