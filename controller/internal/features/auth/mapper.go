package auth

import (
	modelsv1 "proto/models/v1"

	"google.golang.org/protobuf/types/known/timestamppb"
)

func toProtoSession(s Session) *modelsv1.AuthModelSession {
	return &modelsv1.AuthModelSession{
		ExpiresAt: timestamppb.New(s.ExpiresAt),
		CreatedAt: timestamppb.New(s.CreatedAt),
	}
}
