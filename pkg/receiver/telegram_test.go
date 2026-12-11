package receiver

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestSendTelegramMessage(t *testing.T) {
	old := telegramDelay
	telegramDelay = 0
	t.Cleanup(func() { telegramDelay = old })

	var gotPath, gotChat, gotText string
	var calls int
	status := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		gotPath = r.URL.Path
		gotChat = r.URL.Query().Get("chat_id")
		gotText = r.URL.Query().Get("text")
		w.WriteHeader(status)
	}))
	defer srv.Close()
	t.Setenv("TELEGRAM_BASE_URL", srv.URL+"/bot")

	start := time.Now()
	if err := sendTelegramMessage("TOKEN", "-100123", "https://x.example/p"); err != nil {
		t.Fatalf("unexpected err %v", err)
	}
	if time.Since(start) > time.Second {
		t.Error("delay override not honored")
	}
	if gotPath != "/botTOKEN/sendMessage" || gotChat != "-100123" || gotText != "https://x.example/p" {
		t.Errorf("path=%q chat=%q text=%q", gotPath, gotChat, gotText)
	}

	status = http.StatusTooManyRequests
	if err := sendTelegramMessage("TOKEN", "-100123", "u"); err == nil {
		t.Error("want error on non-200")
	}

	calls = 0
	for _, c := range [][2]string{{"", "-100123"}, {"TOKEN", ""}} {
		if err := sendTelegramMessage(c[0], c[1], "u"); err != nil {
			t.Errorf("unexpected err %v", err)
		}
	}
	if calls != 0 {
		t.Errorf("made %d requests without credentials, want 0", calls)
	}
}
