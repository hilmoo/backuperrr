package app

import (
	"time"

	modelsv1 "proto/models/v1"

	"google.golang.org/protobuf/types/known/timestamppb"

	"backuperrr/controller/internal/x/timex"
)

func toProtoApp(a App) *modelsv1.AppModelBase {
	version := int32(a.Policy.Version)             //nolint:gosec // policy versions stay far below 2^31
	maxAge := int32(a.Policy.MaxAge / time.Second) //nolint:gosec // stored from an int32 request field
	return &modelsv1.AppModelBase{
		Id:           a.ID,
		Name:         a.Name,
		AgentVersion: a.AgentVersion,
		LastSyncAt:   timex.ProtoPtr(a.LastSyncAt),
		CreatedAt:    timestamppb.New(a.CreatedAt),
		Policy: &modelsv1.AppModelPolicy{
			Version:       &version,
			Schedule:      a.Policy.Schedule,
			MaxAgeSeconds: &maxAge,
		},
	}
}
