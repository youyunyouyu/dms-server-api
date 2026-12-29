package worker

import (
	"context"
	"time"

	"go.uber.org/zap"
)

// TaskHandler 是长期运行的后台任务函数。
// 函数内必须响应 ctx.Done() 以便 Worker 优雅关闭。
// 返回 error 会被 Worker 记录日志，但不会导致 Worker 提前退出。
type TaskHandler func(ctx context.Context) error

// TaskPeriodic 周期执行 fn；fn 的错误只记录日志，不中断循环。
func TaskPeriodic(log *zap.Logger, name string, interval time.Duration, fn func(ctx context.Context) error) TaskHandler {
	return func(ctx context.Context) error {
		log.Info("task started", zap.String("task", name), zap.Duration("interval", interval))
		defer log.Info("task stopped", zap.String("task", name))

		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return nil
			case <-ticker.C:
				if err := fn(ctx); err != nil {
					log.Warn("task run failed", zap.String("task", name), zap.Error(err))
				}
			}
		}
	}
}

// TaskEcho 是一个示例 TaskHandler。
// 它周期性地打 heartbeat 日志，ctx.Done() 时返回 nil。
// 真实业务任务可以参考这个模式实现自己的循环逻辑。
func TaskEcho(log *zap.Logger, name string, interval time.Duration) TaskHandler {
	return func(ctx context.Context) error {
		log.Info("task started", zap.String("task", name), zap.Duration("interval", interval))
		defer log.Info("task stopped", zap.String("task", name))

		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return nil
			case t := <-ticker.C:
				log.Info("task heartbeat",
					zap.String("task", name),
					zap.Time("tick", t),
				)
			}
		}
	}
}
