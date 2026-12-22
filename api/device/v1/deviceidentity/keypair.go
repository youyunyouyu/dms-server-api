package deviceidentity

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"dms-server-api/modules/deviceidentity/model"
	"dms-server-api/modules/deviceidentity/service"
	"dms-server-api/pkg/response"
)

// KeyPairHandler 处理设备密钥对生成接口（测试用）。
type KeyPairHandler struct {
	svc *service.KeyPairService
}

// NewKeyPairHandler 通过构造函数注入 Service。
func NewKeyPairHandler(svc *service.KeyPairService) *KeyPairHandler {
	return &KeyPairHandler{svc: svc}
}

// Generate POST /api/device/v1/keypair（免认证）
//
//	@Summary		生成设备公钥和私钥（测试用）
//	@Description	生成一对 Ed25519 密钥并直接返回，服务端不存储。公钥可直接用于 /enroll。
//	@Tags			device-identity
//	@Produce		json
//	@Success		200	{object}	response.Response{data=model.GenerateKeyPairResponse}
//	@Router			/api/device/v1/keypair [post]
func (h *KeyPairHandler) Generate(c *gin.Context) {
	var resp *model.GenerateKeyPairResponse
	resp, err := h.svc.Generate()
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, resp)
}

// Sign POST /api/device/v1/auth/sign（免认证，测试用）
//
//	@Summary		生成 /auth/verify 所需签名（测试用）
//	@Description	上传 mid / key_id / nonce 与私钥，返回 Base64 签名。私钥仅参与计算，服务端不存储。
//	@Tags			device-identity
//	@Accept			json
//	@Produce		json
//	@Param			req	body		model.SignRequest	true	"签名请求"
//	@Success		200	{object}	response.Response{data=model.SignResponse}
//	@Failure		400	{object}	response.Response
//	@Router			/api/device/v1/auth/sign [post]
func (h *KeyPairHandler) Sign(c *gin.Context) {
	var req model.SignRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, http.StatusBadRequest, err.Error())
		return
	}

	resp, err := h.svc.Sign(req)
	if err != nil {
		mapError(c, err)
		return
	}
	response.OK(c, resp)
}
