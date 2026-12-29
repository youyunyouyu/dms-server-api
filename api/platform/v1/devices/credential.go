package devices

import (
	"github.com/gin-gonic/gin"

	_ "dms-server-api/modules/deviceidentity/model"
	"dms-server-api/modules/deviceidentity/service"
	"dms-server-api/pkg/ginx"
)

// CredentialHandler 处理平台端设备治理接口（凭证 / 指纹 / 启停）。
//
// 注意：路径参数统一使用 :id（规避与既有 /devices/:id 的 gin wildcard 命名冲突），
// Handler 内按 MID 语义处理。
type CredentialHandler struct {
	svc *service.CredentialService
}

// NewCredentialHandler 通过构造函数注入 Service。
func NewCredentialHandler(svc *service.CredentialService) *CredentialHandler {
	return &CredentialHandler{svc: svc}
}

// ListCredentials GET /api/platform/v1/devices/:id/credentials
//
//	@Summary		查询设备凭证
//	@Description	返回该设备全部凭证（含已吊销）。
//	@Tags			device-identity
//	@Produce		json
//	@Param			id	path		string	true	"设备 MID"
//	@Success		200	{object}	ginx.Response{data=[]model.CredentialItem}
//	@Failure		404	{object}	ginx.Response
//	@Router			/api/platform/v1/devices/{id}/credentials [get]
func (h *CredentialHandler) ListCredentials(c *gin.Context) {
	ctx := ginx.Wrap(c)

	items, err := h.svc.ListCredentials(ctx.Request.Context(), ctx.Param("id"))
	if err != nil {
		mapIdentityError(ctx, err)
		return
	}
	ctx.Success(items)
}

// RevokeCredential POST /api/platform/v1/devices/:id/credentials/:key_id/revoke
//
//	@Summary		吊销设备凭证
//	@Tags			device-identity
//	@Produce		json
//	@Param			id		path		string	true	"设备 MID"
//	@Param			key_id	path		string	true	"凭证 key_id"
//	@Success		200		{object}	ginx.Response
//	@Failure		404		{object}	ginx.Response
//	@Router			/api/platform/v1/devices/{id}/credentials/{key_id}/revoke [post]
func (h *CredentialHandler) RevokeCredential(c *gin.Context) {
	ctx := ginx.Wrap(c)

	if err := h.svc.RevokeCredential(ctx.Request.Context(), ctx.Param("id"), ctx.Param("key_id")); err != nil {
		mapIdentityError(ctx, err)
		return
	}
	ctx.Success(nil)
}

// ListFingerprints GET /api/platform/v1/devices/:id/fingerprints
//
//	@Summary		查询设备指纹历史
//	@Tags			device-identity
//	@Produce		json
//	@Param			id	path		string	true	"设备 MID"
//	@Success		200	{object}	ginx.Response{data=[]model.FingerprintItem}
//	@Failure		404	{object}	ginx.Response
//	@Router			/api/platform/v1/devices/{id}/fingerprints [get]
func (h *CredentialHandler) ListFingerprints(c *gin.Context) {
	ctx := ginx.Wrap(c)

	items, err := h.svc.ListFingerprints(ctx.Request.Context(), ctx.Param("id"))
	if err != nil {
		mapIdentityError(ctx, err)
		return
	}
	ctx.Success(items)
}

// DisableDevice POST /api/platform/v1/devices/:id/disable
//
//	@Summary		禁用设备
//	@Description	禁用后不能签发新的设备 Token。
//	@Tags			device-identity
//	@Produce		json
//	@Param			id	path		string	true	"设备 MID"
//	@Success		200	{object}	ginx.Response
//	@Failure		404	{object}	ginx.Response
//	@Router			/api/platform/v1/devices/{id}/disable [post]
func (h *CredentialHandler) DisableDevice(c *gin.Context) {
	ctx := ginx.Wrap(c)

	if err := h.svc.DisableDevice(ctx.Request.Context(), ctx.Param("id")); err != nil {
		mapIdentityError(ctx, err)
		return
	}
	ctx.Success(nil)
}

// EnableDevice POST /api/platform/v1/devices/:id/enable
//
//	@Summary		启用设备
//	@Tags			device-identity
//	@Produce		json
//	@Param			id	path		string	true	"设备 MID"
//	@Success		200	{object}	ginx.Response
//	@Failure		404	{object}	ginx.Response
//	@Router			/api/platform/v1/devices/{id}/enable [post]
func (h *CredentialHandler) EnableDevice(c *gin.Context) {
	ctx := ginx.Wrap(c)

	if err := h.svc.EnableDevice(ctx.Request.Context(), ctx.Param("id")); err != nil {
		mapIdentityError(ctx, err)
		return
	}
	ctx.Success(nil)
}
