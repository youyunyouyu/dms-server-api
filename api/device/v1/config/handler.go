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
	"dms-server-api/pkg/ginx"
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
//	@Success		200	{object}	ginx.Response{data=devicecommmodel.ConfigResponse}
//	@Failure		401	{object}	ginx.Response
//	@Router			/api/device/v1/config [get]
func (h *Handler) GetConfig(c *gin.Context) {
	ctx := ginx.Wrap(c)

	deviceID, ok := devhttpx.DeviceID(ctx)
	if !ok {
		ctx.FailWith(http.StatusUnauthorized, "invalid device principal")
		return
	}
	cfg, err := h.svc.GetConfig(ctx.Request.Context(), deviceID)
	if err != nil {
		devhttpx.MapCommError(ctx, err)
		return
	}
	ctx.Success(cfg)
}

// AckConfig POST /api/device/v1/config/ack
//
//	@Summary		配置确认
//	@Description	设备确认已应用某版本配置（幂等）。
//	@Tags			device-comm
//	@Accept			json
//	@Produce		json
//	@Param			req	body		devicecommmodel.ConfigAckRequest	true	"确认请求"
//	@Success		200	{object}	ginx.Response
//	@Failure		400	{object}	ginx.Response
//	@Failure		401	{object}	ginx.Response
//	@Router			/api/device/v1/config/ack [post]
func (h *Handler) AckConfig(c *gin.Context) {
	ctx := ginx.Wrap(c)

	deviceID, ok := devhttpx.DeviceID(ctx)
	if !ok {
		ctx.FailWith(http.StatusUnauthorized, "invalid device principal")
		return
	}
	var req devicecommmodel.ConfigAckRequest
	if !ctx.DecodeJSON(&req) {
		return
	}
	if err := h.svc.AckConfig(ctx.Request.Context(), deviceID, req); err != nil {
		devhttpx.MapCommError(ctx, err)
		return
	}
	ctx.Success(nil)
}
