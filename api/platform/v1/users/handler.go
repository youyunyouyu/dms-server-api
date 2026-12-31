// Package users 是平台管理端的用户管理接入层。
//
// URL 前缀：/api/platform/v1/users
//
// 设计要点：
//   - 本包只负责 HTTP 协议相关工作：解析参数 → 调用 Service → 映射状态码。
//   - 业务逻辑位于 modules/user/service，DTO 由 modules/user/model 提供。
//   - 响应统一通过 ginx.Context 输出，遵守 API 设计规范。
package users

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"dms-server-api/internal/permission"
	"dms-server-api/modules/user/model"
	"dms-server-api/modules/user/service"
	"dms-server-api/pkg/ginx"
)

// Handler 封装 user 模块的所有 HTTP 路由处理函数。
type Handler struct {
	svc *service.Service
	az  *permission.Authorizer
}

// New 通过构造函数注入 Service 与授权入口（用于角色变更后重建 g 策略）。
func New(svc *service.Service, az *permission.Authorizer) *Handler {
	return &Handler{svc: svc, az: az}
}

// Create 处理 POST /api/platform/v1/users。
//
//	@Summary		创建用户
//	@Description	创建新用户，邮箱必须唯一；password 可选，缺省时返回一次性初始密码
//	@Tags			user
//	@Accept			json
//	@Produce		json
//	@Param			user	body		model.CreateUserRequest	true	"用户信息"
//	@Success		200		{object}	ginx.Response{data=model.CreateUserResponse}
//	@Failure		400		{object}	ginx.Response
//	@Failure		409		{object}	ginx.Response
//	@Router			/api/platform/v1/users [post]
func (h *Handler) Create(c *gin.Context) {
	ctx := ginx.Wrap(c)

	var req model.CreateUserRequest
	if !ctx.DecodeJSON(&req) {
		return
	}

	resp, err := h.svc.CreateUser(ctx.Request.Context(), req)
	if err == nil && resp != nil {
		err = h.az.RebuildSubject(ctx.Request.Context(), uint64(resp.ID))
	}
	h.respond(ctx, resp, err)
}

// Get 处理 GET /api/platform/v1/users/:id。
//
//	@Summary		获取单个用户
//	@Description	按 ID 获取用户
//	@Tags			user
//	@Produce		json
//	@Param			id	path		int	true	"用户 ID"
//	@Success		200	{object}	ginx.Response{data=model.User}
//	@Failure		404	{object}	ginx.Response
//	@Router			/api/platform/v1/users/{id} [get]
func (h *Handler) Get(c *gin.Context) {
	ctx := ginx.Wrap(c)
	user, err := h.svc.GetUserByIDStr(ctx.Request.Context(), ctx.Param("id"))
	h.respond(ctx, user, err)
}

// List 处理 GET /api/platform/v1/users?page=1&size=10。
// 参数缺失时使用默认 page=1 / size=10。
//
//	@Summary		分页查询用户列表
//	@Description	支持按 page/size 分页
//	@Tags			user
//	@Produce		json
//	@Param			page	query		int		false	"页码"
//	@Param			size	query		int		false	"每页数量"
//	@Success		200		{object}	ginx.Response{data=model.ListUserResponse}
//	@Router			/api/platform/v1/users [get]
func (h *Handler) List(c *gin.Context) {
	ctx := ginx.Wrap(c)

	page, size := ctx.Pagination(1, 10)

	resp, err := h.svc.ListUsers(ctx.Request.Context(), page, size)
	h.respond(ctx, resp, err)
}

// Update 处理 PUT /api/platform/v1/users/:id。
//
//	@Summary		更新用户
//	@Description	按 ID 更新用户字段，支持部分更新
//	@Tags			user
//	@Accept			json
//	@Produce		json
//	@Param			id		path		int						true	"用户 ID"
//	@Param			user	body		model.UpdateUserRequest	true	"更新字段"
//	@Success		200		{object}	ginx.Response{data=model.User}
//	@Failure		404		{object}	ginx.Response
//	@Router			/api/platform/v1/users/{id} [put]
func (h *Handler) Update(c *gin.Context) {
	ctx := ginx.Wrap(c)

	var req model.UpdateUserRequest
	if !ctx.DecodeJSON(&req) {
		return
	}

	user, err := h.svc.UpdateUserByIDStr(ctx.Request.Context(), ctx.Param("id"), req)
	if err == nil && user != nil {
		err = h.az.RebuildSubject(ctx.Request.Context(), uint64(user.ID))
	}
	h.respond(ctx, user, err)
}

// Delete 处理 DELETE /api/platform/v1/users/:id。
//
//	@Summary		删除用户
//	@Description	按 ID 删除用户
//	@Tags			user
//	@Produce		json
//	@Param			id	path		int	true	"用户 ID"
//	@Success		200	{object}	ginx.Response
//	@Failure		404	{object}	ginx.Response
//	@Router			/api/platform/v1/users/{id} [delete]
func (h *Handler) Delete(c *gin.Context) {
	ctx := ginx.Wrap(c)
	err := h.svc.DeleteUserByIDStr(ctx.Request.Context(), ctx.Param("id"))
	if err == nil {
		if id, parseErr := strconv.ParseUint(ctx.Param("id"), 10, 64); parseErr == nil {
			err = h.az.RebuildSubject(ctx.Request.Context(), id)
		}
	}
	h.respond(ctx, nil, err)
}
