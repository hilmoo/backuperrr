// Package report sends the worker's findings to the controller and pings the deadman's switch.
// Both are best effort: the worker keeps working while the controller is down.
package report

import (
	"context"
	"fmt"
	"net/http"
	"time"

	modelsv1 "proto/models/v1"
	workerv1 "proto/services/worker/v1"
	"proto/services/worker/v1/workerv1connect"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"google.golang.org/protobuf/types/known/timestamppb"

	"backuperrr/pkg/httpx"
	"backuperrr/worker/internal/retention"
)

type AlertKind = modelsv1.DbSchemaAlertKind

const (
	AlertRepoStale            = modelsv1.DbSchemaAlertKind_DB_SCHEMA_ALERT_KIND_REPO_STALE
	AlertSnapshotDateMismatch = modelsv1.DbSchemaAlertKind_DB_SCHEMA_ALERT_KIND_SNAPSHOT_DATE_MISMATCH
	AlertPruneFailed          = modelsv1.DbSchemaAlertKind_DB_SCHEMA_ALERT_KIND_PRUNE_FAILED
	AlertCheckFailed          = modelsv1.DbSchemaAlertKind_DB_SCHEMA_ALERT_KIND_CHECK_FAILED
	AlertCopyFailed           = modelsv1.DbSchemaAlertKind_DB_SCHEMA_ALERT_KIND_COPY_FAILED
)

type Alert struct {
	App     string
	Kind    AlertKind
	Message string
}

const pingTimeout = 10 * time.Second

type Reporter struct {
	client         workerv1connect.WorkerServiceClient
	healthcheckURL string
	http           *http.Client
}

// New returns a reporter. With an empty controllerURL, reports are dropped.
func New(controllerURL, token, healthcheckURL string) *Reporter {
	r := &Reporter{client: nil, healthcheckURL: healthcheckURL, http: &http.Client{Timeout: pingTimeout}}
	if controllerURL != "" {
		transport := connecthttp.NewTransport(httpx.NewBearerClient(token), controllerURL)
		r.client = workerv1connect.NewWorkerServiceClient(connect.NewClient(transport))
	}
	return r
}

func (r *Reporter) Send(
	ctx context.Context,
	snapshots map[string][]retention.Snapshot,
	alerts []Alert,
) error {
	if r.client == nil || (len(snapshots) == 0 && len(alerts) == 0) {
		return nil
	}
	req := &workerv1.WorkerReportRequest{
		Snapshots: make([]*workerv1.WorkerReportRequest_ReportModelSnapshot, 0, len(snapshots)),
		Alerts:    make([]*workerv1.WorkerReportRequest_ReportModelAlert, 0, len(alerts)),
	}
	for app, snaps := range snapshots {
		for _, s := range snaps {
			req.Snapshots = append(req.Snapshots, &workerv1.WorkerReportRequest_ReportModelSnapshot{
				App:         app,
				SnapshotId:  s.ID,
				TakenAt:     timestamppb.New(s.TakenAt),
				FirstSeenAt: timestamppb.New(s.FirstSeenAt),
			})
		}
	}
	for _, a := range alerts {
		alert := &workerv1.WorkerReportRequest_ReportModelAlert{Kind: a.Kind, Message: a.Message}
		if a.App != "" {
			alert.App = &a.App
		}
		req.Alerts = append(req.Alerts, alert)
	}
	if _, err := r.client.WorkerReport(ctx, req); err != nil {
		return fmt.Errorf("report: %w", err)
	}
	return nil
}

// Ping tells the external deadman's switch the worker is alive.
func (r *Reporter) Ping(ctx context.Context) error {
	if r.healthcheckURL == "" {
		return nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, r.healthcheckURL, nil)
	if err != nil {
		return err
	}
	resp, err := r.http.Do(req)
	if err != nil {
		return fmt.Errorf("healthcheck ping: %w", err)
	}
	return resp.Body.Close()
}
