package backend

import (
	"context"
	"testing"

	"github.com/alicebob/miniredis/v2"

	"daily-news-feed/pkg/config"
)

func newRedis(t *testing.T) (config.Redis, *miniredis.Miniredis) {
	t.Helper()
	mr := miniredis.RunT(t)
	return config.Redis{Host: mr.Host(), Port: mr.Port(), Database: 0}, mr
}

func TestRedisWritingDedupAndValidation(t *testing.T) {
	cfg, _ := newRedis(t)

	if exists, err := RedisWriting(cfg, "https://a.example/1", "1500"); err != nil || exists {
		t.Fatalf("first write exists=%v err=%v", exists, err)
	}
	if exists, err := RedisWriting(cfg, "https://a.example/1", "1500"); err != nil || !exists {
		t.Fatalf("second write exists=%v err=%v", exists, err)
	}
	if _, err := RedisWriting(cfg, "https://a.example/2", "not-a-number"); err == nil {
		t.Fatal("want error for non-numeric pubDate")
	}
	members, _ := redisClient(cfg).ZRange(context.Background(), redisPositionsKey, 0, -1).Result()
	if len(members) != 1 {
		t.Fatalf("members = %v", members)
	}
}

func TestRedisCleanup(t *testing.T) {
	cfg, _ := newRedis(t)
	for _, s := range seeds {
		if _, err := RedisWriting(cfg, s.link, s.pub); err != nil {
			t.Fatal(err)
		}
	}

	removed, err := RedisCleanup(cfg, cutoff, prefixes)
	if err != nil || removed != 2 {
		t.Fatalf("removed=%d err=%v", removed, err)
	}
	members, _ := redisClient(cfg).ZRange(context.Background(), redisPositionsKey, 0, -1).Result()
	want := wantLinks()
	if len(members) != len(want) {
		t.Fatalf("members = %v", members)
	}
	for _, m := range members {
		if !want[m] {
			t.Fatalf("unexpected %s", m)
		}
	}

	if n, err := RedisCleanup(cfg, cutoff, prefixes); err != nil || n != 0 {
		t.Fatalf("second run removed=%d err=%v", n, err)
	}
}

func TestRedisCleanupAgeBoundaryIsExclusive(t *testing.T) {
	cfg, _ := newRedis(t)
	_, _ = RedisWriting(cfg, "https://a.example/at-cutoff", "1000")
	_, _ = RedisWriting(cfg, "https://a.example/before", "999")

	if n, err := RedisCleanup(cfg, 1000, nil); err != nil || n != 1 {
		t.Fatalf("removed=%d err=%v, want only the post before the cutoff", n, err)
	}
}

func TestRedisCleanupTreatsGlobCharsLiterally(t *testing.T) {
	cfg, _ := newRedis(t)
	for _, l := range []string{"https://a.example/x*y/1", "https://a.example/xzzy/1"} {
		if _, err := RedisWriting(cfg, l, "1500"); err != nil {
			t.Fatal(err)
		}
	}

	if n, err := RedisCleanup(cfg, 0, []string{"https://a.example/x*y/"}); err != nil || n != 1 {
		t.Fatalf("removed=%d err=%v, want only the literal match", n, err)
	}
	if exists, _ := RedisWriting(cfg, "https://a.example/xzzy/1", "1500"); !exists {
		t.Error("glob prefix removed a link it should not match")
	}
}
