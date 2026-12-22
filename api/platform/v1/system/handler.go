// Package system 是平台管理端的系统信息接入层。
//
// 设计要点：
//   - 本包只负责 HTTP 协议相关工作；业务逻辑位于 modules/system/service。
//   - system 模块没有 GORM 表，故依赖的是 *db.DB 而非 *gorm.DB。
package system

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"dms-server-api/modules/system/service"
	"dms-server-api/pkg/response"
)

// Handler 封装 system 模块的所有 HTTP Handler。
type Handler struct {
	svc *service.Service
}

// New 通过构造函数注入 Service。
func New(svc *service.Service) *Handler {
	return &Handler{svc: svc}
}

// Info 处理 GET /api/platform/v1/system/info。
//
//	@Summary		获取系统信息
//	@Description	返回版本、Go 版本、运行时间、goroutine 数量、DB 状态、Redis 状态
//	@Tags			system
//	@Produce		json
//	@Success		200	{object}	response.Response{data=map[string]interface{}}
//	@Router			/api/platform/v1/system/info [get]
func (h *Handler) Info(c *gin.Context) {
	info, err := h.svc.GetInfo(c.Request.Context())
	if err != nil {
		response.Error(c, http.StatusInternalServerError, http.StatusInternalServerError, err.Error())
		return
	}
	response.OK(c, info)
}
