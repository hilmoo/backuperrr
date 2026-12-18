package snapshot

import (
	modelsv1 "proto/models/v1"

	"google.golang.org/protobuf/types/known/timestamppb"
)

func toProtoSnapshot(s Snapshot) *modelsv1.SnapshotModelBase {
	return &modelsv1.SnapshotModelBase{
		Id:          s.ID,
		AgentId:     s.AgentID,
		SnapshotId:  s.SnapshotID,
		TakenAt:     timestamppb.New(s.TakenAt),
		FirstSeenAt: timestamppb.New(s.FirstSeenAt),
		CreatedAt:   timestamppb.New(s.CreatedAt),
		Paths:       s.Paths,
		Tags:        s.Tags,
	}
}
