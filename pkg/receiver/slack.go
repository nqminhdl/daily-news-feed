package receiver

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"daily-news-feed/pkg/util"
)

const slackPostMessageURL = "https://slack.com/api/chat.postMessage"

// sendSlackMessage posts to a channel through a Slack app bot token (needs the chat:write scope).
func sendSlackMessage(botToken string, channel string, title string, url string) error {
	logger := util.Logger()
	if botToken == "" || channel == "" {
		logger.Error("Slack bot token or channel is not set")
		return nil
	}

	payload := map[string]string{
		"channel": channel,
		"text":    fmt.Sprintf("%s\n%s", title, url),
	}

	jsonStr, err := json.Marshal(payload)
	if err != nil {
		logger.Errorf("Failed to marshal payload: %v", err)
		return err
	}

	req, err := http.NewRequest(http.MethodPost, slackPostMessageURL, bytes.NewBuffer(jsonStr))
	if err != nil {
		logger.Errorf("Failed to create request: %v", err)
		return err
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	req.Header.Set("Authorization", "Bearer "+botToken)

	client := http.Client{
		Timeout: 5 * time.Second,
	}

	res, err := client.Do(req)
	if err != nil {
		logger.Errorf("Failed to send request: %v", err)
		return err
	}
	defer res.Body.Close()

	body, _ := io.ReadAll(res.Body)
	if res.StatusCode != http.StatusOK {
		logger.Errorf("Unexpected status code %d: %s", res.StatusCode, body)
		return fmt.Errorf("slack returned status %d", res.StatusCode)
	}

	// Slack answers 200 even on failure; the verdict is in the body.
	var result struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		logger.Errorf("Failed to parse Slack response: %v", err)
		return err
	}
	if !result.OK {
		logger.Errorf("Slack API error: %s", result.Error)
		return fmt.Errorf("slack api error: %s", result.Error)
	}

	logger.Debugf("Message sent to Slack successfully: %s", title)
	return nil
}
