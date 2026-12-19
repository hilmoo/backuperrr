package agentsync

import (
	"context"
	"database/sql"
	"time"

	db "backuperrr/controller/internal/db/sqlc"
	"backuperrr/controller/internal/helper"
	"backuperrr/controller/internal/x/timex"
)

// runsKeptPerAgent bounds the runs table per agent; the newest ok backup is kept on top of it.
const runsKeptPerAgent = 500

type Repository interface {
	Get(ctx context.Context, agentID string) (Agent, error)
	GetByTokenHash(ctx context.Context, tokenHash string) (Agent, error)
	SaveEnrollment(ctx context.Context, agentID string, in EnrollInput, fingerprint string, now time.Time) error
	Sync(ctx context.Context, a Agent, in SyncInput, now time.Time) (SyncOutcome, error)
	ListOkBackupsBefore(ctx context.Context, agentID string, before time.Time, limit int) ([]RunReport, error)
	ApplyAlerts(ctx context.Context, agentID string, changes []AlertChange, now time.Time) error
}

type sqliteRepo struct {
	conn *sql.DB
	q    *db.Queries
}

func NewSQLiteRepository(conn *sql.DB) Repository {
	return &sqliteRepo{conn: conn, q: db.New(conn)}
}

func (r *sqliteRepo) Get(ctx context.Context, agentID string) (Agent, error) {
	row, err := r.q.GetAgent(ctx, agentID)
	if err != nil {
		return Agent{}, helper.MapDBError(err, "agentsync: get agent", ErrAgentNotFound, nil)
	}
	return toAgent(row), nil
}

func (r *sqliteRepo) GetByTokenHash(ctx context.Context, tokenHash string) (Agent, error) {
	row, err := r.q.GetAgentByTokenHash(ctx, tokenHash)
	if err != nil {
		return Agent{}, helper.MapDBError(err, "agentsync: find agent by token", ErrAgentNotFound, nil)
	}
	return toAgent(row), nil
}

func (r *sqliteRepo) SaveEnrollment(
	ctx context.Context,
	agentID string,
	in EnrollInput,
	fingerprint string,
	now time.Time,
) error {
	err := r.q.UpdateAgentEnroll(ctx, db.UpdateAgentEnrollParams{
		PublicKey:      &in.PublicKey,
		KeyFingerprint: &fingerprint,
		Now:            new(now.Unix()),
		Hostname:       &in.Hostname,
		AgentVersion:   &in.AgentVersion,
		ID:             agentID,
	})
	return helper.MapDBError(err, "agentsync: save enrollment", nil, nil)
}

func (r *sqliteRepo) Sync(ctx context.Context, a Agent, in SyncInput, now time.Time) (SyncOutcome, error) {
	return helper.WithTx(ctx, r.conn, r.q, func(q *db.Queries) (SyncOutcome, error) {
		out := SyncOutcome{
			Result: SyncResult{
				AgentName:    a.Name,
				Policy:       nil,
				Credentials:  nil,
				ConfigWanted: false,
				Commands:     []Command{},
			},
			NewRuns: nil,
		}
		nowUnix := now.Unix()

		err := q.UpdateAgentSeen(ctx, db.UpdateAgentSeenParams{
			Hostname: &in.Hostname, AgentVersion: &in.AgentVersion, LastSyncAt: &nowUnix, ID: a.ID,
		})
		if err != nil {
			return out, helper.MapDBError(err, "agentsync: update seen", nil, nil)
		}
		if out.Result.ConfigWanted, err = saveConfig(ctx, q, a, in, nowUnix); err != nil {
			return out, err
		}
		if out.Result.Credentials, err = handOverCredentials(ctx, q, a, in.CredentialsVersion); err != nil {
			return out, err
		}
		if out.NewRuns, err = insertRuns(ctx, q, a.ID, in.Runs, nowUnix); err != nil {
			return out, err
		}
		if len(out.NewRuns) > 0 {
			if _, err = q.DeleteRunsBeyondNewest(ctx, db.DeleteRunsBeyondNewestParams{
				AgentID: a.ID, Keep: runsKeptPerAgent,
			}); err != nil {
				return out, helper.MapDBError(err, "agentsync: delete old runs", nil, nil)
			}
		}
		if err = finishCommands(ctx, q, a.ID, in.CommandResults, nowUnix); err != nil {
			return out, err
		}
		if out.Result.Policy, err = newerPolicy(ctx, q, a.ID, in.PolicyVersion); err != nil {
			return out, err
		}
		out.Result.Commands, err = takePendingCommands(ctx, q, a.ID, nowUnix)
		return out, err
	})
}

func (r *sqliteRepo) ListOkBackupsBefore(
	ctx context.Context,
	agentID string,
	before time.Time,
	limit int,
) ([]RunReport, error) {
	rows, err := r.q.ListOkBackupsBefore(ctx, db.ListOkBackupsBeforeParams{
		AgentID: agentID, Before: before.Unix(), RowLimit: int64(limit),
	})
	if err != nil {
		return nil, helper.MapDBError(err, "agentsync: list ok backups", nil, nil)
	}
	runs := make([]RunReport, 0, len(rows))
	for _, row := range rows {
		runs = append(runs, RunReport{
			ID:           row.ID,
			Kind:         RunKind(row.Kind),
			Trigger:      RunTrigger(row.Trigger),
			CommandID:    row.CommandID,
			Status:       RunStatus(row.Status),
			FailedStep:   row.FailedStep,
			SnapshotID:   row.SnapshotID,
			BytesAdded:   row.BytesAdded,
			FilesNew:     row.FilesNew,
			FilesChanged: row.FilesChanged,
			TotalFiles:   row.TotalFiles,
			TotalBytes:   row.TotalBytes,
			DurationMs:   row.DurationMs,
			RestorePath:  row.RestorePath,
			Error:        row.Error,
			Warnings:     row.Warnings,
			StartedAt:    timex.FromUnix(row.StartedAt),
			FinishedAt:   timex.FromUnix(row.FinishedAt),
		})
	}
	return runs, nil
}

func (r *sqliteRepo) ApplyAlerts(ctx context.Context, agentID string, changes []AlertChange, now time.Time) error {
	_, err := helper.WithTx(ctx, r.conn, r.q, func(q *db.Queries) (struct{}, error) {
		for _, c := range changes {
			key := helper.AlertKey{AgentID: &agentID, Kind: c.Kind}
			var err error
			if c.Open {
				err = helper.OpenAlert(ctx, q, key, helper.AlertSourceAgent, c.Message, now)
			} else {
				err = helper.ResolveAlert(ctx, q, key, now)
			}
			if err != nil {
				return struct{}{}, err
			}
		}
		return struct{}{}, nil
	})
	return err
}

func saveConfig(ctx context.Context, q *db.Queries, a Agent, in SyncInput, nowUnix int64) (bool, error) {
	stored := a.ConfigHash != nil && *a.ConfigHash == in.ConfigHash
	if stored {
		return false, nil
	}
	if in.ConfigJSON == nil {
		return true, nil
	}
	err := q.UpdateAgentConfig(ctx, db.UpdateAgentConfigParams{
		ConfigJson: in.ConfigJSON, ConfigHash: &in.ConfigHash, ConfigChangedAt: &nowUnix, ID: a.ID,
	})
	return false, helper.MapDBError(err, "agentsync: save config", nil, nil)
}

func handOverCredentials(ctx context.Context, q *db.Queries, a Agent, agentVersion int64) (*Credentials, error) {
	if a.SealedCredentials == nil {
		return nil, nil //nolint:nilnil // no credentials to hand over is not an error
	}
	if agentVersion >= a.CredentialsVersion {
		err := q.ClearAgentSealedCredentials(ctx, a.ID)
		return nil, helper.MapDBError(err, "agentsync: clear credentials", nil, nil)
	}
	return &Credentials{Version: a.CredentialsVersion, Sealed: *a.SealedCredentials}, nil
}

func insertRuns(
	ctx context.Context,
	q *db.Queries,
	agentID string,
	runs []RunReport,
	nowUnix int64,
) ([]RunReport, error) {
	var added []RunReport
	for _, run := range runs {
		n, err := q.InsertRunIgnoringDuplicate(ctx, db.InsertRunIgnoringDuplicateParams{
			ID:           run.ID,
			AgentID:      agentID,
			Kind:         string(run.Kind),
			Trigger:      string(run.Trigger),
			CommandID:    run.CommandID,
			Status:       string(run.Status),
			FailedStep:   run.FailedStep,
			SnapshotID:   run.SnapshotID,
			BytesAdded:   run.BytesAdded,
			FilesNew:     run.FilesNew,
			FilesChanged: run.FilesChanged,
			TotalFiles:   run.TotalFiles,
			TotalBytes:   run.TotalBytes,
			DurationMs:   run.DurationMs,
			RestorePath:  run.RestorePath,
			Error:        run.Error,
			Warnings:     run.Warnings,
			StartedAt:    run.StartedAt.Unix(),
			FinishedAt:   run.FinishedAt.Unix(),
			ReceivedAt:   nowUnix,
		})
		if err != nil {
			return nil, helper.MapDBError(err, "agentsync: insert run", nil, nil)
		}
		if n > 0 {
			added = append(added, run)
		}
	}
	return added, nil
}

func finishCommands(ctx context.Context, q *db.Queries, agentID string, results []CommandResult, nowUnix int64) error {
	for _, c := range results {
		err := q.FinishCommand(ctx, db.FinishCommandParams{
			Status: string(c.Status), Result: c.Result, FinishedAt: &nowUnix, ID: c.ID, AgentID: agentID,
		})
		if err != nil {
			return helper.MapDBError(err, "agentsync: finish command", nil, nil)
		}
	}
	return nil
}

func newerPolicy(ctx context.Context, q *db.Queries, agentID string, agentVersion int64) (*Policy, error) {
	p, err := q.GetLatestPolicy(ctx, agentID)
	if err != nil {
		return nil, helper.MapDBError(err, "agentsync: get policy", ErrAgentNotFound, nil)
	}
	if p.Version <= agentVersion {
		return nil, nil //nolint:nilnil // the agent is up to date
	}
	return &Policy{
		Version:  p.Version,
		Schedule: p.Schedule,
		MaxAge:   time.Duration(p.MaxAgeSeconds) * time.Second,
		Enabled:  p.Enabled != 0,
	}, nil
}

func takePendingCommands(ctx context.Context, q *db.Queries, agentID string, nowUnix int64) ([]Command, error) {
	rows, err := q.ListPendingCommands(ctx, agentID)
	if err != nil {
		return nil, helper.MapDBError(err, "agentsync: list commands", nil, nil)
	}
	if len(rows) == 0 {
		return []Command{}, nil
	}
	cmds := make([]Command, 0, len(rows))
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		cmds = append(cmds, Command{ID: row.ID, Type: CommandType(row.Type), SnapshotID: row.SnapshotID})
		ids = append(ids, row.ID)
	}
	err = q.MarkCommandsDelivered(ctx, db.MarkCommandsDeliveredParams{DeliveredAt: &nowUnix, Ids: ids})
	if err != nil {
		return nil, helper.MapDBError(err, "agentsync: mark commands delivered", nil, nil)
	}
	return cmds, nil
}

func toAgent(row db.Agent) Agent {
	return Agent{
		ID:                 row.ID,
		Name:               row.Name,
		Status:             AgentStatus(row.Status),
		PublicKey:          row.PublicKey,
		EnrollmentResetAt:  timex.FromUnixPtr(row.EnrollmentResetAt),
		CredentialsVersion: row.CredentialsVersion,
		SealedCredentials:  row.SealedCredentials,
		ConfigHash:         row.ConfigHash,
	}
}
