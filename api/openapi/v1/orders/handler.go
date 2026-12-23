// Package orders 是开放 API 的订单查询接入层。
//
// URL 前缀：/open/v1/orders（由 api/openapi/v1 挂载 open-api 认证与 scope 中间件）
//
// 设计要点：
//   - 本包只负责 HTTP 协议相关工作。
//   - 当前为骨架实现（stub），正式实现时替换为真实业务逻辑。
package orders

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"dms-server-api/pkg/response"
)

// Handler 封装开放 API 订单相关 HTTP Handler。
// 所有 Handler 依赖 open-api 认证与 scope 中间件已执行。
type Handler struct{}

// New 构造 Handler。
func New() *Handler { return &Handler{} }

// List 处理 GET /open/v1/orders。
//
//	@Summary		查询订单列表
//	@Description	第三方应用查询自己授权范围内的订单列表（需 scope: orders:read）。
//	@Tags			open-orders
//	@Produce		json
//	@Success		200	{object}	response.Response{data=[]any}
//	@Failure		401	{object}	response.Response
//	@Failure		403	{object}	response.Response
//	@Router			/open/v1/orders [get]
func (h *Handler) List(c *gin.Context) {
	response.OK(c, []any{})
}

// Get 处理 GET /open/v1/orders/:id。
//
//	@Summary		查询订单详情
//	@Description	第三方应用查询单个订单详情（需 scope: orders:read）。
//	@Tags			open-orders
//	@Produce		json
//	@Param			id	path		int	true	"订单 ID"
//	@Success		200	{object}	response.Response{data=any}
//	@Failure		401	{object}	response.Response
//	@Failure		403	{object}	response.Response
//	@Failure		404	{object}	response.Response
//	@Router			/open/v1/orders/{id} [get]
func (h *Handler) Get(c *gin.Context) {
	response.Error(c, http.StatusNotImplemented, http.StatusNotImplemented, "order detail not implemented")
}
