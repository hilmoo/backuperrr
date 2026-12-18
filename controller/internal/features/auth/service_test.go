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
