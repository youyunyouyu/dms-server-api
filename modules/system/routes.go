// Package system 是 system 业务模块，提供服务器运行时信息查询。
//
// 目录结构：
//
//	service/ 业务逻辑（不依赖 gin.Context）
//	handler/ HTTP Handler（可使用 gin.Context）
//	routes.go RegisterRoutes 将 Handler 绑定到父 group
//
// 依赖方向：handler → service → db.DB
//
// system 模块没有 GORM 表，迁移只有 user 表（见 modules/user）。
package system

import (
	"github.com/gin-gonic/gin"

	"github.com/youyun/dms-server-api/internal/db"
	"github.com/youyun/dms-server-api/modules/system/handler"
	"github.com/youyun/dms-server-api/modules/system/service"
)

// RegisterRoutes 在 parent group 上注册 system 模块的路由。
func RegisterRoutes(parent *gin.RouterGroup, database *db.DB, version string) {
	svc := service.New(database, version)
	h := handler.New(svc)

	g := parent.Group("/system")
	{
		g.GET("/info", h.Info)
	}
}
