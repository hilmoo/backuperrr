// Package syncer runs the worker's WorkerSync loop: it reports what the worker did and found,
// and provisions the agents the controller says are waiting. It is best effort: the jobs keep
// working from the worker's own state while the controller is down.
package syncer

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	modelsv1 "proto/models/v1"
	workerv1 "proto/services/worker/v1"
	"proto/services/worker/v1/workerv1connect"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"google.golang.org/protobuf/types/known/timestamppb"

	"backuperrr/pkg/httpx"
	"backuperrr/worker/internal/board"
	"backuperrr/worker/internal/fleet"
	"backuperrr/worker/internal/provision"
	"backuperrr/worker/internal/retention"
	"backuperrr/worker/internal/store"
)

const (
	snapshotBatch        = 500
	provisionBackoffBase = time.Minute
	provisionBackoffCap  = time.Hour
	backoffFactor        = 2
)

type failure struct {
	agentID string
	message string
	next    time.Time
	wait    time.Duration
	sent    bool
}

type Syncer struct {
	Client      workerv1connect.WorkerServiceClient
	Store       *store.Store
	Provisioner *provision.Provisioner
	Board       *board.Board
	Fleet       *fleet.Fleet
	Logger      *slog.Logger
	Version     string
	Now         func() time.Time

	failures map[string]*failure
}

func NewClient(controllerURL, token string) workerv1connect.WorkerServiceClient {
	transport := connecthttp.NewTransport(httpx.NewBearerClient(token), controllerURL)
	return workerv1connect.NewWorkerServiceClient(connect.NewClient(transport))
}

// Run syncs every interval until ctx is done.
func (s *Syncer) Run(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		if err := s.Sync(ctx); err != nil && ctx.Err() == nil {
			s.Logger.WarnContext(ctx, "worker sync failed; will retry", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Sync reports once, provisions what the controller asks for, and reports again right away when
// provisioning produced credentials.
func (s *Syncer) Sync(ctx context.Context) error {
	res, err := s.exchange(ctx)
	if err != nil {
		return err
	}
	if s.provision(ctx, res.GetProvision()) {
		_, err = s.exchange(ctx)
	}
	return err
}

func (s *Syncer) exchange(ctx context.Context) (*modelsv1.WorkerSyncModelResponse, error) {
	repos, err := s.Store.Repos(ctx)
	if err != nil {
		return nil, err
	}
	snaps, err := s.Store.Unreported(ctx, snapshotBatch)
	if err != nil {
		return nil, err
	}
	alerts := s.Board.Pending()
	failures := s.unsentFailures()

	req := &workerv1.WorkerSyncRequest{
		Version:         s.Version,
		Provisioned:     provisioned(repos),
		ProvisionFailed: toProtoFailures(failures),
		Snapshots:       toProtoSnapshots(snaps),
		Alerts:          toProtoAlerts(alerts),
	}
	res, err := s.Client.WorkerSync(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("sync: %w", err)
	}
	for _, p := range req.GetProvisioned() {
		if err = s.Provisioner.MarkReported(ctx, nameOf(repos, p.GetAgentId())); err != nil {
			return nil, err
		}
	}
	if err = s.Store.MarkReported(ctx, snaps); err != nil {
		return nil, err
	}
	s.Board.Sent(alerts)
	for _, f := range failures {
		f.sent = true
	}
	s.Fleet.Update(fromProtoAgents(res.GetData().GetAgents()), fromProtoRetention(res.GetData().GetRetention()))
	return res.GetData(), nil
}

// provision works through the waiting agents, backing off per agent after a failure. It
// reports whether any agent got new sealed credentials.
func (s *Syncer) provision(ctx context.Context, reqs []*modelsv1.WorkerSyncModelProvisionRequest) bool {
	if s.failures == nil {
		s.failures = map[string]*failure{}
	}
	now := s.Now()
	sealed := false
	for _, r := range reqs {
		f := s.failures[r.GetAgentId()]
		if f != nil && now.Before(f.next) {
			continue
		}
		err := s.Provisioner.Provision(ctx, provision.Request{
			AgentID: r.GetAgentId(), Name: r.GetName(), PublicKey: r.GetPublicKey(),
			CredentialsVersion: r.GetCredentialsVersion(),
		})
		if err == nil {
			delete(s.failures, r.GetAgentId())
			sealed = true
			s.Logger.InfoContext(ctx, "provisioned agent", "agent", r.GetName(), "version", r.GetCredentialsVersion())
			continue
		}
		wait := provisionBackoffBase
		if f != nil {
			wait = min(f.wait*backoffFactor, provisionBackoffCap)
		}
		s.failures[r.GetAgentId()] = &failure{
			agentID: r.GetAgentId(), message: err.Error(), next: now.Add(wait), wait: wait, sent: false,
		}
		s.Logger.ErrorContext(ctx, "provisioning failed", "agent", r.GetName(), "retry_in", wait, "error", err)
	}
	return sealed
}

func (s *Syncer) unsentFailures() []*failure {
	var out []*failure
	for _, f := range s.failures {
		if !f.sent {
			out = append(out, f)
		}
	}
	return out
}

func provisioned(repos []store.Repo) []*workerv1.WorkerSyncRequest_WorkerSyncModelProvisioned {
	var out []*workerv1.WorkerSyncRequest_WorkerSyncModelProvisioned
	for _, r := range repos {
		if r.Step != store.StepSealed || r.AgentID == "" {
			continue
		}
		out = append(out, &workerv1.WorkerSyncRequest_WorkerSyncModelProvisioned{
			AgentId:            r.AgentID,
			CredentialsVersion: new(r.CredentialsVersion),
			SealedCredentials:  r.SealedCredentials,
			SealedRecovery:     r.SealedRecovery,
		})
	}
	return out
}

func nameOf(repos []store.Repo, agentID string) string {
	for _, r := range repos {
		if r.AgentID == agentID {
			return r.Name
		}
	}
	return ""
}

func toProtoFailures(fs []*failure) []*workerv1.WorkerSyncRequest_WorkerSyncModelProvisionFailure {
	out := make([]*workerv1.WorkerSyncRequest_WorkerSyncModelProvisionFailure, 0, len(fs))
	for _, f := range fs {
		out = append(
			out,
			&workerv1.WorkerSyncRequest_WorkerSyncModelProvisionFailure{AgentId: f.agentID, Message: f.message},
		)
	}
	return out
}

func toProtoSnapshots(snaps []store.SeenSnapshot) []*workerv1.WorkerSyncRequest_WorkerSyncModelSnapshot {
	out := make([]*workerv1.WorkerSyncRequest_WorkerSyncModelSnapshot, 0, len(snaps))
	for _, s := range snaps {
		out = append(out, &workerv1.WorkerSyncRequest_WorkerSyncModelSnapshot{
			Agent:       s.Repo,
			SnapshotId:  s.SnapshotID,
			TakenAt:     timestamppb.New(s.TakenAt),
			FirstSeenAt: timestamppb.New(s.FirstSeenAt),
			Paths:       s.Paths,
			Tags:        s.Tags,
		})
	}
	return out
}

func toProtoAlerts(alerts []board.Alert) []*workerv1.WorkerSyncRequest_WorkerSyncModelAlert {
	out := make([]*workerv1.WorkerSyncRequest_WorkerSyncModelAlert, 0, len(alerts))
	for _, a := range alerts {
		kind := modelsv1.DbSchemaAlertKind(
			modelsv1.DbSchemaAlertKind_value["DB_SCHEMA_ALERT_KIND_"+strings.ToUpper(string(a.Kind))],
		)
		alert := &workerv1.WorkerSyncRequest_WorkerSyncModelAlert{
			Agent:   nil,
			Kind:    kind,
			Message: a.Message,
			Open:    a.Open,
		}
		if a.Repo != "" {
			alert.Agent = new(a.Repo)
		}
		out = append(out, alert)
	}
	return out
}

func fromProtoAgents(agents []*modelsv1.WorkerSyncModelAgentRef) []fleet.Agent {
	out := make([]fleet.Agent, 0, len(agents))
	for _, a := range agents {
		out = append(out, fleet.Agent{
			ID:       a.GetAgentId(),
			Name:     a.GetName(),
			Disabled: a.GetStatus() == modelsv1.DbSchemaAgentStatus_DB_SCHEMA_AGENT_STATUS_DISABLED,
			MaxAge:   time.Duration(a.GetMaxAgeSeconds()) * time.Second,
		})
	}
	return out
}

func fromProtoRetention(reqs []*modelsv1.WorkerSyncModelRetentionRequest) map[string]retention.Request {
	out := make(map[string]retention.Request, len(reqs))
	for _, r := range reqs {
		var within *time.Duration
		if r.KeepWithinSeconds != nil {
			within = new(time.Duration(r.GetKeepWithinSeconds()) * time.Second)
		}
		out[r.GetName()] = retention.Request{
			KeepWithin:  within,
			KeepDaily:   widen(r.KeepDaily),
			KeepWeekly:  widen(r.KeepWeekly),
			KeepMonthly: widen(r.KeepMonthly),
		}
	}
	return out
}

func widen(v *int32) *int {
	if v == nil {
		return nil
	}
	return new(int(*v))
}
