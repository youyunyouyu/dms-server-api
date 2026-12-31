package accesslog

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"go.uber.org/zap"

	"dms-server-api/internal/config"
)

func testOptions() config.AccessLogOptions {
	return config.AccessLogOptions{
		Enabled:             true,
		QueueSize:           100,
		BatchSize:           100,
		FlushInterval:       time.Second,
		MaxRequestBodySize:  65536,
		MaxResponseBodySize: 65536,
		ShutdownTimeout:     time.Second,
	}
}

// fakeInserter 记录每次批量写入的条数，可注入错误。
type fakeInserter struct {
	mu      sync.Mutex
	batches [][]*AccessLog
	err     error
}

func (f *fakeInserter) Insert(_ context.Context, logs []*AccessLog) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.batches = append(f.batches, logs)
	return f.err
}

func (f *fakeInserter) total() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, b := range f.batches {
		n += len(b)
	}
	return n
}

func TestWriterBatchFlush(t *testing.T) {
	ins := &fakeInserter{}
	cfg := testOptions()
	cfg.BatchSize = 3
	cfg.FlushInterval = 10 * time.Millisecond

	w := NewWriter(cfg, ins, zap.NewNop())
	w.Start()
	defer w.Close(context.Background())

	for i := 0; i < 5; i++ {
		w.Enqueue(&AccessLog{RequestID: "r", Audience: AudienceOpen, Method: "POST", URL: "/open/v1/orders"})
	}

	deadline := time.Now().Add(2 * time.Second)
	for ins.total() < 5 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if ins.total() != 5 {
		t.Fatalf("inserted %d, want 5", ins.total())
	}
	for _, b := range ins.batches {
		if len(b) > cfg.BatchSize {
			t.Fatalf("batch size %d exceeds %d", len(b), cfg.BatchSize)
		}
	}
}

func TestWriterDropsWhenQueueFull(t *testing.T) {
	ins := &fakeInserter{}
	cfg := testOptions()
	cfg.QueueSize = 1

	w := NewWriter(cfg, ins, zap.NewNop()) // 不 Start：模拟 worker 不消费
	for i := 0; i < 3; i++ {
		w.Enqueue(&AccessLog{RequestID: "r", Audience: AudienceDevice, Method: "POST", URL: "/api/device/v1/status"})
	}
	if got := w.Dropped(); got != 2 {
		t.Fatalf("dropped = %d, want 2", got)
	}
	if ins.total() != 0 {
		t.Fatal("nothing should be inserted while worker is not running")
	}
}

func TestWriterInsertFailureDoesNotPanic(t *testing.T) {
	ins := &fakeInserter{err: errors.New("mysql down")}
	cfg := testOptions()
	cfg.BatchSize = 1
	cfg.FlushInterval = 5 * time.Millisecond

	w := NewWriter(cfg, ins, zap.NewNop())
	w.Start()
	w.Enqueue(&AccessLog{RequestID: "r", Audience: AudienceMerchant, Method: "DELETE", URL: "/api/merchant/v1/shops/1"})

	deadline := time.Now().Add(time.Second)
	for ins.total() < 1 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if ins.total() != 1 {
		t.Fatal("entry should still be handed to inserter even if it fails")
	}
	w.Close(context.Background())
}

func TestWriterCloseDrainsQueue(t *testing.T) {
	ins := &fakeInserter{}
	cfg := testOptions()
	cfg.BatchSize = 100
	cfg.FlushInterval = time.Hour // 只能靠 Close 排空

	w := NewWriter(cfg, ins, zap.NewNop())
	w.Start()
	for i := 0; i < 4; i++ {
		w.Enqueue(&AccessLog{RequestID: "r", Audience: AudiencePlatform, Method: "POST", URL: "/api/platform/v1/users"})
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	w.Close(ctx)

	if ins.total() != 4 {
		t.Fatalf("drained %d, want 4", ins.total())
	}

	// 关闭后再投递应被丢弃，不能 panic。
	w.Enqueue(&AccessLog{RequestID: "late", Audience: AudiencePlatform, Method: "POST", URL: "/x"})
	if w.Dropped() != 1 {
		t.Fatalf("dropped = %d, want 1", w.Dropped())
	}
}
