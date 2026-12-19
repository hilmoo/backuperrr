package notify_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"backuperrr/controller/internal/notify"
)

type embedBody struct {
	Embeds []struct {
		Title       string `json:"title"`
		Description string `json:"description"`
		Color       int    `json:"color"`
		Timestamp   string `json:"timestamp"`
	} `json:"embeds"`
}

func TestDiscordPostsEmbed(t *testing.T) {
	t.Parallel()

	got := make(chan embedBody, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var b embedBody
		if err := json.NewDecoder(r.Body).Decode(&b); err != nil {
			t.Errorf("decode: %v", err)
		}
		got <- b
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	e := notify.Event{
		Type:    notify.EventOpened,
		Agent:   new("dev"),
		Kind:    "run_failed",
		Message: "boom",
		URL:     nil,
		At:      time.Unix(1, 0).UTC(),
	}
	if err := notify.New(notify.NewDiscord(srv.URL)).Send(t.Context(), e); err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	b := <-got
	if len(b.Embeds) != 1 {
		t.Fatalf("embeds = %d, want 1", len(b.Embeds))
	}
	emb := b.Embeds[0]
	if emb.Title != "[backup] opened: run_failed on dev" || emb.Description != "boom" ||
		emb.Timestamp != "1970-01-01T00:00:01Z" {
		t.Errorf("embed = %+v", emb)
	}
}

func TestDiscordTruncatesLongMessage(t *testing.T) {
	t.Parallel()

	got := make(chan embedBody, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var b embedBody
		_ = json.NewDecoder(r.Body).Decode(&b)
		got <- b
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	e := notify.Event{
		Type:    notify.EventTest,
		Agent:   nil,
		Kind:    "test",
		Message: strings.Repeat("x", 5000),
		URL:     nil,
		At:      time.Time{},
	}
	if err := notify.New(notify.NewDiscord(srv.URL)).Send(t.Context(), e); err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if n := len([]rune((<-got).Embeds[0].Description)); n != 4096 {
		t.Errorf("description length = %d, want 4096", n)
	}
}

func TestDiscordFailsOnServerError(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer srv.Close()

	if err := notify.New(notify.NewDiscord(srv.URL)).
		Send(t.Context(), notify.Event{Type: notify.EventTest, Agent: nil, Kind: "test", Message: "", URL: nil, At: time.Time{}}); err == nil {
		t.Error("Send() succeeded on a 502")
	}
}

func TestDiscordErrorsHideTheWebhookURL(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.NotFoundHandler())
	addr := srv.URL
	srv.Close()

	for _, webhook := range []string{
		addr + "/api/webhooks/1234/SECRET-TOKEN",
		"http://[::1/api/webhooks/1234/SECRET-TOKEN",
	} {
		err := notify.NewDiscord(webhook).Send(t.Context(), notify.Event{
			Type: notify.EventTest, Agent: nil, Kind: "test", Message: "hello", URL: nil, At: time.Now(),
		})
		if err == nil {
			t.Fatalf("Send(%s) succeeded", webhook)
		}
		if strings.Contains(err.Error(), "/api/webhooks/") || strings.Contains(err.Error(), "SECRET-TOKEN") {
			t.Errorf("Send() error %q shows the webhook URL", err)
		}
	}
}
