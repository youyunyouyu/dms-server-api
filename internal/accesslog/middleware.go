package accesslog

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"dms-server-api/internal/auth"
	apphttp "dms-server-api/internal/http"
)

// Middleware 返回挂载在某一端路由组上的采集中间件。
// audience 由调用方（bootstrap）显式指定，本包不猜测 API 所属端。
func (w *Writer) Middleware(audience string) gin.HandlerFunc {
	return func(c *gin.Context) {
		// GET 不记录（OPTIONS 等其它方法一律记录）。
		if c.Request.Method == http.MethodGet {
			c.Next()
			return
		}

		start := time.Now()
		reqBody, reqTruncated := captureRequestBody(c.Request, w.cfg.MaxRequestBodySize)
		cw := newCaptureWriter(c.Writer, w.cfg.MaxResponseBodySize)
		c.Writer = cw

		// 用 defer 保证 panic 时业务请求仍按原有 recovery 流程返回，同时尽量留下日志。
		defer func() {
			defer func() {
				if r := recover(); r != nil {
					w.logger.Error("accesslog capture failed", zap.Any("panic", r))
				}
			}()
			w.record(c, audience, start, reqBody, reqTruncated, cw)
		}()

		c.Next()
	}
}

// record 组装日志并投递队列；任何异常都由调用方的 recover 兜住。
func (w *Writer) record(c *gin.Context, audience string, start time.Time, reqBody string, reqTruncated bool, cw *captureWriter) {
	status := c.Writer.Status()
	if status <= 0 {
		status = http.StatusOK
	}

	entry := &AccessLog{
		RequestID:            clip(apphttp.RequestID(c), 64),
		Audience:             audience,
		Method:               clip(c.Request.Method, 10),
		URL:                  clip(maskURL(c.Request.URL), 2048),
		StatusCode:           uint16(status),
		DurationMS:           uint32(time.Since(start).Milliseconds()),
		RequestBodyTruncated: reqTruncated,
		ResponseTruncated:    cw.truncated,
	}
	entry.ActorType, entry.ActorID, entry.MerchantID = actorOf(c, audience)
	if route := c.FullPath(); route != "" {
		entry.Route = opt(clip(route, 255))
	}
	entry.ClientIP = opt(c.ClientIP())
	entry.UserAgent = opt(c.Request.UserAgent())

	if reqBody != "" {
		body := maskBody(reqBody, c.Request.Header.Get("Content-Type"), reqTruncated)
		entry.RequestBody = opt(body)
	}
	if resp := cw.Body(); resp != "" {
		body := maskBody(resp, cw.Header().Get("Content-Type"), cw.truncated)
		entry.Response = opt(body)
	}
	if status >= http.StatusBadRequest {
		entry.ErrorMessage = opt(errorMessage(cw.Body()))
	}

	w.Enqueue(entry)
}

// actorOf 从现有认证上下文读取调用者身份；未认证时全部为空。
func actorOf(c *gin.Context, audience string) (*string, *string, *uint64) {
	switch audience {
	case AudiencePlatform:
		if cl, ok := auth.GetPlatformClaims(c); ok {
			return opt(ActorTypePlatformUser), opt(clip(cl.Subject, 64)), nil
		}
	case AudienceMerchant:
		if cl, ok := auth.GetMerchantClaims(c); ok {
			var merchantID *uint64
			if v, err := strconv.ParseUint(cl.MerchantID, 10, 64); err == nil {
				merchantID = &v
			}
			return opt(ActorTypeMerchantUser), opt(clip(cl.Subject, 64)), merchantID
		}
	case AudienceDevice:
		if cl, ok := auth.GetDeviceClaims(c); ok {
			return opt(ActorTypeDevice), opt(clip(cl.Subject, 64)), nil
		}
	case AudienceOpen:
		if cl, ok := auth.GetOpenAPIClaims(c); ok {
			return opt(ActorTypeApplication), opt(clip(cl.Subject, 64)), nil
		}
	}
	return nil, nil, nil
}

// errorMessage 从统一响应结构里取 message 作为错误摘要。
func errorMessage(body string) string {
	if body == "" {
		return ""
	}
	var resp struct {
		Message string `json:"message"`
	}
	if err := json.Unmarshal([]byte(body), &resp); err != nil {
		return ""
	}
	return clip(resp.Message, 512)
}

// captureRequestBody 读取请求体并用 MultiReader 还原，Handler 仍可完整读取。
// 只采集文本类 Content-Type；multipart/二进制不采集、也不读取。
// Content-Type 缺失时用 DetectContentType 嗅探，避免把二进制当文本落库。
func captureRequestBody(r *http.Request, limit int) (body string, truncated bool) {
	if r.Body == nil || limit <= 0 {
		return "", false
	}
	declare := r.Header.Get("Content-Type")
	if declare != "" && !isTextual(declare) {
		return "", false
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, int64(limit)+1))
	r.Body = io.NopCloser(io.MultiReader(bytes.NewReader(raw), r.Body))
	if err != nil || len(raw) == 0 {
		return "", false
	}
	if declare == "" && !isTextual(http.DetectContentType(raw)) {
		return "", false
	}
	if len(raw) > limit {
		raw = trimValidUTF8(raw[:limit])
		truncated = true
	}
	return string(raw), truncated
}

// captureWriter 包装 gin.ResponseWriter，只做旁路采集，不改变响应行为。
type captureWriter struct {
	gin.ResponseWriter

	buf       bytes.Buffer
	limit     int
	truncated bool
	capturing bool
	checked   bool
}

func newCaptureWriter(w gin.ResponseWriter, limit int) *captureWriter {
	return &captureWriter{ResponseWriter: w, limit: limit, capturing: true}
}

// Write 采集后原样转发。
func (w *captureWriter) Write(b []byte) (int, error) {
	w.capture(b)
	return w.ResponseWriter.Write(b)
}

// WriteString 采集后原样转发。
func (w *captureWriter) WriteString(s string) (int, error) {
	w.capture([]byte(s))
	return w.ResponseWriter.WriteString(s)
}

// Flush 视为流式响应：立即停止采集，避免为日志缓冲整段响应。
func (w *captureWriter) Flush() {
	w.capturing = false
	w.buf.Reset()
	w.ResponseWriter.Flush()
}

// Push 转发 HTTP/2 server push 能力。
func (w *captureWriter) Push(target string, opts *http.PushOptions) error {
	if p := w.ResponseWriter.Pusher(); p != nil {
		return p.Push(target, opts)
	}
	return http.ErrNotSupported
}

// ReadFrom 转发 io.ReaderFrom：不采集时直接委托底层，采集时经 Write 透传。
func (w *captureWriter) ReadFrom(r io.Reader) (int64, error) {
	if !w.capturing {
		if rf, ok := w.ResponseWriter.(io.ReaderFrom); ok {
			return rf.ReadFrom(r)
		}
	}
	return io.Copy(writerOnly{w}, r)
}

// Body 返回采集到的响应正文（已保证 UTF-8 合法）。
func (w *captureWriter) Body() string {
	if w.buf.Len() == 0 {
		return ""
	}
	return string(trimValidUTF8(w.buf.Bytes()))
}

// capture 只在文本响应上采集，超过上限时截断并置位。
func (w *captureWriter) capture(b []byte) {
	if !w.capturing || w.limit <= 0 || len(b) == 0 {
		return
	}
	if !w.checked {
		w.checked = true
		if !isTextual(w.ResponseWriter.Header().Get("Content-Type")) {
			w.capturing = false
			return
		}
	}
	remaining := w.limit - w.buf.Len()
	if remaining <= 0 {
		w.truncated = true
		return
	}
	if len(b) > remaining {
		b = b[:remaining]
		w.truncated = true
	}
	w.buf.Write(b)
}

// writerOnly 隐藏 ReadFrom，避免 io.Copy 递归回到本类型。
type writerOnly struct{ io.Writer }

// isTextual 判断 Content-Type 是否可安全记录为文本。
func isTextual(contentType string) bool {
	if contentType == "" {
		return false
	}
	ct := strings.ToLower(contentType)
	for _, prefix := range []string{"text/", "application/json", "application/xml", "application/x-www-form-urlencoded"} {
		if strings.HasPrefix(ct, prefix) {
			return true
		}
	}
	return strings.Contains(ct, "+json") || strings.Contains(ct, "+xml")
}

// trimValidUTF8 按 rune 边界回退，避免截断出半个多字节字符导致落库失败。
func trimValidUTF8(b []byte) []byte {
	for i := 0; i < utf8.UTFMax-1 && len(b) > 0 && !utf8.Valid(b); i++ {
		b = b[:len(b)-1]
	}
	return b
}

// clip 按列宽截断，避免超出 VARCHAR 长度导致整批 INSERT 失败。
func clip(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return string(trimValidUTF8([]byte(s[:max])))
}

// opt 把空字符串转成 nil，落库为 NULL。
func opt(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
