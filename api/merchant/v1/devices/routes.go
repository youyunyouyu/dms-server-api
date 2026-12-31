package devices

import (
	"github.com/gin-gonic/gin"

	authmw "dms-server-api/internal/middleware/auth"
	"dms-server-api/internal/permission"
	"dms-server-api/modules/integration/service"
)

// RegisterRoutes 在 parent group 上注册第三方设备路由。
//
// parent 必须已挂好商家认证 + MerchantContext 中间件。
// 查询类接口需 device:list / device:detail，操作类接口需 device:control。
func RegisterRoutes(parent *gin.RouterGroup, svc *service.Service, az *permission.Authorizer) {
	h := New(svc)

	list := authmw.RequireMerchantPermission(az, "device:list")
	detail := authmw.RequireMerchantPermission(az, "device:detail")
	control := authmw.RequireMerchantPermission(az, "device:control")

	g := parent.Group("/devices")
	g.GET("", list, h.List)
	g.GET("/:mid", detail, h.Get)
	g.GET("/:mid/boxes", detail, h.Boxes)
	g.GET("/:mid/args", detail, h.Args)
	g.GET("/:mid/products", detail, h.Products)
	g.GET("/:mid/orders", detail, h.Orders)
	g.GET("/:mid/incomes", detail, h.Incomes)
	g.GET("/:mid/faults", detail, h.Faults)
	g.GET("/:mid/commands", detail, h.Commands)
	g.POST("/:mid/boxes/batch-update", control, h.UpdateBoxes)
	g.POST("/:mid/boxes/fill-full", control, h.FillFull)
	g.POST("/:mid/boxes/power-test", control, h.PowerTest)
	g.POST("/:mid/args/batch-update", control, h.UpdateArgs)
	g.POST("/:mid/output", control, h.Output)
}
