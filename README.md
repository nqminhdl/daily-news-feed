# Daily News Feed

This is small application designed to keep me informed about the latest news and events for those interested domains.

Each run reads RSS/Atom feeds, sends every new post to your channels (Telegram, Slack, Grafana Cloud), and remembers what it already sent. It runs once and exits, so schedule it (cron, GitHub Actions every hour, etc.).

## What this small application can do

- Define news by category (e.g technology, daily news, view from experity)
- Define retention
  - [x] Global Retention (`feedConfig.maxAgeInDays`, default 30 days)
  - [ ] Category Retention
- Housekeeping: drop stored posts of a removed feed (`housekeeping.removePosts`)
- Support different backend
  - [x] File System
  - [x] Sqlite
  - [x] Redis
- Receiving channels
  - Telgram:
    - [x] Support hide secret Telegram bot token and Channel ID
    - [x] Support multiple channels
  - Grafana Cloud:
    - [x] Support receiver to remote write metrics to Prometheus
    - [x] Visualize to dashboard
  - [x] Slack App (bot token, `chat.postMessage`)

## Quick start

Requires Go 1.27+.

1. Create your config from the example. `config.yaml` is git-ignored, so secrets and your feed list stay local.

   ```bash
   cp examples/config.example.yaml config.yaml
   ```

2. Edit `config.yaml`: pick a backend, add categories, feeds, and channels. Secrets use `${VAR}` and are read from environment variables.

3. Export the variables your config references, then run from the directory that holds `config.yaml`:

   ```bash
   export TELEGRAM_BOT_TOKEN=...
   export TELEGRAM_TECHNOLOGY_CHAT_ID=...
   go run .
   ```

   Or build a binary (see [Build binary](#build-binary)):

   ```bash
   make build app=daily-news-feed
   ./daily-news-feed
   ```

The first run sends every post inside the retention window, so expect a burst of messages. Later runs send only new posts.

## How it behaves

- **Dedup:** a post is identified by its link. The backend (`position.yaml` or sqlite file) stores sent posts, so keep that file between runs. With GitHub Actions, persist it through cache or artifact, otherwise every run re-sends everything.
- **Retention:** posts older than `feedConfig.maxAgeInDays` are ignored on fetch and pruned from the backend at the start of each run.
- **Remove a feed's posts:** delete the feed from `categories`, and add a rule so its stored posts are cleaned up. Without the first step the posts come back and notify again.

  ```yaml
  housekeeping:
    removePosts:
      - name: Slack Engineering Blog
        linkPrefix: https://slack.engineering/
  ```

  Delete the rule after one run.
- **Failures:** a feed that fails to load is logged and skipped. The other feeds still run.

## Deletion support

Housekeeping (retention and `removePosts`) only cleans the backend, which is the app's own record of sent posts. It never recalls anything already delivered.

| Where | Deletes old or removed posts? | Notes |
| --- | --- | --- |
| Backend: File System | Yes | Rewrites `position.yaml` without the removed posts. |
| Backend: Sqlite | Yes | Deletes the matching rows. |
| Backend: Redis | Yes | Removes the matching members from one sorted set (`daily-news-feed:positions`). |
| Telegram | No | Sent messages stay in the chat. Delete them in Telegram. |
| Slack | No | Sent messages stay in the channel. Delete them in Slack. |
| Grafana Cloud (Prometheus) | No | The app only remote writes. It does not call any delete API. Old series age out with your stack's retention. To hide a removed feed, filter by `url` in the dashboard. |

Deleting from the backend is safe on its own. If the feed is still in `categories`, its posts return and notify again on the next run.

## Get started

- [Example config](examples/config.example.yaml)
- [How to configure](docs/how-to-configure.md)
- [How to create Telegram group and grant access to bot](docs/telegram.md)
- [How to push metrics to Grafana Cloud](docs/grafana-cloud.md)

## Build binary

```bash
make build app=<app_name> [os=<os>] [arch=<arch>]
```

| Option | Default | Example |
| --- | --- | --- |
| `app` | `daily-news-feed` | `app=feed` |
| `os` | the OS of your computer | `os=linux`, `os=darwin`, `os=windows` |
| `arch` | the CPU of your computer | `arch=amd64`, `arch=arm64` |

- With neither `os` nor `arch`, the output is `<app_name>`.
- With either one, the output is `<app_name>-<os>-<arch>`, for example `make build os=linux arch=amd64` gives `daily-news-feed-linux-amd64`. Setting only `os` keeps your computer's CPU.
- `make build-all` builds `darwin-arm64` and `linux-amd64`.
- A build for another OS has no cgo, so use the filesystem or redis backend with it. Sqlite needs cgo.
