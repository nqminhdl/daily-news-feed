package handler

import (
	"path/filepath"
	"strconv"
	"testing"
	"time"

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
	housekeep("filesystem", path, "", now.AddDate(0, 0, -30), hk)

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
