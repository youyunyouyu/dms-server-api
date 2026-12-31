package accesslog

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"go.uber.org/zap"

	"dms-server-api/internal/config"
)

// Inserter 由 Repository 实现；Writer 只依赖这一个方法，测试可注入假实现。
type Inserter interface {
	Insert(ctx context.Context, logs []*AccessLog) error
}

// Writer 是有界内存队列 + 后台批量写入 worker。
//
// 保证：
//   - Enqueue 永不阻塞请求线程，队列满时丢弃并累加 dropped。
//   - 批量 INSERT，不逐条写库。
//   - 写库失败只记 error，不影响业务。
//   - Close 时停止接收、排空队列，超时强制返回。
type Writer struct {
	cfg      config.AccessLogOptions
	inserter Inserter
	logger   *zap.Logger

	queue chan *AccessLog

	// mu 保护 closed，避免 Close 与并发 Enqueue 同时操作 channel 造成 panic。
	mu     sync.RWMutex
	closed bool

	wg      sync.WaitGroup
	dropped atomic.Int64
}

// NewWriter 构造 Writer，调用 Start 后才开始消费队列。
func NewWriter(cfg config.AccessLogOptions, inserter Inserter, logger *zap.Logger) *Writer {
	return &Writer{
		cfg:      cfg,
		inserter: inserter,
		logger:   logger,
		queue:    make(chan *AccessLog, cfg.QueueSize),
	}
}

// Start 启动后台批量写入 goroutine。
func (w *Writer) Start() {
	w.wg.Add(1)
	go w.loop()
}

// Enqueue 非阻塞投递一条日志；队列已关闭或已满时丢弃。
func (w *Writer) Enqueue(entry *AccessLog) {
	if entry == nil {
		return
	}
	w.mu.RLock()
	defer w.mu.RUnlock()
	if w.closed {
		w.dropped.Add(1)
		return
	}
	select {
	case w.queue <- entry:
	default:
		w.dropped.Add(1)
	}
}

// Dropped 返回累计丢弃条数。
func (w *Writer) Dropped() int64 { return w.dropped.Load() }

// Close 停止接收新日志并排空队列，最多等待 shutdown_timeout。
func (w *Writer) Close(ctx context.Context) {
	w.mu.Lock()
	if w.closed {
		w.mu.Unlock()
		return
	}
	w.closed = true
	close(w.queue)
	w.mu.Unlock()

	done := make(chan struct{})
	go func() {
		w.wg.Wait()
		close(done)
	}()

	timeout := w.cfg.ShutdownTimeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	select {
	case <-done:
	case <-time.After(timeout):
		w.logger.Warn("accesslog shutdown timeout, pending logs dropped")
	case <-ctx.Done():
	}

	if n := w.dropped.Load(); n > 0 {
		w.logger.Warn("accesslog dropped records", zap.Int64("dropped", n))
	}
}

// loop 持续消费队列，凑满 batch_size 或 flush_interval 到期就落库。
func (w *Writer) loop() {
	defer w.wg.Done()

	batch := make([]*AccessLog, 0, w.cfg.BatchSize)
	timer := time.NewTimer(w.cfg.FlushInterval)
	defer timer.Stop()

	for {
		select {
		case entry, ok := <-w.queue:
			if !ok {
				w.flush(batch)
				return
			}
			batch = append(batch, entry)
			if len(batch) >= w.cfg.BatchSize {
				batch = w.flush(batch)
			}
		case <-timer.C:
			batch = w.flush(batch)
			timer.Reset(w.cfg.FlushInterval)
		}
	}
}

// flush 写库并复用 batch 底层数组；返回长度为 0 的切片。
// 不用带超时的 ctx：写库卡住时由 Close 的 ShutdownTimeout 兜底，避免两套超时语义。
func (w *Writer) flush(batch []*AccessLog) []*AccessLog {
	if len(batch) == 0 {
		return batch[:0]
	}
	if err := w.inserter.Insert(context.Background(), batch); err != nil {
		w.logger.Error("accesslog insert failed", zap.Int("count", len(batch)), zap.Error(err))
	}
	return batch[:0]
}
