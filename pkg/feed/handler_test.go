package handler

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/mmcdole/gofeed"

	"daily-news-feed/pkg/backend"
	"daily-news-feed/pkg/config"
)

func TestGetPubDate(t *testing.T) {
	published := time.Unix(1722988800, 0)
	if got := getPubDate(&gofeed.Item{PublishedParsed: &published}); got != "1722988800" {
		t.Errorf("with date = %s", got)
	}

	before := time.Now().Unix()
	got, err := strconv.ParseInt(getPubDate(&gofeed.Item{}), 10, 64)
	if err != nil || got < before {
		t.Errorf("without date = %d err=%v, want >= %d", got, err, before)
	}
}

func TestHousekeepFilesystem(t *testing.T) {
	path := filepath.Join(t.TempDir(), "position.yaml")
	now := time.Now()
	posts := map[string]time.Time{
		"https://keep.example/new":         now,
		"https://keep.example/old":         now.AddDate(0, 0, -31),
		"https://slack.engineering/recent": now,
	}
	for link, ts := range posts {
		if _, err := backend.FsDataWriting(path, "t", link, strconv.FormatInt(ts.Unix(), 10)); err != nil {
			t.Fatal(err)
		}
	}

	hk := config.Housekeeping{RemovePosts: []config.RemovePosts{
		{Name: "slack", LinkPrefix: "https://slack.engineering/"},
		{Name: "empty must be ignored", LinkPrefix: ""},
	}}
	var pc config.PositionConfig
	pc.Backend = "filesystem"
	pc.Filesystem.Path = path
	housekeep(pc, now.AddDate(0, 0, -30), hk)

	// Only the recent keep.example post survives. Re-adding reports exists=true for it
	// and exists=false for the removed ones.
	for link, wantExists := range map[string]bool{
		"https://keep.example/new":         true,
		"https://keep.example/old":         false,
		"https://slack.engineering/recent": false,
	} {
		exists, err := backend.FsDataWriting(path, "t", link, strconv.FormatInt(now.Unix(), 10))
		if err != nil || exists != wantExists {
			t.Errorf("%s exists=%v err=%v, want exists=%v", link, exists, err, wantExists)
		}
	}
}

type sent struct{ category, title, link string }

func rssServer(t *testing.T, items map[string]time.Time) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/feed.xml", func(w http.ResponseWriter, r *http.Request) {
		var b strings.Builder
		b.WriteString(`<?xml version="1.0"?><rss version="2.0"><channel><title>t</title>`)
		for title, ts := range items {
			fmt.Fprintf(&b, `<item><title>%s</title><link>https://blog.example/%s</link><pubDate>%s</pubDate></item>`,
				title, title, ts.UTC().Format(time.RFC1123Z))
		}
		b.WriteString(`</channel></rss>`)
		w.Header().Set("Content-Type", "application/rss+xml")
		_, _ = w.Write([]byte(b.String()))
	})
	srv := httptest.NewServer(mux) // any other path is 404
	t.Cleanup(srv.Close)
	return srv
}

func testConfig(t *testing.T, feedURLs ...string) (config.Config, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "position.yaml")
	var feeds []config.Feed
	for i, u := range feedURLs {
		feeds = append(feeds, config.Feed{Name: fmt.Sprintf("f%d", i), URL: u})
	}
	var cfg config.Config
	cfg.PositionConfig.Backend = "filesystem"
	cfg.PositionConfig.Filesystem.Path = path
	cfg.Categories = map[string]config.Category{"tech": {Feed: feeds}}
	return cfg, path
}

func TestRunNotifiesNewPostsOnce(t *testing.T) {
	now := time.Now()
	srv := rssServer(t, map[string]time.Time{
		"fresh": now.Add(-time.Hour),
		"stale": now.AddDate(0, 0, -40), // older than the 30 day default
	})
	cfg, _ := testConfig(t, srv.URL+"/feed.xml")

	var got []sent
	notify := func(_ *config.Category, category, title, link, _ string) {
		got = append(got, sent{category, title, link})
	}

	run(cfg, notify)
	want := []sent{{"tech", "fresh", "https://blog.example/fresh"}}
	if len(got) != 1 || got[0] != want[0] {
		t.Fatalf("first run sent %+v, want %+v", got, want)
	}

	got = nil
	run(cfg, notify)
	if len(got) != 0 {
		t.Fatalf("second run re-sent %+v", got)
	}
}

func TestRunSkipsBrokenFeedAndContinues(t *testing.T) {
	srv := rssServer(t, map[string]time.Time{"fresh": time.Now()})
	cfg, _ := testConfig(t, srv.URL+"/missing.xml", srv.URL+"/feed.xml")

	var got []sent
	run(cfg, func(_ *config.Category, category, title, link, _ string) {
		got = append(got, sent{category, title, link})
	})
	if len(got) != 1 || got[0].title != "fresh" {
		t.Fatalf("sent %+v, want only the working feed's post", got)
	}
}

func TestRunRemovedPostsNotifyAgainOnlyWhileFeedIsConfigured(t *testing.T) {
	srv := rssServer(t, map[string]time.Time{"fresh": time.Now()})
	cfg, _ := testConfig(t, srv.URL+"/feed.xml")
	var n int
	notify := func(*config.Category, string, string, string, string) { n++ }

	run(cfg, notify) // stores the post, notifies once
	cfg.Housekeeping.RemovePosts = []config.RemovePosts{{Name: "blog", LinkPrefix: "https://blog.example/"}}

	run(cfg, notify) // rule removes it, feed still configured, so it comes back
	if n != 2 {
		t.Fatalf("notifications = %d, want 2", n)
	}

	cfg.Categories = map[string]config.Category{"tech": {}} // feed removed from config
	run(cfg, notify)
	if n != 2 {
		t.Fatalf("notifications = %d after feed removal, want 2", n)
	}
}

func TestRunWithRedisBackend(t *testing.T) {
	mr := miniredis.RunT(t)
	srv := rssServer(t, map[string]time.Time{
		"fresh": time.Now(),
		"stale": time.Now().AddDate(0, 0, -40),
	})
	cfg, _ := testConfig(t, srv.URL+"/feed.xml")
	cfg.PositionConfig.Backend = "redis"
	cfg.PositionConfig.Redis = config.Redis{Host: mr.Host(), Port: mr.Port()}

	var n int
	notify := func(*config.Category, string, string, string, string) { n++ }

	run(cfg, notify)
	run(cfg, notify)
	if n != 1 {
		t.Fatalf("notifications = %d, want 1 (stale skipped, repeat deduped)", n)
	}
}
