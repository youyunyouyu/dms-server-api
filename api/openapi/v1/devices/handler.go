// Package devices 是开放 API 的设备查询 / 指令下发接入层。
//
// URL 前缀：/open/v1/devices（由 api/openapi/v1 挂载 open-api 认证与 scope 中间件）
//
// 设计要点：
//   - 本包只负责 HTTP 协议相关工作。
//   - 当前为骨架实现（stub），正式实现时替换为真实业务逻辑。
package devices

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"dms-server-api/pkg/response"
)

// Handler 封装开放 API 设备相关 HTTP Handler。
// 所有 Handler 依赖 open-api 认证与 scope 中间件已执行。
type Handler struct{}

// New 构造 Handler。
func New() *Handler { return &Handler{} }

// List 处理 GET /open/v1/devices。
//
//	@Summary		查询设备列表
//	@Description	第三方应用查询自己授权范围内的设备列表（需 scope: devices:read）。
//	@Tags			open-devices
//	@Produce		json
//	@Success		200	{object}	response.Response{data=[]any}
//	@Failure		401	{object}	response.Response
//	@Failure		403	{object}	response.Response
//	@Router			/open/v1/devices [get]
func (h *Handler) List(c *gin.Context) {
	response.OK(c, []any{}) // scaffold 返回空列表
}

// Get 处理 GET /open/v1/devices/:id。
//
//	@Summary		查询设备详情
//	@Description	第三方应用查询单个设备详情（需 scope: devices:read）。
//	@Tags			open-devices
//	@Produce		json
//	@Param			id	path		int	true	"设备 ID"
//	@Success		200	{object}	response.Response{data=any}
//	@Failure		401	{object}	response.Response
//	@Failure		403	{object}	response.Response
//	@Failure		404	{object}	response.Response
//	@Router			/open/v1/devices/{id} [get]
func (h *Handler) Get(c *gin.Context) {
	response.Error(c, http.StatusNotImplemented, http.StatusNotImplemented, "device detail not implemented")
}

// Status 处理 GET /open/v1/devices/:id/status。
//
//	@Summary		查询设备状态
//	@Description	第三方应用查询设备当前在线状态（需 scope: devices:read）。
//	@Tags			open-devices
//	@Produce		json
//	@Param			id	path		int	true	"设备 ID"
//	@Success		200	{object}	response.Response{data=any}
//	@Failure		401	{object}	response.Response
//	@Failure		403	{object}	response.Response
//	@Router			/open/v1/devices/{id}/status [get]
func (h *Handler) Status(c *gin.Context) {
	response.Error(c, http.StatusNotImplemented, http.StatusNotImplemented, "device status not implemented")
}

// SendCommand 处理 POST /open/v1/devices/:id/commands。
//
//	@Summary		下发设备指令
//	@Description	第三方应用向指定设备下发指令（需 scope: commands:send）。
//	@Tags			open-devices
//	@Accept			json
//	@Produce		json
//	@Param			id	path		int	true	"设备 ID"
//	@Success		200	{object}	response.Response{data=any}
//	@Failure		400	{object}	response.Response
//	@Failure		401	{object}	response.Response
//	@Failure		403	{object}	response.Response
//	@Router			/open/v1/devices/{id}/commands [post]
func (h *Handler) SendCommand(c *gin.Context) {
	response.Error(c, http.StatusNotImplemented, http.StatusNotImplemented, "device command not implemented")
}
