package receiver

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func newSlackServer(t *testing.T, status int, body string, got *map[string]string, auth *string, calls *int) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*calls++
		*auth = r.Header.Get("Authorization")
		_ = json.NewDecoder(r.Body).Decode(got)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	old := slackPostMessageURL
	slackPostMessageURL = srv.URL
	t.Cleanup(func() {
		slackPostMessageURL = old
		srv.Close()
	})
}

func TestSendSlackMessage(t *testing.T) {
	tests := []struct {
		name    string
		status  int
		body    string
		wantErr bool
	}{
		{"ok", 200, `{"ok":true}`, false},
		{"api error in 200 body", 200, `{"ok":false,"error":"not_in_channel"}`, true},
		{"http error", 500, `oops`, true},
		{"garbage body", 200, `not json`, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var got map[string]string
			var auth string
			var calls int
			newSlackServer(t, tc.status, tc.body, &got, &auth, &calls)

			err := sendSlackMessage("xoxb-token", "C123", "Title", "https://x.example/p")
			if (err != nil) != tc.wantErr {
				t.Fatalf("err=%v wantErr=%v", err, tc.wantErr)
			}
			if auth != "Bearer xoxb-token" {
				t.Errorf("auth header = %q", auth)
			}
			if got["channel"] != "C123" || got["text"] != "Title\nhttps://x.example/p" {
				t.Errorf("payload = %v", got)
			}
		})
	}
}

func TestSendSlackMessageSkipsWithoutCredentials(t *testing.T) {
	var got map[string]string
	var auth string
	var calls int
	newSlackServer(t, 200, `{"ok":true}`, &got, &auth, &calls)

	for _, c := range [][2]string{{"", "C123"}, {"xoxb-token", ""}} {
		if err := sendSlackMessage(c[0], c[1], "t", "u"); err != nil {
			t.Errorf("unexpected err %v", err)
		}
	}
	if calls != 0 {
		t.Errorf("made %d requests, want 0", calls)
	}
}
