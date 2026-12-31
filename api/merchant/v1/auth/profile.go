package auth

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	internalauth "dms-server-api/internal/auth"
	"dms-server-api/internal/permission"
	"dms-server-api/pkg/ginx"
)

// Profile 处理 GET /auth/profile（需认证）。
//
// 登录接口只签发身份 Token，权限与菜单在登录后通过本接口获取：
// role 取 wm_users.role，permissions / menus 由 Casbin 实时计算。
//
//	@Summary		当前登录身份的权限与菜单
//	@Description	返回 profile、role、permissions、menus（仅当前商户域）
//	@Tags			permission
//	@Produce		json
//	@Success		200	{object}	ginx.Response{data=permission.ProfileResponse}
//	@Failure		401	{object}	ginx.Response
//	@Failure		403	{object}	ginx.Response
//	@Router			/api/merchant/v1/auth/profile [get]
func (h *Handler) Profile(c *gin.Context) {
	ctx := ginx.Wrap(c)

	claims, ok := internalauth.GetMerchantClaims(c)
	if !ok {
		ctx.FailWith(http.StatusUnauthorized, "unauthenticated")
		return
	}
	userID, err := strconv.ParseUint(claims.Subject, 10, 64)
	if err != nil {
		ctx.FailWith(http.StatusForbidden, "invalid subject in token")
		return
	}
	merchantID, err := strconv.ParseUint(claims.MerchantID, 10, 64)
	if err != nil || merchantID == 0 {
		ctx.FailWith(http.StatusForbidden, "invalid merchant_id in token")
		return
	}

	me, err := h.svc.MeMerchant(ctx.Request.Context(), claims)
	if err != nil {
		ctx.Fail(err)
		return
	}

	permissions, err := h.az.Permissions(ctx.Request.Context(), permission.MerchantSubject(userID), permission.MerchantDomain(merchantID))
	if err != nil {
		ctx.FailWith(http.StatusServiceUnavailable, "permission service unavailable")
		return
	}
	menus, err := h.az.Menus(ctx.Request.Context(), "merchant", permissions)
	if err != nil {
		ctx.FailWith(http.StatusServiceUnavailable, "permission service unavailable")
		return
	}

	ctx.Success(permission.ProfileResponse{
		Profile:     me,
		Role:        me.Role,
		Permissions: permissions,
		Menus:       menus,
	})
}
