package auth

import (
	"sync"
	"time"
)

const (
	failedLoginBurst  = 10
	failedLoginRefill = 6 * time.Second
)

// loginThrottle is a token bucket for failed logins: each failure takes a token, and one comes
// back every failedLoginRefill, up to failedLoginBurst.
type loginThrottle struct {
	mu     sync.Mutex
	now    func() time.Time
	tokens float64
	last   time.Time
}

func newLoginThrottle(now func() time.Time) *loginThrottle {
	return &loginThrottle{mu: sync.Mutex{}, now: now, tokens: failedLoginBurst, last: now()}
}

func (l *loginThrottle) allowed() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.refill()
	return l.tokens >= 1
}

func (l *loginThrottle) failed() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.refill()
	l.tokens = max(l.tokens-1, 0)
}

func (l *loginThrottle) refill() {
	now := l.now()
	l.tokens = min(failedLoginBurst, l.tokens+float64(now.Sub(l.last))/float64(failedLoginRefill))
	l.last = now
}
