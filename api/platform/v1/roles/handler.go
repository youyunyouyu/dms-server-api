// Package roles 是平台端的固定角色查询接入层（只读）。
//
// URL 前缀：/api/platform/v1/roles
//
// 角色由系统预置，不提供创建 / 编辑 / 删除接口。
package roles

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"dms-server-api/internal/permission"
	"dms-server-api/pkg/ginx"
)

// Handler 封装固定角色查询。
type Handler struct {
	az *permission.Authorizer
}

// New 通过构造函数注入授权入口。
func New(az *permission.Authorizer) *Handler { return &Handler{az: az} }

// List 处理 GET /api/platform/v1/roles?domain_type=platform。
//
//	@Summary		固定角色列表
//	@Description	返回系统预置角色；domain_type 为空时返回平台端与商户端全部角色
//	@Tags			permission
//	@Produce		json
//	@Param			domain_type	query		string	false	"platform / merchant"
//	@Success		200			{object}	ginx.Response{data=[]permission.SysRole}
//	@Failure		403			{object}	ginx.Response
//	@Router			/api/platform/v1/roles [get]
func (h *Handler) List(c *gin.Context) {
	ctx := ginx.Wrap(c)
	list, err := h.az.Roles(ctx.Request.Context(), ctx.Query("domain_type"))
	if err != nil {
		ctx.FailWith(http.StatusServiceUnavailable, "permission service unavailable")
		return
	}
	ctx.Success(list)
}

// Get 处理 GET /api/platform/v1/roles/:id。
//
//	@Summary		固定角色详情
//	@Description	按 ID 返回系统预置角色
//	@Tags			permission
//	@Produce		json
//	@Param			id	path		int	true	"角色 ID"
//	@Success		200	{object}	ginx.Response{data=permission.SysRole}
//	@Failure		404	{object}	ginx.Response
//	@Router			/api/platform/v1/roles/{id} [get]
func (h *Handler) Get(c *gin.Context) {
	ctx := ginx.Wrap(c)

	id, err := strconv.ParseUint(ctx.Param("id"), 10, 64)
	if err != nil {
		ctx.FailWith(http.StatusBadRequest, "invalid role id")
		return
	}
	role, err := h.az.Role(ctx.Request.Context(), id)
	if err != nil {
		if errors.Is(err, permission.ErrRoleNotFound) {
			ctx.FailWith(http.StatusNotFound, err.Error())
			return
		}
		ctx.FailWith(http.StatusServiceUnavailable, "permission service unavailable")
		return
	}
	ctx.Success(role)
}
