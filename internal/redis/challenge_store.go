// 设备认证 Challenge 的 Redis 存取。
//
// 设计要点：
//   - key 固定为 dms:device:auth:challenge:{sha256(nonce)}。
//   - value 是固定结构的 JSON 字符串，绑定的 mid / key_id / purpose 都在里面。
//   - 消费使用 Lua 脚本原子完成「读取 → 整串比对 → 删除」，
//     不依赖 Redis 的 cjson，因此可以在 miniredis 下稳定运行。
//   - Redis 未启用（Client 为 nil）时一律返回 ErrChallengeStoreUnavailable，
//     调用方必须 fail-closed（返回 503），不能降级为无状态认证。
package redis

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/redis/go-redis/v9"
)

// challengeKeyPrefix 是 Challenge key 的固定前缀。
const challengeKeyPrefix = "dms:device:auth:challenge:"

// Challenge 是写入 Redis 的挑战绑定信息。
type Challenge struct {
	Mid     string `json:"mid"`
	KeyID   string `json:"key_id"`
	Purpose string `json:"purpose"`
}

// ChallengeStore 相关错误。
var (
	// ErrChallengeStoreUnavailable Redis 未启用或不可达。
	ErrChallengeStoreUnavailable = errors.New("device challenge store is unavailable")

	// ErrChallengeNotFound Challenge 不存在或已过期。
	ErrChallengeNotFound = errors.New("device challenge not found or expired")

	// ErrChallengeMismatch Challenge 与请求绑定的 mid / key_id / purpose 不一致。
	ErrChallengeMismatch = errors.New("device challenge does not match request")
)

// ChallengeStore 封装设备认证 Challenge 的写入与原子消费。
// 零值（或 client 为 nil）表示不可用。
type ChallengeStore struct {
	client *redis.Client
}

// NewChallengeStore 从 internal/redis.Client 构造 ChallengeStore。
// 传入 nil 时返回一个不可用的 Store，所有方法返回 ErrChallengeStoreUnavailable。
func NewChallengeStore(c *Client) *ChallengeStore {
	if c == nil || c.Client == nil {
		return &ChallengeStore{}
	}
	return &ChallengeStore{client: c.Client}
}

// Available 报告底层 Redis 是否可用。
func (s *ChallengeStore) Available() bool {
	return s != nil && s.client != nil
}

// challengeKey 拼接 Redis key。
func challengeKey(nonceHash string) string {
	return challengeKeyPrefix + nonceHash
}

// encodeChallenge 把 Challenge 序列化为确定性 JSON 字符串。
func encodeChallenge(ch Challenge) (string, error) {
	b, err := json.Marshal(ch)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// consumeScript 原子消费 Challenge：
//
//	GET key            → 不存在返回 0
//	整串比对 ARGV[1]    → 不一致返回 -1（不删除，合法请求仍可重试）
//	DEL key            → 返回 1
var consumeScript = redis.NewScript(`
local v = redis.call('GET', KEYS[1])
if not v then
  return 0
end
if v ~= ARGV[1] then
  return -1
end
redis.call('DEL', KEYS[1])
return 1
`)

// Save 写入 Challenge 并设置 TTL。
func (s *ChallengeStore) Save(ctx context.Context, nonceHash string, ch Challenge, ttl time.Duration) error {
	if !s.Available() {
		return ErrChallengeStoreUnavailable
	}
	value, err := encodeChallenge(ch)
	if err != nil {
		return err
	}
	return s.client.Set(ctx, challengeKey(nonceHash), value, ttl).Err()
}

// Consume 原子校验并删除 Challenge。
//
// 返回值：
//   - nil                    消费成功
//   - ErrChallengeNotFound   key 不存在或已过期
//   - ErrChallengeMismatch   绑定信息不一致，key 未被删除
//   - ErrChallengeStoreUnavailable / 其他  Redis 异常
func (s *ChallengeStore) Consume(ctx context.Context, nonceHash string, ch Challenge) error {
	if !s.Available() {
		return ErrChallengeStoreUnavailable
	}
	value, err := encodeChallenge(ch)
	if err != nil {
		return err
	}
	res, err := consumeScript.Run(ctx, s.client, []string{challengeKey(nonceHash)}, value).Int()
	if err != nil {
		return err
	}
	switch res {
	case 1:
		return nil
	case -1:
		return ErrChallengeMismatch
	default:
		return ErrChallengeNotFound
	}
}
