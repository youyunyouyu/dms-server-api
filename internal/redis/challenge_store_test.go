package redis

import (
	"context"
	"errors"
	"testing"
	"time"

	miniredis "github.com/alicebob/miniredis/v2"
	goredis "github.com/redis/go-redis/v9"
)

// newTestStore 用 miniredis 构造一个可用的 ChallengeStore。
func newTestStore(t *testing.T) (*ChallengeStore, *miniredis.Miniredis) {
	t.Helper()
	mr := miniredis.RunT(t)
	client := goredis.NewClient(&goredis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	return NewChallengeStore(&Client{Client: client}), mr
}

func TestChallengeStoreSaveAndTTL(t *testing.T) {
	store, mr := newTestStore(t)
	ctx := context.Background()

	ch := Challenge{Mid: "SJK600001", KeyID: "key-1", Purpose: "device_auth"}
	if err := store.Save(ctx, "noncehash", ch, 60*time.Second); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	key := challengeKey("noncehash")
	if !mr.Exists(key) {
		t.Fatalf("expected redis key %q to exist", key)
	}
	if ttl := mr.TTL(key); ttl <= 0 || ttl > 60*time.Second {
		t.Fatalf("ttl = %v, want (0, 60s]", ttl)
	}
}

func TestChallengeStoreConsumeOnce(t *testing.T) {
	store, mr := newTestStore(t)
	ctx := context.Background()

	ch := Challenge{Mid: "SJK600001", KeyID: "key-1", Purpose: "device_auth"}
	if err := store.Save(ctx, "noncehash", ch, 60*time.Second); err != nil {
		t.Fatal(err)
	}

	if err := store.Consume(ctx, "noncehash", ch); err != nil {
		t.Fatalf("first Consume() error = %v", err)
	}
	if mr.Exists(challengeKey("noncehash")) {
		t.Fatal("challenge should be deleted after successful consume")
	}

	if err := store.Consume(ctx, "noncehash", ch); !errors.Is(err, ErrChallengeNotFound) {
		t.Fatalf("second Consume() error = %v, want ErrChallengeNotFound", err)
	}
}

func TestChallengeStoreMismatchKeepsChallenge(t *testing.T) {
	store, mr := newTestStore(t)
	ctx := context.Background()

	saved := Challenge{Mid: "SJK600001", KeyID: "key-1", Purpose: "device_auth"}
	if err := store.Save(ctx, "noncehash", saved, 60*time.Second); err != nil {
		t.Fatal(err)
	}

	diffKey := Challenge{Mid: "SJK600001", KeyID: "key-2", Purpose: "device_auth"}
	if err := store.Consume(ctx, "noncehash", diffKey); !errors.Is(err, ErrChallengeMismatch) {
		t.Fatalf("Consume() error = %v, want ErrChallengeMismatch", err)
	}
	if !mr.Exists(challengeKey("noncehash")) {
		t.Fatal("mismatched consume must not delete the challenge")
	}

	diffMid := Challenge{Mid: "SJK600002", KeyID: "key-1", Purpose: "device_auth"}
	if err := store.Consume(ctx, "noncehash", diffMid); !errors.Is(err, ErrChallengeMismatch) {
		t.Fatalf("Consume() error = %v, want ErrChallengeMismatch", err)
	}

	// 正确的绑定信息仍可消费
	if err := store.Consume(ctx, "noncehash", saved); err != nil {
		t.Fatalf("Consume() with correct binding error = %v", err)
	}
}

func TestChallengeStoreUnavailable(t *testing.T) {
	store := NewChallengeStore(nil)
	ctx := context.Background()

	if store.Available() {
		t.Fatal("store built from nil client should be unavailable")
	}

	ch := Challenge{Mid: "SJK600001", KeyID: "key-1", Purpose: "device_auth"}
	if err := store.Save(ctx, "h", ch, time.Minute); !errors.Is(err, ErrChallengeStoreUnavailable) {
		t.Fatalf("Save() error = %v, want ErrChallengeStoreUnavailable", err)
	}
	if err := store.Consume(ctx, "h", ch); !errors.Is(err, ErrChallengeStoreUnavailable) {
		t.Fatalf("Consume() error = %v, want ErrChallengeStoreUnavailable", err)
	}
}

func TestChallengeStoreExpired(t *testing.T) {
	store, mr := newTestStore(t)
	ctx := context.Background()

	ch := Challenge{Mid: "SJK600001", KeyID: "key-1", Purpose: "device_auth"}
	if err := store.Save(ctx, "noncehash", ch, 60*time.Second); err != nil {
		t.Fatal(err)
	}

	mr.FastForward(2 * time.Minute)
	if err := store.Consume(ctx, "noncehash", ch); !errors.Is(err, ErrChallengeNotFound) {
		t.Fatalf("Consume() after expiry error = %v, want ErrChallengeNotFound", err)
	}
}
