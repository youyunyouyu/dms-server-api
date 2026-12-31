// Package v1 是 Merchant API v1 入口。
//
// URL 前缀：/api/merchant/v1
//
// 职责：
//   - 商家 self-service 接口（profile / members / shops）
//   - 认证中间件：merchant-api audience
//   - 数据隔离：所有业务模块查询强制 merchant_id 条件
//
// 目录约定：本包只做 URL 前缀分组 + 中间件挂载 + 业务模块组装，
// 各业务模块的 routes.go / handler.go 位于 api/merchant/v1/{业务资源}：
//
//	auth     /auth/{login,refresh,logout,me}
//	profile  /profile
//	shops    /shops
//
//	integration-accounts  /integration-accounts
//	devices               /devices（第三方设备查询与操作）
package v1

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	authapi "dms-server-api/api/merchant/v1/auth"
	"dms-server-api/api/merchant/v1/devices"
	"dms-server-api/api/merchant/v1/integration-accounts"
	"dms-server-api/api/merchant/v1/profile"
	"dms-server-api/api/merchant/v1/shops"
	"dms-server-api/internal/auth"
	"dms-server-api/internal/db"
	"dms-server-api/internal/middleware"
	authmw "dms-server-api/internal/middleware/auth"
	"dms-server-api/internal/permission"
	integrationsvc "dms-server-api/modules/integration/service"
)

// RegisterRoutes 将 Merchant API v1 的所有路由注册到 engine 上。
//
// 路由结构：
//
//	/api/merchant/v1/auth/login      ← 免认证（登录时解析 merchant_id 写入 Token）
//	/api/merchant/v1/auth/refresh    ← 免认证
//	/api/merchant/v1/auth/logout     ← merchant-api 认证
//	/api/merchant/v1/auth/me         ← merchant-api 认证
//	/api/merchant/v1/auth/profile    ← merchant-api 认证（role / permissions / menus）
//	/api/merchant/v1/profile         ← merchant-api 认证 + MerchantContext
//	/api/merchant/v1/shops           ← merchant-api 认证 + MerchantContext
//	/api/merchant/v1/integration-accounts ← merchant-api 认证 + MerchantContext
//	/api/merchant/v1/devices        ← merchant-api 认证 + MerchantContext
//
// 数据隔离机制：
//  1. Authenticate 检查 Token Audience = "merchant-api"（四端隔离）
//  2. MerchantContext 从 Token.MerchantID 提取写入 context
//  3. Repository 层强制 WHERE merchant_id = ?（数据隔离双保险）
func RegisterRoutes(engine *gin.Engine, database *db.DB, jwt *auth.Manager, integrationSvc *integrationsvc.Service, permissions *permission.Authorizer, accessMW gin.HandlerFunc) {
	gormDB := safeGormDB(database)

	// Merchant API 顶层 group
	merchantGroup := engine.Group("/api/merchant/v1")
	if accessMW != nil {
		merchantGroup.Use(accessMW)
	}

	// 1. 认证模块 —— 内部自己拆分免认证路由（login/refresh）和受保护路由（me/logout/profile），
	//    并注入 MerchantResolver（登录时把 merchant_id 写入 Token）
	authapi.RegisterRoutes(merchantGroup, jwt, gormDB, permissions)

	// 2. 受保护路由 —— Authenticate + MerchantContext
	protected := merchantGroup.Group("")
	protected.Use(authmw.MerchantAuth(jwt))
	protected.Use(middleware.MerchantContext())

	// 3. 业务路由 —— 逐接口挂 Casbin 权限校验（见各模块 routes.go）
	profile.RegisterRoutes(protected, gormDB, permissions)
	shops.RegisterRoutes(protected, gormDB, permissions)
	integrationaccounts.RegisterRoutes(protected, integrationSvc, permissions)
	devices.RegisterRoutes(protected, integrationSvc, permissions)
}

// safeGormDB 从 *db.DB 中提取 *gorm.DB，nil 安全。
func safeGormDB(database *db.DB) *gorm.DB {
	if database == nil {
		return nil
	}
	return database.DB
}
