package devices

import (
	"github.com/gin-gonic/gin"

	"dms-server-api/modules/integration/service"
)

// RegisterRoutes 在 parent group 上注册第三方设备路由。
//
// parent 必须已挂好商家认证 + MerchantContext 中间件。
func RegisterRoutes(parent *gin.RouterGroup, svc *service.Service) {
	h := New(svc)
	g := parent.Group("/devices")
	g.GET("", h.List)
	g.GET("/:mid", h.Get)
	g.GET("/:mid/boxes", h.Boxes)
	g.GET("/:mid/args", h.Args)
	g.GET("/:mid/products", h.Products)
	g.GET("/:mid/orders", h.Orders)
	g.GET("/:mid/incomes", h.Incomes)
	g.GET("/:mid/faults", h.Faults)
	g.GET("/:mid/commands", h.Commands)
	g.POST("/:mid/boxes/batch-update", h.UpdateBoxes)
	g.POST("/:mid/boxes/fill-full", h.FillFull)
	g.POST("/:mid/boxes/power-test", h.PowerTest)
	g.POST("/:mid/args/batch-update", h.UpdateArgs)
	g.POST("/:mid/output", h.Output)
}
