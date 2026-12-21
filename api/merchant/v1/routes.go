// Package v1 是 Merchant API v1 入口。
//
// URL 前缀：/api/merchant/v1
//
// 职责：
//   - 商家 self-service 接口（profile / members / shops）
//   - 认证中间件：merchant-api audience
//   - 数据隔离：所有业务模块查询强制 merchant_id 条件
//
// Phase 4 完成：认证体系接入 + 商家上下文中间件 + merchant + shops 模块注册。
package v1

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/youyun/dms-server-api/internal/auth"
	"github.com/youyun/dms-server-api/internal/db"
	"github.com/youyun/dms-server-api/internal/middleware"
	"github.com/youyun/dms-server-api/modules/identity"
	identitysvc "github.com/youyun/dms-server-api/modules/identity/service"
	"github.com/youyun/dms-server-api/modules/merchant"
	merchantrepo "github.com/youyun/dms-server-api/modules/merchant/repository"
	merchantsvc "github.com/youyun/dms-server-api/modules/merchant/service"
	"github.com/youyun/dms-server-api/modules/shop"
)

// RegisterRoutes 将 Merchant API v1 的所有路由注册到 engine 上。
//
// 路由结构：
//
//	/api/merchant/v1/auth/login      ← 免认证（登录时解析 merchant_id 写入 Token）
//	/api/merchant/v1/auth/refresh    ← 免认证
//	/api/merchant/v1/auth/logout     ← merchant-api 认证
//	/api/merchant/v1/auth/me         ← merchant-api 认证
//	/api/merchant/v1/profile         ← merchant-api 认证 + MerchantContext
//	/api/merchant/v1/members         ← merchant-api 认证 + MerchantContext
//	/api/merchant/v1/shops           ← merchant-api 认证 + MerchantContext
//
// 数据隔离机制：
//  1. Authenticate 检查 Token Audience = "merchant-api"（四端隔离）
//  2. MerchantContext 从 Token.MerchantID 提取写入 context
//  3. Repository 层强制 WHERE merchant_id = ?（数据隔离双保险）
func RegisterRoutes(engine *gin.Engine, database *db.DB, jwt *auth.Manager) {
	gormDB := safeGormDB(database)

	// Merchant API 顶层 group
	merchantGroup := engine.Group("/api/merchant/v1")

	// 1. 认证模块（带 MerchantResolver：登录时把 merchant_id 写入 Token）
	var resolver identitysvc.MerchantResolver
	if gormDB != nil {
		mrepo := merchantrepo.New(gormDB)
		resolver = merchantsvc.New(mrepo) // merchant.Service 本身就是 MerchantResolver
	}
	identity.RegisterMerchantRoutes(merchantGroup, jwt, gormDB, resolver)

	// 2. 受保护路由 —— Authenticate + MerchantContext
	protected := merchantGroup.Group("")
	protected.Use(middleware.Authenticate(jwt, auth.AudienceMerchant))
	protected.Use(middleware.MerchantContext())

	merchant.RegisterRoutes(protected, gormDB)
	shop.RegisterRoutes(protected, gormDB)
}

// safeGormDB 从 *db.DB 中提取 *gorm.DB，nil 安全。
func safeGormDB(database *db.DB) *gorm.DB {
	if database == nil {
		return nil
	}
	return database.DB
}
