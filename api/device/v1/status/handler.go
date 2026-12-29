// Package status 是设备端状态上报接入层。
//
// URL：POST /api/device/v1/status（device-api 认证，幂等）
package status

import (
	"net/http"

	"github.com/gin-gonic/gin"

	devhttpx "dms-server-api/api/device/v1/internal/httpx"
	devicecommmodel "dms-server-api/modules/devicecomm/model"
	"dms-server-api/modules/devicecomm/service"
	"dms-server-api/pkg/ginx"
)

// Handler 封装设备状态上报接口。
type Handler struct {
	svc *service.Service
}

// New 通过构造函数注入 Service。
func New(svc *service.Service) *Handler { return &Handler{svc: svc} }

// ReportStatus POST /api/device/v1/status
//
//	@Summary		上报设备状态
//	@Description	设备上报当前运行状态（幂等）。
//	@Tags			device-comm
//	@Accept			json
//	@Produce		json
//	@Param			req	body		devicecommmodel.StatusRequest	true	"状态请求"
//	@Success		200	{object}	ginx.Response
//	@Failure		400	{object}	ginx.Response
//	@Failure		401	{object}	ginx.Response
//	@Router			/api/device/v1/status [post]
func (h *Handler) ReportStatus(c *gin.Context) {
	ctx := ginx.Wrap(c)

	deviceID, ok := devhttpx.DeviceID(ctx)
	if !ok {
		ctx.FailWith(http.StatusUnauthorized, "invalid device principal")
		return
	}
	var req devicecommmodel.StatusRequest
	if !ctx.DecodeJSON(&req) {
		return
	}
	if err := h.svc.ReportStatus(ctx.Request.Context(), deviceID, req); err != nil {
		devhttpx.MapCommError(ctx, err)
		return
	}
	ctx.Success(nil)
}
