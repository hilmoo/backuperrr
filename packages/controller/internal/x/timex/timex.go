// Package timex converts between [time.Time] and the unix-second integers SQLite stores for
// Drizzle `integer({ mode: "timestamp" })` columns.
package timex

import (
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"
)

func FromUnix(sec int64) time.Time { return time.Unix(sec, 0).UTC() }

func FromUnixPtr(sec *int64) *time.Time {
	if sec == nil {
		return nil
	}
	t := FromUnix(*sec)
	return &t
}

func ToUnixPtr(t *time.Time) *int64 {
	if t == nil {
		return nil
	}
	sec := t.Unix()
	return &sec
}

func ProtoPtr(t *time.Time) *timestamppb.Timestamp {
	if t == nil {
		return nil
	}
	return timestamppb.New(*t)
}
