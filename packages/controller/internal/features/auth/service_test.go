package auth //nolint:testpackage // exercises unexported service internals

import (
	"context"
	"errors"
	"testing"
	"time"
)

type fakeRepo struct {
	sessions map[string]Session
}

func (f *fakeRepo) CreateSession(_ context.Context, s newSession) (Session, error) {
	sess := Session{ExpiresAt: s.ExpiresAt, CreatedAt: s.CreatedAt}
	f.sessions[s.TokenHash] = sess
	return sess, nil
}

func (f *fakeRepo) FindSession(_ context.Context, tokenHash string, now time.Time) (Session, error) {
	s, ok := f.sessions[tokenHash]
	if !ok || !s.ExpiresAt.After(now) {
		return Session{}, ErrSessionNotFound
	}
	return s, nil
}

func (f *fakeRepo) DeleteSessionByTokenHash(_ context.Context, tokenHash string) error {
	delete(f.sessions, tokenHash)
	return nil
}

func TestServiceLoginLogout(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc := NewService(&fakeRepo{sessions: map[string]Session{}}, "secret", "hunter2")

	if _, err := svc.Login(
		ctx,
		LoginInput{Password: "nope", Meta: SessionMeta{IPAddress: nil, UserAgent: nil}},
	); !errors.Is(
		err,
		ErrInvalidCredentials,
	) {
		t.Fatalf("Login(wrong) error = %v, want ErrInvalidCredentials", err)
	}

	res, err := svc.Login(ctx, LoginInput{Password: "hunter2", Meta: SessionMeta{IPAddress: nil, UserAgent: nil}})
	if err != nil {
		t.Fatalf("Login() error = %v", err)
	}
	if err = svc.ValidateSession(ctx, res.Token); err != nil {
		t.Fatalf("ValidateSession(new token) error = %v", err)
	}
	if err = svc.Logout(ctx, res.Token); err != nil {
		t.Fatalf("Logout() error = %v", err)
	}
	if err = svc.ValidateSession(ctx, res.Token); !errors.Is(err, ErrSessionNotFound) {
		t.Errorf("ValidateSession(after logout) error = %v, want ErrSessionNotFound", err)
	}
}

func TestServiceRejectsEmptyAdminPassword(t *testing.T) {
	t.Parallel()
	svc := NewService(&fakeRepo{sessions: map[string]Session{}}, "secret", "")
	if _, err := svc.Login(
		context.Background(),
		LoginInput{Password: "", Meta: SessionMeta{IPAddress: nil, UserAgent: nil}},
	); !errors.Is(
		err,
		ErrInvalidCredentials,
	) {
		t.Errorf("Login() with unset ADMIN_PASSWORD error = %v, want ErrInvalidCredentials", err)
	}
}

func TestToAppErrorHidesInternals(t *testing.T) {
	t.Parallel()
	if errH := toAppError(errors.New("sqlite: disk I/O error")); errH.Reason != "internal error" {
		t.Errorf("reason = %q, want generic message", errH.Reason)
	}
}

func TestFailedLoginsAreThrottledGlobally(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	svc := newService(&fakeRepo{sessions: map[string]Session{}}, "secret", "hunter2", func() time.Time { return now })
	login := func(pw string) error {
		_, err := svc.Login(ctx, LoginInput{Password: pw, Meta: SessionMeta{IPAddress: nil, UserAgent: nil}})
		return err
	}

	for i := range failedLoginBurst {
		if err := login("nope"); !errors.Is(err, ErrInvalidCredentials) {
			t.Fatalf("failure %d = %v, want ErrInvalidCredentials", i, err)
		}
	}
	if err := login("hunter2"); !errors.Is(err, ErrTooManyAttempts) {
		t.Fatalf("right password after %d failures = %v, want ErrTooManyAttempts", failedLoginBurst, err)
	}

	now = now.Add(failedLoginRefill)
	if err := login("hunter2"); err != nil {
		t.Fatalf("login %s later = %v, want it allowed", failedLoginRefill, err)
	}
	if err := login("nope"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("one failure after the refill = %v, want ErrInvalidCredentials", err)
	}
	if err := login("hunter2"); !errors.Is(err, ErrTooManyAttempts) {
		t.Fatalf("after spending the refilled token = %v, want ErrTooManyAttempts", err)
	}
}

func TestSuccessfulLoginsAreNotThrottled(t *testing.T) {
	t.Parallel()
	svc := NewService(&fakeRepo{sessions: map[string]Session{}}, "secret", "hunter2")
	for i := range 3 * failedLoginBurst {
		if _, err := svc.Login(context.Background(), LoginInput{
			Password: "hunter2", Meta: SessionMeta{IPAddress: nil, UserAgent: nil},
		}); err != nil {
			t.Fatalf("login %d = %v", i, err)
		}
	}
}
