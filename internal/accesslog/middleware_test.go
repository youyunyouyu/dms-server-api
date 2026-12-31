package accesslog

import (
	"bufio"
	"bytes"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"dms-server-api/internal/auth"
	"dms-server-api/internal/config"
)

// 编译期断言：包装器保留 ResponseWriter 的扩展能力。
var (
	_ http.Flusher  = (*captureWriter)(nil)
	_ http.Hijacker = (*captureWriter)(nil)
	_ http.Pusher   = (*captureWriter)(nil)
	_ io.ReaderFrom = (*captureWriter)(nil)
)

func newTestWriter(maxReq, maxResp int) *Writer {
	cfg := config.AccessLogOptions{
		Enabled:             true,
		QueueSize:           10,
		BatchSize:           10,
		FlushInterval:       time.Second,
		MaxRequestBodySize:  maxReq,
		MaxResponseBodySize: maxResp,
		ShutdownTimeout:     time.Second,
	}
	return NewWriter(cfg, &fakeInserter{}, zap.NewNop())
}

func drain(t *testing.T, w *Writer) *AccessLog {
	t.Helper()
	select {
	case e := <-w.queue:
		return e
	default:
		t.Fatal("expected one access log entry, got none")
		return nil
	}
}

func expectNoEntry(t *testing.T, w *Writer) {
	t.Helper()
	select {
	case e := <-w.queue:
		t.Fatalf("unexpected access log entry: %+v", e)
	default:
	}
}

func newEngine(w *Writer, audience string) *gin.Engine {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	e.Use(func(c *gin.Context) {
		c.Set("request_id", "rid-test")
		c.Next()
	})
	if w == nil {
		return e
	}
	e.Use(w.Middleware(audience))
	return e
}

func TestMiddlewareSkipsGET(t *testing.T) {
	w := newTestWriter(65536, 65536)
	e := newEngine(w, AudiencePlatform)
	e.GET("/api/test/v1/items", func(c *gin.Context) { c.JSON(200, gin.H{"ok": true}) })

	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/test/v1/items", nil))

	expectNoEntry(t, w)
}

func TestMiddlewareRecordsNonGETMethods(t *testing.T) {
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodOptions} {
		w := newTestWriter(65536, 65536)
		e := newEngine(w, AudienceDevice)
		e.Handle(method, "/api/test/v1/items", func(c *gin.Context) { c.String(200, "ok") })

		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, httptest.NewRequest(method, "/api/test/v1/items", nil))

		entry := drain(t, w)
		if entry.Method != method {
			t.Fatalf("method = %q, want %q", entry.Method, method)
		}
		if entry.Audience != AudienceDevice {
			t.Fatalf("audience = %q", entry.Audience)
		}
	}
}

func TestMiddlewareAudienceAndRoute(t *testing.T) {
	w := newTestWriter(65536, 65536)
	e := newEngine(w, AudienceOpen)
	e.POST("/api/test/v1/orders/:id", func(c *gin.Context) { c.String(200, "ok") })

	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/test/v1/orders/42?access_token=abc", nil))

	entry := drain(t, w)
	if entry.Audience != AudienceOpen {
		t.Fatalf("audience = %q", entry.Audience)
	}
	if entry.Route == nil || *entry.Route != "/api/test/v1/orders/:id" {
		t.Fatalf("route = %v, want template", entry.Route)
	}
	if strings.Contains(entry.URL, "abc") {
		t.Fatalf("query token leaked in url: %s", entry.URL)
	}
	if entry.RequestID != "rid-test" {
		t.Fatalf("request_id = %q", entry.RequestID)
	}
	if entry.ClientIP == nil || *entry.ClientIP == "" {
		t.Fatal("client_ip should be filled")
	}
}

func TestMiddlewareUnauthenticatedActorEmpty(t *testing.T) {
	w := newTestWriter(65536, 65536)
	e := newEngine(w, AudienceMerchant)
	e.POST("/api/test/v1/items", func(c *gin.Context) { c.String(401, "no") })

	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/test/v1/items", nil))

	entry := drain(t, w)
	if entry.ActorType != nil || entry.ActorID != nil || entry.MerchantID != nil {
		t.Fatalf("actor fields should be empty: %+v", entry)
	}
	if entry.StatusCode != 401 {
		t.Fatalf("status = %d", entry.StatusCode)
	}
}

func TestMiddlewareMerchantActor(t *testing.T) {
	w := newTestWriter(65536, 65536)
	gin.SetMode(gin.TestMode)
	e := gin.New()
	e.Use(func(c *gin.Context) {
		c.Set("request_id", "rid-test")
		auth.SetMerchantClaims(c, &auth.MerchantClaims{BaseClaims: auth.BaseClaims{Subject: "user-7"}, MerchantID: "42"})
		c.Next()
	})
	e.Use(w.Middleware(AudienceMerchant))
	e.POST("/api/test/v1/items", func(c *gin.Context) { c.String(200, "ok") })

	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/test/v1/items", nil))

	entry := drain(t, w)
	if entry.ActorType == nil || *entry.ActorType != ActorTypeMerchantUser {
		t.Fatalf("actor_type = %v", entry.ActorType)
	}
	if entry.ActorID == nil || *entry.ActorID != "user-7" {
		t.Fatalf("actor_id = %v", entry.ActorID)
	}
	if entry.MerchantID == nil || *entry.MerchantID != 42 {
		t.Fatalf("merchant_id = %v", entry.MerchantID)
	}
}

func TestMiddlewareBodyReadableByHandler(t *testing.T) {
	w := newTestWriter(65536, 65536)
	e := newEngine(w, AudienceMerchant)
	const payload = `{"name":"shop","password":"p@ss"}`
	e.POST("/api/test/v1/shops", func(c *gin.Context) {
		raw, err := io.ReadAll(c.Request.Body)
		if err != nil {
			t.Errorf("read body: %v", err)
		}
		c.String(200, string(raw))
	})

	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/test/v1/shops", strings.NewReader(payload)))

	if rec.Body.String() != payload {
		t.Fatalf("handler saw %q, want original payload", rec.Body.String())
	}
	entry := drain(t, w)
	if entry.RequestBody == nil || strings.Contains(*entry.RequestBody, "p@ss") {
		t.Fatalf("request body should be captured and masked: %v", entry.RequestBody)
	}
	if entry.Response == nil || strings.Contains(*entry.Response, "p@ss") {
		t.Fatalf("response body should be captured and masked: %v", entry.Response)
	}
}

func TestMiddlewareResponseUnchangedAndStatus(t *testing.T) {
	w := newTestWriter(65536, 65536)
	e := newEngine(w, AudienceMerchant)
	e.PUT("/api/test/v1/items", func(c *gin.Context) {
		c.JSON(400, gin.H{"code": 400, "message": "bad request"})
	})

	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/api/test/v1/items", nil))

	const want = `{"code":400,"message":"bad request"}`
	if rec.Body.String() != want || rec.Code != 400 {
		t.Fatalf("response changed: %d %s", rec.Code, rec.Body.String())
	}
	entry := drain(t, w)
	if entry.StatusCode != 400 {
		t.Fatalf("status = %d", entry.StatusCode)
	}
	if entry.ErrorMessage == nil || *entry.ErrorMessage != "bad request" {
		t.Fatalf("error_message = %v", entry.ErrorMessage)
	}
	if entry.Response == nil || *entry.Response != want {
		t.Fatalf("response = %v", entry.Response)
	}
}

func TestMiddlewareEmptyResponse(t *testing.T) {
	w := newTestWriter(65536, 65536)
	e := newEngine(w, AudienceDevice)
	e.DELETE("/api/test/v1/items", func(c *gin.Context) { c.Status(http.StatusNoContent) })

	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/api/test/v1/items", nil))

	entry := drain(t, w)
	if entry.StatusCode != http.StatusNoContent {
		t.Fatalf("status = %d", entry.StatusCode)
	}
	if entry.Response != nil {
		t.Fatalf("empty response should not be recorded: %v", *entry.Response)
	}
}

func TestMiddlewareRequestTruncation(t *testing.T) {
	w := newTestWriter(10, 65536)
	e := newEngine(w, AudienceMerchant)
	e.POST("/api/test/v1/items", func(c *gin.Context) {
		raw, _ := io.ReadAll(c.Request.Body)
		c.String(200, string(raw))
	})

	body := "0123456789ABCDEF"
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/test/v1/items", strings.NewReader(body)))

	if rec.Body.String() != body {
		t.Fatal("handler must still receive the full body")
	}
	entry := drain(t, w)
	if !entry.RequestBodyTruncated {
		t.Fatal("request_body_truncated should be true")
	}
	if entry.RequestBody == nil || len(*entry.RequestBody) > 10 {
		t.Fatalf("request body not truncated: %v", entry.RequestBody)
	}
}

func TestMiddlewareResponseTruncation(t *testing.T) {
	w := newTestWriter(65536, 10)
	e := newEngine(w, AudiencePlatform)
	e.POST("/api/test/v1/items", func(c *gin.Context) { c.String(200, strings.Repeat("a", 100)) })

	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/test/v1/items", nil))

	if rec.Body.Len() != 100 {
		t.Fatal("client must receive the full response")
	}
	entry := drain(t, w)
	if !entry.ResponseTruncated {
		t.Fatal("response_truncated should be true")
	}
	if entry.Response == nil || len(*entry.Response) > 10 {
		t.Fatalf("response not truncated: %v", entry.Response)
	}
}

func TestMiddlewareBinaryResponseNotCaptured(t *testing.T) {
	w := newTestWriter(65536, 65536)
	e := newEngine(w, AudienceDevice)
	e.POST("/api/test/v1/upload", func(c *gin.Context) {
		c.Data(200, "image/png", []byte{0x89, 0x50, 0x4e, 0x47})
	})

	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/test/v1/upload", nil))

	if rec.Body.Len() != 4 {
		t.Fatal("binary response body changed")
	}
	entry := drain(t, w)
	if entry.Response != nil {
		t.Fatalf("binary response should not be captured: %v", *entry.Response)
	}
	if entry.StatusCode != 200 {
		t.Fatal("status should still be recorded")
	}
}

func TestMiddlewareFlushStopsCapture(t *testing.T) {
	w := newTestWriter(65536, 65536)
	e := newEngine(w, AudienceDevice)
	e.POST("/api/test/v1/stream", func(c *gin.Context) {
		c.Writer.WriteString("part1")
		c.Writer.Flush()
		c.Writer.WriteString("part2")
	})

	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/test/v1/stream", nil))

	if rec.Body.String() != "part1part2" {
		t.Fatalf("streamed body changed: %q", rec.Body.String())
	}
	entry := drain(t, w)
	if entry.Response != nil {
		t.Fatalf("streamed response should not be buffered: %v", *entry.Response)
	}
}

// stubWriter 用于验证 captureWriter 的转发行为（不依赖真实 HTTP 连接）。
type stubWriter struct {
	header    http.Header
	body      bytes.Buffer
	status    int
	usedReadF bool
}

func newStubWriter() *stubWriter { return &stubWriter{header: http.Header{}} }

func (s *stubWriter) Header() http.Header               { return s.header }
func (s *stubWriter) Write(b []byte) (int, error)       { return s.body.Write(b) }
func (s *stubWriter) WriteHeader(code int)              { s.status = code }
func (s *stubWriter) WriteHeaderNow()                   {}
func (s *stubWriter) WriteString(v string) (int, error) { return s.body.WriteString(v) }
func (s *stubWriter) Status() int                       { return s.status }
func (s *stubWriter) Size() int                         { return s.body.Len() }
func (s *stubWriter) Written() bool                     { return s.status != 0 }
func (s *stubWriter) Flush()                            {}
func (s *stubWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	return nil, nil, http.ErrNotSupported
}
func (s *stubWriter) CloseNotify() <-chan bool { return make(chan bool) }
func (s *stubWriter) Pusher() http.Pusher      { return nil }
func (s *stubWriter) ReadFrom(r io.Reader) (int64, error) {
	s.usedReadF = true
	return io.Copy(&s.body, r)
}

func TestCaptureWriterReadFromDelegatesWhenNotCapturing(t *testing.T) {
	stub := newStubWriter()
	stub.header.Set("Content-Type", "text/plain")
	cw := newCaptureWriter(stub, 64)

	cw.Flush() // 进入流式模式，停止采集
	n, err := cw.ReadFrom(strings.NewReader("stream"))
	if err != nil || n != 6 {
		t.Fatalf("ReadFrom = %d, %v", n, err)
	}
	if !stub.usedReadF {
		t.Fatal("ReadFrom should delegate to underlying writer when not capturing")
	}
	if stub.body.String() != "stream" {
		t.Fatalf("body = %q", stub.body.String())
	}
}

func TestCaptureWriterReadFromCapturesWhenCapturing(t *testing.T) {
	stub := newStubWriter()
	stub.header.Set("Content-Type", "text/plain")
	cw := newCaptureWriter(stub, 64)

	n, err := cw.ReadFrom(strings.NewReader("payload"))
	if err != nil || n != 7 {
		t.Fatalf("ReadFrom = %d, %v", n, err)
	}
	if stub.body.String() != "payload" {
		t.Fatalf("client body = %q", stub.body.String())
	}
	if cw.Body() != "payload" {
		t.Fatalf("captured body = %q", cw.Body())
	}
}

func TestCaptureWriterPushUnsupported(t *testing.T) {
	cw := newCaptureWriter(newStubWriter(), 64)
	if err := cw.Push("/x", nil); err != http.ErrNotSupported {
		t.Fatalf("Push err = %v, want ErrNotSupported", err)
	}
}
