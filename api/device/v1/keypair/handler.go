// Package keypair 是设备端密钥对生成接入层（测试用）。
//
// URL：POST /api/device/v1/keypair（免认证）
//
// 设计要点：
//   - 本包只负责 HTTP 协议相关工作；业务逻辑位于 modules/deviceidentity/service。
package keypair

import (
	"github.com/gin-gonic/gin"

	"dms-server-api/modules/deviceidentity/model"
	"dms-server-api/modules/deviceidentity/service"
	"dms-server-api/pkg/ginx"
)

// Handler 封装设备密钥对生成接口。
type Handler struct {
	svc *service.KeyPairService
}

// New 通过构造函数注入 Service。
func New(svc *service.KeyPairService) *Handler {
	return &Handler{svc: svc}
}

// Generate POST /api/device/v1/keypair（免认证）
//
//	@Summary		生成设备公钥和私钥（测试用）
//	@Description	生成一对 Ed25519 密钥并直接返回，服务端不存储。公钥可直接用于 /enroll。
//	@Tags			device-identity
//	@Produce		json
//	@Success		200	{object}	ginx.Response{data=model.GenerateKeyPairResponse}
//	@Router			/api/device/v1/keypair [post]
func (h *Handler) Generate(c *gin.Context) {
	ctx := ginx.Wrap(c)

	var resp *model.GenerateKeyPairResponse
	resp, err := h.svc.Generate()
	if err != nil {
		ctx.Fail(err)
		return
	}
	ctx.Success(resp)
}
