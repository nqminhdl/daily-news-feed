package config

import (
	"os"

	"daily-news-feed/pkg/util"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Categories     map[string]Category `yaml:"categories"`
	FeedConfig     FeedConfig          `yaml:"feedConfig"`
	Housekeeping   Housekeeping        `yaml:"housekeeping"`
	PositionConfig PositionConfig      `yaml:"positionConfig"`
}

// PositionConfig selects where already-sent posts are remembered.
type PositionConfig struct {
	Backend    string `yaml:"backend"` // filesystem, sqlite or redis
	Filesystem struct {
		Path string `yaml:"path"`
	} `yaml:"filesystem"`
	Sqlite struct {
		Path     string `yaml:"path"`
		Database string `yaml:"database"`
	} `yaml:"sqlite"`
	Redis Redis `yaml:"redis"`
}

// Redis connection settings. Host defaults to localhost and Port to 6379.
type Redis struct {
	Host     string `yaml:"host"`
	Port     string `yaml:"port"`
	Username string `yaml:"username"`
	Password string `yaml:"password"`
	Database int    `yaml:"database"` // Redis DB number, default 0
}

// Addr returns host:port with defaults applied.
func (r Redis) Addr() string {
	host, port := r.Host, r.Port
	if host == "" {
		host = "localhost"
	}
	if port == "" {
		port = "6379"
	}
	return host + ":" + port
}

// Housekeeping holds one-off cleanup rules applied to stored positions on every run.
type Housekeeping struct {
	RemovePosts []RemovePosts `yaml:"removePosts"`
}

// RemovePosts deletes every stored position whose link starts with LinkPrefix.
type RemovePosts struct {
	Name       string `yaml:"name"` // label for logs only
	LinkPrefix string `yaml:"linkPrefix"`
}

type FeedConfig struct {
	MaxAgeInDays int `yaml:"maxAgeInDays"` // Maximum age of feed items to fetch in days, defaults to 30 if not specified
}

type Category struct {
	Telegram struct {
		Enabled  bool   `yaml:"enabled"`
		ChatID   string `yaml:"chatId"`
		BotToken string `yaml:"botToken"`
	} `yaml:"telegram"`
	Prometheus struct {
		Enabled   bool   `yaml:"enabled"`
		Url       string `yaml:"url"`
		BasicAuth struct {
			Username string `yaml:"username"`
			Password string `yaml:"password"`
		} `yaml:"baicAuth"`
	} `yaml:"prometheus"`
	Slack struct {
		Enabled  bool   `yaml:"enabled"`
		Channel  string `yaml:"channel"` // channel ID (C0123456789) or name
		BotToken string `yaml:"botToken"`
	} `yaml:"slack"`
	Feed []Feed `yaml:"feeds"`
}

type Feed struct {
	Name string `yaml:"name"`
	URL  string `yaml:"url"`
}

func ReadConfig() Config {
	logger := util.Logger()
	data, err := os.ReadFile("config.yaml")
	if err != nil {
		logger.Fatalf("error reading YAML file: %v", err)
	}

	expandedYAML := os.ExpandEnv(string(data))

	// Step 3: Unmarshal YAML into struct
	var config Config
	err = yaml.Unmarshal([]byte(expandedYAML), &config)
	if err != nil {
		logger.Fatalf("Error unmarshalling YAML: %s\n", err)
	}

	return config
}
