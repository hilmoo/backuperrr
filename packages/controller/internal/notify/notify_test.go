package notify_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"backuperrr/controller/internal/notify"
)

func TestWebhookPostsEventJSON(t *testing.T) {
	t.Parallel()

	got := make(chan notify.Event, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var e notify.Event
		if err := json.NewDecoder(r.Body).Decode(&e); err != nil {
			t.Errorf("decode: %v", err)
		}
		got <- e
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	n := notify.New(notify.NewWebhook(srv.URL))
	want := notify.Event{
		Type:    notify.EventOpened,
		Agent:   new("dev"),
		Kind:    "run_failed",
		Message: "boom",
		URL:     nil,
		At:      time.Unix(1, 0).UTC(),
	}
	if err := n.Send(t.Context(), want); err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if e := <-got; e.Type != want.Type || e.Agent == nil || *e.Agent != "dev" || e.Message != want.Message ||
		!e.At.Equal(want.At) {
		t.Errorf("webhook got %+v, want %+v", e, want)
	}
}

func TestWebhookFailsOnServerError(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer srv.Close()

	if err := notify.New(notify.NewWebhook(srv.URL)).
		Send(t.Context(), notify.Event{Type: notify.EventTest, Agent: nil, Kind: "test", Message: "", URL: nil, At: time.Time{}}); err == nil {
		t.Error("Send() succeeded on a 502")
	}
}
