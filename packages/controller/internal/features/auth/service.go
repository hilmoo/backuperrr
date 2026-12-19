package auth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"time"
)

const (
	sessionDuration  = 7 * 24 * time.Hour
	randomTokenBytes = 32
)

type Service interface {
	Login(ctx context.Context, in LoginInput) (Result, error)
	Logout(ctx context.Context, token string) error
	Me(ctx context.Context, token string) (Session, error)
	ValidateSession(ctx context.Context, token string) error
}

type service struct {
	repo          Repository
	secret        string
	adminPassword string
	now           func() time.Time
	throttle      *loginThrottle
}

func NewService(repo Repository, secret, adminPassword string) Service {
	return newService(repo, secret, adminPassword, time.Now)
}

func newService(repo Repository, secret, adminPassword string, now func() time.Time) *service {
	return &service{
		repo: repo, secret: secret, adminPassword: adminPassword, now: now, throttle: newLoginThrottle(now),
	}
}

// Login returns ErrTooManyAttempts, without checking the password, while failed logins are throttled.
func (s *service) Login(ctx context.Context, in LoginInput) (Result, error) {
	if !s.throttle.allowed() {
		return Result{}, ErrTooManyAttempts
	}
	if !s.passwordMatches(in.Password) {
		s.throttle.failed()
		return Result{}, ErrInvalidCredentials
	}
	token, err := newSessionToken()
	if err != nil {
		return Result{}, err
	}
	now := s.now()
	sess, err := s.repo.CreateSession(ctx, newSession{
		TokenHash: s.hashToken(token),
		ExpiresAt: now.Add(sessionDuration),
		CreatedAt: now,
		Meta:      in.Meta,
	})
	if err != nil {
		return Result{}, err
	}
	return Result{Session: sess, Token: token}, nil
}

func (s *service) Logout(ctx context.Context, token string) error {
	return s.repo.DeleteSessionByTokenHash(ctx, s.hashToken(token))
}

func (s *service) Me(ctx context.Context, token string) (Session, error) {
	return s.repo.FindSession(ctx, s.hashToken(token), s.now())
}

func (s *service) ValidateSession(ctx context.Context, token string) error {
	_, err := s.Me(ctx, token)
	return err
}

// passwordMatches compares HMACs so the comparison is constant-time regardless of length.
func (s *service) passwordMatches(password string) bool {
	return s.adminPassword != "" &&
		subtle.ConstantTimeCompare([]byte(s.hashToken(password)), []byte(s.hashToken(s.adminPassword))) == 1
}

func (s *service) hashToken(token string) string {
	mac := hmac.New(sha256.New, []byte(s.secret))
	mac.Write([]byte(token))
	return base64.URLEncoding.EncodeToString(mac.Sum(nil))
}

func newSessionToken() (string, error) {
	b := make([]byte, randomTokenBytes)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("auth: generate session token: %w", err)
	}
	return base64.URLEncoding.EncodeToString(b), nil
}
