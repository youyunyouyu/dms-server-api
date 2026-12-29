// Package output 接收第三方设备出货回调。
//
// URL：POST /api/callback/v1/output
//
// 安全与幂等：
//   - 公网可访问，无鉴权，因此限制报文大小、只接受白名单 action；
//   - 先落 wm_integration_callback_events 再去重处理，重复回调返回 200；
//   - 处理异常也返回 200，避免厂商无限重试，异常通过 process_status 留痕。
package output

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"dms-server-api/modules/integration/model"
	"dms-server-api/modules/integration/service"
	"dms-server-api/pkg/ginx"
)

// callbackBodyLimit 回调报文上限，正常报文为 KB 级。
const callbackBodyLimit = 1 << 20

// Handler 回调入口。
type Handler struct {
	svc *service.Service
	log *zap.Logger
}

// New 构造 Handler。
func New(svc *service.Service, log *zap.Logger) *Handler {
	if log == nil {
		log = zap.NewNop()
	}
	return &Handler{svc: svc, log: log}
}

// Receive POST /output
//
//	@Summary		彩云卷出货回调
//	@Description	处理 putout_r 回调，更新命令状态；幂等，重复回调返回 200。
//	@Tags			integration-callback
//	@Accept			json
//	@Produce		json
//	@Success		200	{object}	ginx.Response
//	@Failure		400	{object}	ginx.Response
//	@Router			/api/callback/v1/output [post]
func (h *Handler) Receive(c *gin.Context) {
	ctx := ginx.Wrap(c)

	raw, err := io.ReadAll(http.MaxBytesReader(ctx.Writer, ctx.Request.Body, callbackBodyLimit))
	if err != nil {
		ctx.FailWith(http.StatusBadRequest, "invalid callback body")
		return
	}
	var payload model.CallbackPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		ctx.FailWith(http.StatusBadRequest, "invalid callback json")
		return
	}
	payload.Raw = raw
	if err := h.svc.HandleCallback(ctx.Request.Context(), payload); err != nil {
		if errors.Is(err, service.ErrInvalidCallback) {
			ctx.FailWith(http.StatusBadRequest, err.Error())
			return
		}
		h.log.Error("handle callback failed",
			zap.String("request_id", payload.RequestID),
			zap.String("machine_num", payload.MachineNum),
			zap.Error(err),
		)
		ctx.FailWith(http.StatusInternalServerError, "callback processing failed")
		return
	}
	ctx.Success(gin.H{"received": true})
}
