package worker

import (
	workerv1 "proto/services/worker/v1"

	"backuperrr/controller/internal/x/enumx"
)

const alertKindPrefix = "DB_SCHEMA_ALERT_KIND_"

func fromProtoReport(req *workerv1.WorkerReportRequest) ReportInput {
	in := ReportInput{
		Snapshots: make([]SnapshotReport, 0, len(req.GetSnapshots())),
		Alerts:    make([]AlertReport, 0, len(req.GetAlerts())),
	}
	for _, s := range req.GetSnapshots() {
		in.Snapshots = append(in.Snapshots, SnapshotReport{
			App:         s.GetApp(),
			SnapshotID:  s.GetSnapshotId(),
			TakenAt:     s.GetTakenAt().AsTime(),
			FirstSeenAt: s.GetFirstSeenAt().AsTime(),
		})
	}
	for _, a := range req.GetAlerts() {
		in.Alerts = append(in.Alerts, AlertReport{
			App:     a.GetApp(),
			Kind:    enumx.ToDB(a.GetKind().String(), alertKindPrefix),
			Message: a.GetMessage(),
		})
	}
	return in
}
