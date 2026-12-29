package caiyunjuan

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	goredis "github.com/redis/go-redis/v9"
)

// tokenSkew 提前过期余量，避免使用临界 token 触发厂商 401。
const tokenSkew = 2 * time.Minute

// tokenState 访问令牌及获取它的账号主键。
type tokenState struct {
	AccessToken string    `json:"access_token"`
	AccountID   uint64    `json:"account_id"`
	ExpiresAt   time.Time `json:"expires_at"`
}

// tokenManager 负责 token 获取与缓存。
//
// 缓存优先级：进程内 -> Redis -> 调厂商接口。Redis 不可用时退化为进程内单飞（mutex）。
// 多实例并发刷新用 Redis SET NX 锁抑制，只做抑制不保证强互斥：抢锁失败者等待缓存，
// 超时后允许各自取一次 token（厂商允许多个有效 token，代价可接受）。
type tokenManager struct {
	appID     string
	appSecret string
	timezone  int
	redis     *goredis.Client
	fetch     func(ctx context.Context) (*tokenState, error)

	mu     sync.Mutex
	cached *tokenState
}

const tokenKeyPrefix = "dms:integration:caiyunjuan:"

func (m *tokenManager) cacheKey() string { return tokenKeyPrefix + "token:" + m.appID }
func (m *tokenManager) lockKey() string  { return tokenKeyPrefix + "token-lock:" + m.appID }

// Token 返回可用 token。
func (m *tokenManager) Token(ctx context.Context) (*tokenState, error) {
	if st := m.localValid(); st != nil {
		return st, nil
	}
	if st := m.fromRedis(ctx); st != nil {
		m.setLocal(st)
		return st, nil
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	// 双重检查：等锁期间可能已被其它 goroutine 填充（已持锁，须用无锁版本）
	if st := m.localValidLocked(); st != nil {
		return st, nil
	}
	if st := m.fromRedis(ctx); st != nil {
		m.setLocalLocked(st)
		return st, nil
	}

	if m.redis != nil {
		acquired, err := m.redis.SetNX(ctx, m.lockKey(), "1", 15*time.Second).Result()
		if err == nil && !acquired {
			if st := m.waitCache(ctx); st != nil {
				m.setLocalLocked(st)
				return st, nil
			}
		}
	}

	st, err := m.fetch(ctx)
	if err != nil {
		return nil, err
	}
	m.setLocalLocked(st)
	m.toRedis(ctx, st)
	return st, nil
}

// Invalidate 作废本地与 Redis 缓存（收到 2003/2004 时调用）。
func (m *tokenManager) Invalidate(ctx context.Context) {
	m.mu.Lock()
	m.cached = nil
	m.mu.Unlock()
	if m.redis != nil {
		_ = m.redis.Del(ctx, m.cacheKey()).Err()
	}
}

func (m *tokenManager) localValid() *tokenState {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.localValidLocked()
}

// localValidLocked 判断进程内缓存是否可用；调用方必须已持锁。
func (m *tokenManager) localValidLocked() *tokenState {
	if m.cached != nil && time.Now().Add(tokenSkew).Before(m.cached.ExpiresAt) {
		return m.cached
	}
	return nil
}

func (m *tokenManager) setLocal(st *tokenState) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.setLocalLocked(st)
}

// setLocalLocked 写进程内缓存；调用方必须已持锁。
func (m *tokenManager) setLocalLocked(st *tokenState) { m.cached = st }

func (m *tokenManager) fromRedis(ctx context.Context) *tokenState {
	if m.redis == nil {
		return nil
	}
	raw, err := m.redis.Get(ctx, m.cacheKey()).Bytes()
	if err != nil {
		return nil
	}
	var st tokenState
	if err := json.Unmarshal(raw, &st); err != nil {
		return nil
	}
	if time.Now().Add(tokenSkew).After(st.ExpiresAt) {
		return nil
	}
	return &st
}

func (m *tokenManager) toRedis(ctx context.Context, st *tokenState) {
	if m.redis == nil {
		return
	}
	raw, err := json.Marshal(st)
	if err != nil {
		return
	}
	ttl := time.Until(st.ExpiresAt) - tokenSkew
	if ttl < time.Minute {
		ttl = time.Minute
	}
	_ = m.redis.Set(ctx, m.cacheKey(), raw, ttl).Err()
}

func (m *tokenManager) waitCache(ctx context.Context) *tokenState {
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for i := 0; i < 10; i++ {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			if st := m.fromRedis(ctx); st != nil {
				return st
			}
		}
	}
	return nil
}
