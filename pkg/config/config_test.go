package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadConfig(t *testing.T) {
	dir := t.TempDir()
	yml := `
positionConfig:
  backend: sqlite
  sqlite:
    path: p.db
feedConfig:
  maxAgeInDays: 7
housekeeping:
  removePosts:
    - name: Slack
      linkPrefix: https://slack.engineering/
categories:
  tech:
    slack:
      enabled: true
      channel: ${TEST_SLACK_CHANNEL}
      botToken: ${TEST_SLACK_TOKEN}
    feeds:
      - name: K8s
        url: https://kubernetes.io/feed.xml
`
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(yml), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	t.Setenv("TEST_SLACK_CHANNEL", "C123")
	t.Setenv("TEST_SLACK_TOKEN", "xoxb-secret")

	cfg := ReadConfig()

	if cfg.PositionConfig.Backend != "sqlite" || cfg.PositionConfig.Sqlite.Path != "p.db" {
		t.Errorf("position config = %+v", cfg.PositionConfig)
	}
	if cfg.FeedConfig.MaxAgeInDays != 7 {
		t.Errorf("maxAgeInDays = %d", cfg.FeedConfig.MaxAgeInDays)
	}
	if len(cfg.Housekeeping.RemovePosts) != 1 || cfg.Housekeeping.RemovePosts[0].LinkPrefix != "https://slack.engineering/" {
		t.Errorf("housekeeping = %+v", cfg.Housekeeping)
	}
	tech := cfg.Categories["tech"]
	if !tech.Slack.Enabled || tech.Slack.Channel != "C123" || tech.Slack.BotToken != "xoxb-secret" {
		t.Errorf("slack = %+v", tech.Slack)
	}
	if len(tech.Feed) != 1 || tech.Feed[0].URL != "https://kubernetes.io/feed.xml" {
		t.Errorf("feeds = %+v", tech.Feed)
	}
}
