// Package httpx holds HTTP client helpers shared by the agent, worker and backupctl.
package httpx

import (
	"net/http"
	"time"
)

const defaultTimeout = 30 * time.Second

type bearerTransport struct {
	token string
	next  http.RoundTripper
}

func (t bearerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	req.Header.Set("Authorization", "Bearer "+t.token)
	return t.next.RoundTrip(req)
}

// NewBearerClient returns an HTTP client that sends token as a bearer on every request.
func NewBearerClient(token string) *http.Client {
	return &http.Client{
		Transport: bearerTransport{token: token, next: http.DefaultTransport},
		Timeout:   defaultTimeout,
	}
}
