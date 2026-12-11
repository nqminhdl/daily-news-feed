package handler

import (
	"strconv"
	"time"

	"github.com/mmcdole/gofeed"

	"daily-news-feed/pkg/backend"
	"daily-news-feed/pkg/config"
	"daily-news-feed/pkg/receiver"
	"daily-news-feed/pkg/util"
)

// notifyFunc delivers one new post to a category's channels.
type notifyFunc func(c *config.Category, category, title, link, pubDate string)

func FeedHandler() {
	run(config.ReadConfig(), receiver.SendNotification)
}

func run(cfg config.Config, notify notifyFunc) {
	logger := util.Logger()
	fp := gofeed.NewParser()
	fp.UserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/58.0.3029.110 Safari/537.3"

	categories := cfg.Categories
	backendConfig := cfg.PositionConfig

	// Get max age from config, default to 30 days if not specified
	maxAge := 30
	if cfg.FeedConfig.MaxAgeInDays > 0 {
		maxAge = cfg.FeedConfig.MaxAgeInDays
	}
	cutoffTime := time.Now().AddDate(0, 0, -maxAge)

	housekeep(backendConfig, cutoffTime, cfg.Housekeeping)

	for name, category := range categories {
		for _, feed := range category.Feed {
			logger.Infof("Parsing feed - Category: %s, Feed: %s", name, feed.Name)

			parsedURL, err := fp.ParseURL(feed.URL)
			if err != nil {
				logger.Errorf("Failed to parse URL %s: %v", feed.URL, err)
				continue // Skip this feed but continue with others
			}

			for _, item := range parsedURL.Items {
				// Skip items older than maxAge
				if item.PublishedParsed != nil && item.PublishedParsed.Before(cutoffTime) {
					logger.Debugf("Skipping old item: %s (published: %s)", item.Title, item.PublishedParsed)
					continue
				}

				logger.Debugf("Processing item: %s", item.Title)
				pubDate := getPubDate(item)

				exists, err := storeBackend(backendConfig, item.Title, item.Link, pubDate)
				if err != nil {
					logger.Errorf("Failed to store item %s: %v", item.Title, err)
					continue
				}

				// Only send notification for new items
				if !exists {
					notify(&category, name, item.Title, item.Link, pubDate)
				}
			}
		}
	}
}

// housekeep prunes stored positions older than cutoff and positions matching
// housekeeping.removePosts. Failures are logged, never fatal.
func housekeep(pc config.PositionConfig, cutoff time.Time, hk config.Housekeeping) {
	logger := util.Logger()

	var prefixes []string
	for _, r := range hk.RemovePosts {
		if r.LinkPrefix == "" { // empty prefix would match every position
			logger.Errorf("housekeeping.removePosts %q has empty linkPrefix, skipping", r.Name)
			continue
		}
		prefixes = append(prefixes, r.LinkPrefix)
	}

	var removed int64
	var err error
	switch pc.Backend {
	case "filesystem":
		var n int
		n, err = backend.FsCleanup(pc.Filesystem.Path, cutoff.Unix(), prefixes)
		removed = int64(n)
	case "sqlite":
		removed, err = backend.SQLiteCleanup(pc.Sqlite.Path, cutoff.Unix(), prefixes)
	case "redis":
		removed, err = backend.RedisCleanup(pc.Redis, cutoff.Unix(), prefixes)
	default:
		logger.Errorf("unsupported backend type: %s", pc.Backend)
		return
	}
	if err != nil {
		logger.Errorf("Housekeeping failed: %v", err)
		return
	}
	logger.Infof("Housekeeping removed %d positions", removed)
}

// getPubDate returns the publication date as a Unix timestamp string
func getPubDate(item *gofeed.Item) string {
	if item.PublishedParsed != nil {
		return strconv.FormatInt(item.PublishedParsed.Unix(), 10)
	}
	return strconv.FormatInt(time.Now().Unix(), 10)
}

// storeBackend stores an item in the configured backend
func storeBackend(pc config.PositionConfig, title, link, pubDate string) (bool, error) {
	logger := util.Logger()
	switch pc.Backend {
	case "filesystem":
		return backend.FsDataWriting(pc.Filesystem.Path, title, link, pubDate)
	case "sqlite":
		return backend.SQLiteWriting(pc.Sqlite.Path, title, link, pubDate)
	case "redis":
		return backend.RedisWriting(pc.Redis, link, pubDate)
	default:
		logger.Errorf("unsupported backend type: %s", pc.Backend)
		return false, nil
	}
}
