package auth

import "time"

type Session struct {
	ExpiresAt time.Time
	CreatedAt time.Time
}

type SessionMeta struct {
	IPAddress *string
	UserAgent *string
}

type LoginInput struct {
	Password string
	Meta     SessionMeta
}

type Result struct {
	Session Session
	Token   string
}

type newSession struct {
	TokenHash string
	ExpiresAt time.Time
	CreatedAt time.Time
	Meta      SessionMeta
}
