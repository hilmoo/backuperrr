package notify

import (
	"context"
	"fmt"
	"net"
	"net/smtp"
	"strconv"
	"strings"
	"time"
)

// SMTP sends each event as a plain-text mail. net/smtp upgrades to STARTTLS when the server
// offers it and refuses PLAIN auth over an unencrypted connection to a remote host.
type SMTP struct {
	Host     string
	Port     int
	Username string
	Password string
	From     string
	To       []string
}

func (s *SMTP) Name() string { return "smtp" }

func (s *SMTP) Send(_ context.Context, e Event) error {
	var auth smtp.Auth
	if s.Username != "" {
		auth = smtp.PlainAuth("", s.Username, s.Password, s.Host)
	}
	addr := net.JoinHostPort(s.Host, strconv.Itoa(s.Port))
	if err := smtp.SendMail(addr, auth, s.From, s.To, s.message(e)); err != nil {
		return fmt.Errorf("send mail: %w", err)
	}
	return nil
}

func (s *SMTP) message(e Event) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "From: %s\r\n", s.From)
	fmt.Fprintf(&b, "To: %s\r\n", strings.Join(s.To, ", "))
	fmt.Fprintf(&b, "Subject: %s\r\n", e.subject())
	fmt.Fprintf(&b, "Date: %s\r\n", e.At.Format(time.RFC1123Z))
	b.WriteString("Content-Type: text/plain; charset=utf-8\r\n\r\n")
	b.WriteString(e.Message)
	b.WriteString("\r\n")
	if e.URL != "" {
		fmt.Fprintf(&b, "\r\n%s\r\n", e.URL)
	}
	return []byte(b.String())
}
