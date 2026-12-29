// Package events 是设备端事件上报接入层。
//
// URL：POST /api/device/v1/events（device-api 认证，按 event_id 去重）
package events

import (
	"net/http"

	"github.com/gin-gonic/gin"

	devhttpx "dms-server-api/api/device/v1/internal/httpx"
	devicecommmodel "dms-server-api/modules/devicecomm/model"
	"dms-server-api/modules/devicecomm/service"
	"dms-server-api/pkg/ginx"
)

// Handler 封装设备事件上报接口。
type Handler struct {
	svc *service.Service
}

// New 通过构造函数注入 Service。
func New(svc *service.Service) *Handler { return &Handler{svc: svc} }

// ReportEvent POST /api/device/v1/events
//
//	@Summary		上报设备事件
//	@Description	设备上报事件（event_id 去重，幂等）。
//	@Tags			device-comm
//	@Accept			json
//	@Produce		json
//	@Param			req	body		devicecommmodel.EventRequest	true	"事件请求"
//	@Success		200	{object}	ginx.Response
//	@Failure		400	{object}	ginx.Response
//	@Failure		401	{object}	ginx.Response
//	@Router			/api/device/v1/events [post]
func (h *Handler) ReportEvent(c *gin.Context) {
	ctx := ginx.Wrap(c)

	deviceID, ok := devhttpx.DeviceID(ctx)
	if !ok {
		ctx.FailWith(http.StatusUnauthorized, "invalid device principal")
		return
	}
	var req devicecommmodel.EventRequest
	if !ctx.DecodeJSON(&req) {
		return
	}
	if err := h.svc.ReportEvent(ctx.Request.Context(), deviceID, req); err != nil {
		devhttpx.MapCommError(ctx, err)
		return
	}
	ctx.Success(nil)
}
