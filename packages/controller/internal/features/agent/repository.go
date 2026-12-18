package agent

import (
	"context"
	"database/sql"
	"time"

	"github.com/google/uuid"

	db "backuperrr/controller/internal/db/sqlc"
	"backuperrr/controller/internal/helper"
	"backuperrr/controller/internal/x/timex"
)

type Repository interface {
	Create(ctx context.Context, name, tokenHash string, policy PolicyInput) (Agent, error)
	List(ctx context.Context) ([]Agent, error)
	Get(ctx context.Context, agentID string) (Agent, error)
	UpdatePolicy(ctx context.Context, agentID string, in PolicyInput) (Agent, error)
	QueueCommand(ctx context.Context, agentID string, t CommandType, snapshotID *string, now time.Time) (string, error)
	FindSnapshot(ctx context.Context, agentID, snapshotID string) (string, error)
	SetStatus(ctx context.Context, agentID string, status Status, disabledAt *time.Time) (Agent, error)
	UpdateTokenHash(ctx context.Context, agentID, tokenHash string) error
	ResetEnrollment(ctx context.Context, agentID string, now time.Time) (Agent, error)
	LatestRecoveryKit(ctx context.Context, agentID string) (RecoveryKit, error)
	MarkRecoveryKitSaved(ctx context.Context, agentID string, now time.Time) error
	Delete(ctx context.Context, agentID string) error
}

type sqliteRepo struct {
	conn *sql.DB
	q    *db.Queries
}

func NewSQLiteRepository(conn *sql.DB) Repository {
	return &sqliteRepo{conn: conn, q: db.New(conn)}
}

func (r *sqliteRepo) Create(ctx context.Context, name, tokenHash string, policy PolicyInput) (Agent, error) {
	return helper.WithTx(ctx, r.conn, r.q, func(q *db.Queries) (Agent, error) {
		id, err := uuid.NewV7()
		if err != nil {
			return Agent{}, err
		}
		err = q.CreateAgent(ctx, db.CreateAgentParams{ID: id.String(), Name: name, TokenHash: tokenHash})
		if err != nil {
			return Agent{}, helper.MapDBError(err, "agent: create", nil, ErrAgentAlreadyExists)
		}
		if err = createPolicy(ctx, q, id.String(), 1, policy); err != nil {
			return Agent{}, err
		}
		return getAgent(ctx, q, id.String())
	})
}

func (r *sqliteRepo) List(ctx context.Context) ([]Agent, error) {
	rows, err := r.q.ListAgents(ctx)
	if err != nil {
		return nil, helper.MapDBError(err, "agent: list", nil, nil)
	}
	return assemble(ctx, r.q, rows)
}

func (r *sqliteRepo) Get(ctx context.Context, agentID string) (Agent, error) {
	return getAgent(ctx, r.q, agentID)
}

func (r *sqliteRepo) UpdatePolicy(ctx context.Context, agentID string, in PolicyInput) (Agent, error) {
	return helper.WithTx(ctx, r.conn, r.q, func(q *db.Queries) (Agent, error) {
		current, err := q.GetLatestPolicy(ctx, agentID)
		if err != nil {
			return Agent{}, helper.MapDBError(err, "agent: get policy", ErrAgentNotFound, nil)
		}
		if err = createPolicy(ctx, q, agentID, current.Version+1, in); err != nil {
			return Agent{}, err
		}
		return getAgent(ctx, q, agentID)
	})
}

func (r *sqliteRepo) QueueCommand(
	ctx context.Context,
	agentID string,
	t CommandType,
	snapshotID *string,
	now time.Time,
) (string, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return "", err
	}
	err = r.q.CreateCommand(ctx, db.CreateCommandParams{
		ID: id.String(), AgentID: agentID, Type: string(t), SnapshotID: snapshotID, CreatedAt: now.Unix(),
	})
	if err != nil {
		return "", helper.MapDBError(err, "agent: queue command", nil, nil)
	}
	return id.String(), nil
}

func (r *sqliteRepo) FindSnapshot(ctx context.Context, agentID, snapshotID string) (string, error) {
	row, err := r.q.GetSnapshotByAgent(ctx, db.GetSnapshotByAgentParams{AgentID: agentID, SnapshotID: snapshotID})
	if err != nil {
		return "", helper.MapDBError(err, "agent: find snapshot", ErrSnapshotNotFound, nil)
	}
	return row.SnapshotID, nil
}

func (r *sqliteRepo) SetStatus(
	ctx context.Context,
	agentID string,
	status Status,
	disabledAt *time.Time,
) (Agent, error) {
	n, err := r.q.UpdateAgentStatus(ctx, db.UpdateAgentStatusParams{
		Status: string(status), DisabledAt: timex.ToUnixPtr(disabledAt), ID: agentID,
	})
	if err = requireRow(n, err, "agent: set status"); err != nil {
		return Agent{}, err
	}
	return getAgent(ctx, r.q, agentID)
}

func (r *sqliteRepo) UpdateTokenHash(ctx context.Context, agentID, tokenHash string) error {
	n, err := r.q.UpdateAgentToken(ctx, db.UpdateAgentTokenParams{TokenHash: tokenHash, ID: agentID})
	return requireRow(n, err, "agent: update token")
}

func (r *sqliteRepo) ResetEnrollment(ctx context.Context, agentID string, now time.Time) (Agent, error) {
	n, err := r.q.UpdateAgentEnrollmentReset(ctx, db.UpdateAgentEnrollmentResetParams{
		EnrollmentResetAt: new(now.Unix()), ID: agentID,
	})
	if err = requireRow(n, err, "agent: reset enrollment"); err != nil {
		return Agent{}, err
	}
	return getAgent(ctx, r.q, agentID)
}

func (r *sqliteRepo) LatestRecoveryKit(ctx context.Context, agentID string) (RecoveryKit, error) {
	a, err := r.q.GetAgent(ctx, agentID)
	if err != nil {
		return RecoveryKit{}, helper.MapDBError(err, "agent: get", ErrAgentNotFound, nil)
	}
	kit, err := r.q.GetLatestRecoveryKit(ctx, agentID)
	if err != nil {
		return RecoveryKit{}, helper.MapDBError(err, "agent: get recovery kit", ErrRecoveryKitNotFound, nil)
	}
	return RecoveryKit{
		AgentName:          a.Name,
		Ciphertext:         kit.Ciphertext,
		CredentialsVersion: kit.CredentialsVersion,
		DownloadedAt:       timex.FromUnixPtr(kit.DownloadedAt),
		CreatedAt:          timex.FromUnix(kit.CreatedAt),
	}, nil
}

func (r *sqliteRepo) MarkRecoveryKitSaved(ctx context.Context, agentID string, now time.Time) error {
	_, err := r.q.MarkRecoveryKitDownloaded(ctx, db.MarkRecoveryKitDownloadedParams{
		DownloadedAt: new(now.Unix()), AgentID: agentID,
	})
	return helper.MapDBError(err, "agent: mark recovery kit saved", nil, nil)
}

func (r *sqliteRepo) Delete(ctx context.Context, agentID string) error {
	n, err := r.q.DeleteAgent(ctx, agentID)
	return requireRow(n, err, "agent: delete")
}

func requireRow(n int64, err error, op string) error {
	if err != nil {
		return helper.MapDBError(err, op, nil, nil)
	}
	if n == 0 {
		return ErrAgentNotFound
	}
	return nil
}

func createPolicy(ctx context.Context, q *db.Queries, agentID string, version int64, in PolicyInput) error {
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	var enabled int64
	if in.Enabled {
		enabled = 1
	}
	var keepWithin *int64
	if in.Retention.KeepWithin != nil {
		keepWithin = new(int64(*in.Retention.KeepWithin / time.Second))
	}
	err = q.CreatePolicy(ctx, db.CreatePolicyParams{
		ID:                id.String(),
		AgentID:           agentID,
		Version:           version,
		Schedule:          in.Schedule,
		MaxAgeSeconds:     int64(in.MaxAge / time.Second),
		Enabled:           enabled,
		KeepWithinSeconds: keepWithin,
		KeepDaily:         in.Retention.KeepDaily,
		KeepWeekly:        in.Retention.KeepWeekly,
		KeepMonthly:       in.Retention.KeepMonthly,
	})
	return helper.MapDBError(err, "agent: create policy", nil, nil)
}

func getAgent(ctx context.Context, q *db.Queries, agentID string) (Agent, error) {
	row, err := q.GetAgent(ctx, agentID)
	if err != nil {
		return Agent{}, helper.MapDBError(err, "agent: get", ErrAgentNotFound, nil)
	}
	agents, err := assemble(ctx, q, []db.Agent{row})
	if err != nil {
		return Agent{}, err
	}
	return agents[0], nil
}

// assemble joins agents with their active policy, last backup and alert counts. It reads every
// agent's summary in one pass, which is cheap at homelab scale.
func assemble(ctx context.Context, q *db.Queries, rows []db.Agent) ([]Agent, error) {
	policies, err := q.ListLatestPolicies(ctx)
	if err != nil {
		return nil, helper.MapDBError(err, "agent: list policies", nil, nil)
	}
	lastRuns, err := q.ListLastBackups(ctx)
	if err != nil {
		return nil, helper.MapDBError(err, "agent: list last backups", nil, nil)
	}
	summaries, err := q.ListAgentSummaries(ctx)
	if err != nil {
		return nil, helper.MapDBError(err, "agent: list summaries", nil, nil)
	}
	policyBy := make(map[string]db.Policy, len(policies))
	for _, p := range policies {
		policyBy[p.AgentID] = p
	}
	runBy := make(map[string]db.Run, len(lastRuns))
	for _, r := range lastRuns {
		runBy[r.AgentID] = r
	}
	summaryBy := make(map[string]db.ListAgentSummariesRow, len(summaries))
	for _, s := range summaries {
		summaryBy[s.ID] = s
	}

	out := make([]Agent, 0, len(rows))
	for _, row := range rows {
		a := toAgent(row, policyBy[row.ID])
		if run, ok := runBy[row.ID]; ok {
			a.LastBackup = &LastBackup{
				RunID:      run.ID,
				Status:     run.Status,
				SnapshotID: run.SnapshotID,
				FinishedAt: timex.FromUnix(run.FinishedAt),
			}
		}
		a.OpenAlerts = summaryBy[row.ID].OpenAlerts
		a.RecoveryKitPending = summaryBy[row.ID].RecoveryKitPending
		out = append(out, a)
	}
	return out, nil
}

func toAgent(row db.Agent, p db.Policy) Agent {
	var keepWithin *time.Duration
	if p.KeepWithinSeconds != nil {
		keepWithin = new(time.Duration(*p.KeepWithinSeconds) * time.Second)
	}
	return Agent{
		ID:                 row.ID,
		Name:               row.Name,
		Status:             Status(row.Status),
		PublicKey:          row.PublicKey,
		KeyFingerprint:     row.KeyFingerprint,
		EnrollmentResetAt:  timex.FromUnixPtr(row.EnrollmentResetAt),
		CredentialsVersion: row.CredentialsVersion,
		Hostname:           row.Hostname,
		AgentVersion:       row.AgentVersion,
		ConfigJSON:         row.ConfigJson,
		ConfigHash:         row.ConfigHash,
		ConfigChangedAt:    timex.FromUnixPtr(row.ConfigChangedAt),
		LastSyncAt:         timex.FromUnixPtr(row.LastSyncAt),
		DisabledAt:         timex.FromUnixPtr(row.DisabledAt),
		CreatedAt:          timex.FromUnix(row.CreatedAt),
		Policy: Policy{
			Version:  p.Version,
			Schedule: p.Schedule,
			MaxAge:   time.Duration(p.MaxAgeSeconds) * time.Second,
			Enabled:  p.Enabled != 0,
			Retention: Retention{
				KeepWithin: keepWithin, KeepDaily: p.KeepDaily, KeepWeekly: p.KeepWeekly, KeepMonthly: p.KeepMonthly,
			},
		},
		LastBackup:         nil,
		OpenAlerts:         0,
		RecoveryKitPending: false,
	}
}
