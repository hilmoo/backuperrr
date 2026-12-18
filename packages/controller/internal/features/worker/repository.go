package worker

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	db "backuperrr/controller/internal/db/sqlc"
	"backuperrr/controller/internal/helper"
)

const (
	alertWorkerMissing      = "worker_missing"
	alertEnrollmentPending  = "enrollment_pending"
	alertProvisioningFailed = "provisioning_failed"
	statusEnrolled          = "enrolled"
)

type Repository interface {
	Sync(ctx context.Context, in SyncInput, now time.Time) (SyncResult, error)
}

type sqliteRepo struct {
	conn *sql.DB
	q    *db.Queries
}

func NewSQLiteRepository(conn *sql.DB) Repository {
	return &sqliteRepo{conn: conn, q: db.New(conn)}
}

func (r *sqliteRepo) Sync(ctx context.Context, in SyncInput, now time.Time) (SyncResult, error) {
	return helper.WithTx(ctx, r.conn, r.q, func(q *db.Queries) (SyncResult, error) {
		var res SyncResult
		err := q.UpsertWorkerState(ctx, db.UpsertWorkerStateParams{LastSyncAt: now.Unix(), Version: in.Version})
		if err != nil {
			return res, helper.MapDBError(err, "worker: save state", nil, nil)
		}
		if err = helper.ResolveAlert(ctx, q, helper.AlertKey{AgentID: nil, Kind: alertWorkerMissing}, now); err != nil {
			return res, err
		}
		names := nameResolver{q: q, ids: map[string]string{}}
		steps := []func() ([]string, error){
			func() ([]string, error) { return saveProvisioned(ctx, q, in.Provisioned, now) },
			func() ([]string, error) { return nil, saveProvisionFailures(ctx, q, in.ProvisionFailed, now) },
			func() ([]string, error) { return saveSnapshots(ctx, q, names, in.Snapshots) },
			func() ([]string, error) { return saveAlerts(ctx, q, names, in.Alerts, now) },
		}
		for _, step := range steps {
			skipped, stepErr := step()
			if stepErr != nil {
				return res, stepErr
			}
			res.Skipped = append(res.Skipped, skipped...)
		}
		return buildWork(ctx, q, res)
	})
}

func saveProvisioned(ctx context.Context, q *db.Queries, provisioned []Provisioned, now time.Time) ([]string, error) {
	var skipped []string
	for _, p := range provisioned {
		n, err := q.UpdateAgentProvisioned(ctx, db.UpdateAgentProvisionedParams{
			SealedCredentials:  &p.SealedCredentials,
			CredentialsVersion: p.CredentialsVersion,
			ReadyAt:            new(now.Unix()),
			ID:                 p.AgentID,
		})
		if err != nil {
			return nil, helper.MapDBError(err, "worker: save provisioned", nil, nil)
		}
		if n == 0 {
			skipped = append(skipped, fmt.Sprintf("provisioned agent %s is not waiting for credentials", p.AgentID))
			continue
		}
		id, err := uuid.NewV7()
		if err != nil {
			return nil, err
		}
		err = q.CreateRecoveryKit(ctx, db.CreateRecoveryKitParams{
			ID: id.String(), AgentID: p.AgentID, Ciphertext: p.SealedRecovery, CredentialsVersion: p.CredentialsVersion,
		})
		if err != nil {
			return nil, helper.MapDBError(err, "worker: save recovery kit", nil, nil)
		}
		for _, kind := range []string{alertEnrollmentPending, alertProvisioningFailed} {
			if err = helper.ResolveAlert(ctx, q, helper.AlertKey{AgentID: &p.AgentID, Kind: kind}, now); err != nil {
				return nil, err
			}
		}
	}
	return skipped, nil
}

func saveProvisionFailures(ctx context.Context, q *db.Queries, failures []ProvisionFailure, now time.Time) error {
	for _, f := range failures {
		key := helper.AlertKey{AgentID: &f.AgentID, Kind: alertProvisioningFailed}
		if err := helper.OpenAlert(ctx, q, key, helper.AlertSourceWorker, f.Message, now); err != nil {
			return err
		}
	}
	return nil
}

func saveSnapshots(ctx context.Context, q *db.Queries, names nameResolver, snaps []SnapshotReport) ([]string, error) {
	var skipped []string
	for _, s := range snaps {
		agentID, found, err := names.resolve(ctx, s.Agent)
		if err != nil {
			return nil, err
		}
		if !found {
			skipped = append(skipped, fmt.Sprintf("snapshot %s of unknown agent %q", s.SnapshotID, s.Agent))
			continue
		}
		paths, err := json.Marshal(nonNil(s.Paths))
		if err != nil {
			return nil, err
		}
		tags, err := json.Marshal(nonNil(s.Tags))
		if err != nil {
			return nil, err
		}
		id, err := uuid.NewV7()
		if err != nil {
			return nil, err
		}
		err = q.InsertSnapshotIgnoringDuplicate(ctx, db.InsertSnapshotIgnoringDuplicateParams{
			ID:          id.String(),
			AgentID:     agentID,
			SnapshotID:  s.SnapshotID,
			TakenAt:     s.TakenAt.Unix(),
			FirstSeenAt: s.FirstSeenAt.Unix(),
			PathsJson:   string(paths),
			TagsJson:    string(tags),
		})
		if err != nil {
			return nil, helper.MapDBError(err, "worker: insert snapshot", nil, nil)
		}
	}
	return skipped, nil
}

func saveAlerts(
	ctx context.Context,
	q *db.Queries,
	names nameResolver,
	alerts []AlertReport,
	now time.Time,
) ([]string, error) {
	var skipped []string
	for _, a := range alerts {
		key := helper.AlertKey{AgentID: nil, Kind: a.Kind}
		if a.Agent != nil {
			agentID, found, err := names.resolve(ctx, *a.Agent)
			if err != nil {
				return nil, err
			}
			if !found {
				skipped = append(skipped, fmt.Sprintf("alert %s for unknown agent %q: %s", a.Kind, *a.Agent, a.Message))
				continue
			}
			key.AgentID = &agentID
		}
		var err error
		if a.Open {
			err = helper.OpenAlert(ctx, q, key, helper.AlertSourceWorker, a.Message, now)
		} else {
			err = helper.ResolveAlert(ctx, q, key, now)
		}
		if err != nil {
			return nil, err
		}
	}
	return skipped, nil
}

func buildWork(ctx context.Context, q *db.Queries, res SyncResult) (SyncResult, error) {
	agents, err := q.ListAgents(ctx)
	if err != nil {
		return res, helper.MapDBError(err, "worker: list agents", nil, nil)
	}
	policies, err := q.ListLatestPolicies(ctx)
	if err != nil {
		return res, helper.MapDBError(err, "worker: list policies", nil, nil)
	}
	policyBy := make(map[string]db.Policy, len(policies))
	for _, p := range policies {
		policyBy[p.AgentID] = p
	}
	res.Provision = []ProvisionRequest{}
	res.Agents = make([]AgentRef, 0, len(agents))
	res.Retention = make([]RetentionRequest, 0, len(agents))
	for _, a := range agents {
		p := policyBy[a.ID]
		res.Agents = append(res.Agents, AgentRef{
			AgentID: a.ID, Name: a.Name, Status: a.Status, MaxAge: time.Duration(p.MaxAgeSeconds) * time.Second,
		})
		res.Retention = append(res.Retention, RetentionRequest{
			Name:              a.Name,
			KeepWithinSeconds: p.KeepWithinSeconds,
			KeepDaily:         p.KeepDaily,
			KeepWeekly:        p.KeepWeekly,
			KeepMonthly:       p.KeepMonthly,
		})
		if a.Status == statusEnrolled && a.PublicKey != nil {
			res.Provision = append(res.Provision, ProvisionRequest{
				AgentID: a.ID, Name: a.Name, PublicKey: *a.PublicKey, CredentialsVersion: a.CredentialsVersion + 1,
			})
		}
	}
	return res, nil
}

type nameResolver struct {
	q   *db.Queries
	ids map[string]string
}

func (r nameResolver) resolve(ctx context.Context, name string) (string, bool, error) {
	if id, ok := r.ids[name]; ok {
		return id, true, nil
	}
	row, err := r.q.GetAgentByName(ctx, name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, helper.MapDBError(err, "worker: resolve agent", nil, nil)
	}
	r.ids[name] = row.ID
	return row.ID, true, nil
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
