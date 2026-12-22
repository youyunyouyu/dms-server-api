// Package system 的平台端路由注册。
package system

import (
	"github.com/gin-gonic/gin"

	"dms-server-api/internal/db"
	"dms-server-api/modules/system/service"
)

// RegisterRoutes 在 parent（/api/platform/v1）上注册 system 模块的路由。
func RegisterRoutes(parent *gin.RouterGroup, database *db.DB, version string) {
	svc := service.New(database, version)
	h := New(svc)

	g := parent.Group("/system")
	{
		g.GET("/info", h.Info)
	}
}
