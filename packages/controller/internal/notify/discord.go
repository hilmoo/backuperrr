package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

const (
	discordTimeout = 15 * time.Second
	// Discord rejects embeds over these lengths.
	discordMaxTitle       = 256
	discordMaxDescription = 4096
)

const (
	colorOpened   = 0xE74C3C
	colorResolved = 0x2ECC71
	colorReminder = 0xF39C12
	colorTest     = 0x95A5A6
)

// Discord posts each event as an embed to a Discord webhook URL.
type Discord struct {
	URL    string
	Client *http.Client
}

func NewDiscord(url string) *Discord {
	return &Discord{URL: url, Client: &http.Client{Timeout: discordTimeout}}
}

func (d *Discord) Name() string { return "discord" }

type discordPayload struct {
	Embeds []discordEmbed `json:"embeds"`
}

type discordEmbed struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	URL         string `json:"url,omitempty"`
	Color       int    `json:"color"`
	Timestamp   string `json:"timestamp,omitempty"`
}

func (d *Discord) Send(ctx context.Context, e Event) error {
	body, err := json.Marshal(discordPayload{Embeds: []discordEmbed{d.embed(e)}})
	if err != nil {
		return fmt.Errorf("encode: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.URL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := d.Client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("discord answered %s", resp.Status)
	}
	return nil
}

func (d *Discord) embed(e Event) discordEmbed {
	emb := discordEmbed{
		Title:       truncate(e.subject(), discordMaxTitle),
		Description: truncate(e.Message, discordMaxDescription),
		URL:         "",
		Color:       e.color(),
		Timestamp:   "",
	}
	if e.URL != nil {
		emb.URL = *e.URL
	}
	if !e.At.IsZero() {
		emb.Timestamp = e.At.UTC().Format(time.RFC3339)
	}
	return emb
}

func (e Event) color() int {
	switch e.Type {
	case EventOpened:
		return colorOpened
	case EventResolved:
		return colorResolved
	case EventReminder:
		return colorReminder
	case EventTest:
		return colorTest
	}
	return colorTest
}

func truncate(s string, maxRunes int) string {
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	return string(r[:maxRunes-1]) + "…"
}
