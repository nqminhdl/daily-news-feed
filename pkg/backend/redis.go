package backend

import (
	"context"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"

	"daily-news-feed/pkg/config"
	"daily-news-feed/pkg/util"
)

// Positions live in one sorted set: member = post link, score = pubDate (unix seconds).
const redisPositionsKey = "daily-news-feed:positions"

var (
	redisMu      sync.Mutex
	redisClients = map[string]*redis.Client{}
)

// redisClient returns one shared client per server and DB for the life of the process.
func redisClient(cfg config.Redis) *redis.Client {
	id := cfg.Addr() + "/" + strconv.Itoa(cfg.Database) + "/" + cfg.Username
	redisMu.Lock()
	defer redisMu.Unlock()
	if c, ok := redisClients[id]; ok {
		return c
	}
	c := redis.NewClient(&redis.Options{
		Addr:        cfg.Addr(),
		Username:    cfg.Username,
		Password:    cfg.Password,
		DB:          cfg.Database,
		DialTimeout: 5 * time.Second,
	})
	redisClients[id] = c
	return c
}

// RedisWriting records link. It returns true when the link was already stored.
func RedisWriting(cfg config.Redis, link string, pubDate string) (bool, error) {
	logger := util.Logger()
	score, err := strconv.ParseInt(pubDate, 10, 64)
	if err != nil {
		logger.Errorf("Failed to parse pubDate: %v", err)
		return false, err
	}

	added, err := redisClient(cfg).ZAddNX(context.Background(), redisPositionsKey, redis.Z{
		Score:  float64(score),
		Member: link,
	}).Result()
	if err != nil {
		logger.Errorf("Failed to write to Redis: %v", err)
		return false, err
	}
	if added == 0 {
		logger.Debugf("Position '%s' already exists", link)
		return true, nil
	}
	return false, nil
}

// RedisCleanup drops positions published before cutoff (unix seconds) or whose
// link starts with one of linkPrefixes. Returns the number removed.
func RedisCleanup(cfg config.Redis, cutoff int64, linkPrefixes []string) (int64, error) {
	ctx := context.Background()
	c := redisClient(cfg)

	removed, err := c.ZRemRangeByScore(ctx, redisPositionsKey, "-inf", "("+strconv.FormatInt(cutoff, 10)).Result()
	if err != nil {
		return 0, err
	}

	for _, prefix := range linkPrefixes {
		n, err := redisRemoveByPrefix(ctx, c, prefix)
		removed += n
		if err != nil {
			return removed, err
		}
	}
	return removed, nil
}

func redisRemoveByPrefix(ctx context.Context, c *redis.Client, prefix string) (int64, error) {
	var removed int64
	var cursor uint64
	for {
		// ZSCAN returns member, score pairs. MATCH narrows the scan, HasPrefix is the real check.
		keys, next, err := c.ZScan(ctx, redisPositionsKey, cursor, escapeGlob(prefix)+"*", 1000).Result()
		if err != nil {
			return removed, err
		}
		var members []interface{}
		for i := 0; i < len(keys); i += 2 {
			if strings.HasPrefix(keys[i], prefix) {
				members = append(members, keys[i])
			}
		}
		if len(members) > 0 {
			n, err := c.ZRem(ctx, redisPositionsKey, members...).Result()
			if err != nil {
				return removed, err
			}
			removed += n
		}
		if next == 0 {
			return removed, nil
		}
		cursor = next
	}
}

var globEscaper = strings.NewReplacer(`\`, `\\`, `*`, `\*`, `?`, `\?`, `[`, `\[`, `]`, `\]`)

func escapeGlob(s string) string { return globEscaper.Replace(s) }
