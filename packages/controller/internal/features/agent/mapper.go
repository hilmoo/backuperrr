package agent

import (
	"time"

	modelsv1 "proto/models/v1"
	controllerv1 "proto/services/controller/v1"

	"google.golang.org/protobuf/types/known/timestamppb"

	"backuperrr/controller/internal/x/enumx"
	"backuperrr/controller/internal/x/timex"
)

const (
	agentStatusPrefix = "DB_SCHEMA_AGENT_STATUS_"
	runStatusPrefix   = "DB_SCHEMA_RUN_STATUS_"
)

func fromProtoPolicy(req *controllerv1.AgentPolicyUpdateRequest) PolicyInput {
	var keepWithin *time.Duration
	if req.KeepWithinSeconds != nil {
		keepWithin = new(time.Duration(req.GetKeepWithinSeconds()) * time.Second)
	}
	return PolicyInput{
		Schedule: req.GetSchedule(),
		MaxAge:   time.Duration(req.GetMaxAgeSeconds()) * time.Second,
		Enabled:  req.GetEnabled(),
		Retention: Retention{
			KeepWithin:  keepWithin,
			KeepDaily:   widen(req.KeepDaily),
			KeepWeekly:  widen(req.KeepWeekly),
			KeepMonthly: widen(req.KeepMonthly),
		},
	}
}

func toProtoAgent(a Agent) *modelsv1.AgentModelBase {
	status, _ := enumx.FromDB[modelsv1.DbSchemaAgentStatus](
		string(a.Status), agentStatusPrefix, modelsv1.DbSchemaAgentStatus_value)
	out := &modelsv1.AgentModelBase{
		Id:                 a.ID,
		Name:               a.Name,
		Status:             status,
		PublicKey:          a.PublicKey,
		KeyFingerprint:     a.KeyFingerprint,
		EnrollmentResetAt:  timex.ProtoPtr(a.EnrollmentResetAt),
		CredentialsVersion: narrow(&a.CredentialsVersion),
		Hostname:           a.Hostname,
		AgentVersion:       a.AgentVersion,
		ConfigJson:         a.ConfigJSON,
		ConfigHash:         a.ConfigHash,
		ConfigChangedAt:    timex.ProtoPtr(a.ConfigChangedAt),
		LastSyncAt:         timex.ProtoPtr(a.LastSyncAt),
		DisabledAt:         timex.ProtoPtr(a.DisabledAt),
		CreatedAt:          timestamppb.New(a.CreatedAt),
		Policy:             toProtoPolicy(a.Policy),
		OpenAlerts:         narrow(&a.OpenAlerts),
		RecoveryKitPending: a.RecoveryKitPending,
	}
	if b := a.LastBackup; b != nil {
		runStatus, _ := enumx.FromDB[modelsv1.DbSchemaRunStatus](
			b.Status, runStatusPrefix, modelsv1.DbSchemaRunStatus_value)
		out.LastBackup = &modelsv1.AgentModelLastBackup{
			Id:         b.RunID,
			Status:     runStatus,
			SnapshotId: b.SnapshotID,
			FinishedAt: timestamppb.New(b.FinishedAt),
		}
	}
	return out
}

func toProtoPolicy(p Policy) *modelsv1.AgentModelPolicy {
	var keepWithin *int32
	if p.Retention.KeepWithin != nil {
		keepWithin = narrow(new(int64(*p.Retention.KeepWithin / time.Second)))
	}
	return &modelsv1.AgentModelPolicy{
		Version:           narrow(&p.Version),
		Schedule:          p.Schedule,
		MaxAgeSeconds:     narrow(new(int64(p.MaxAge / time.Second))),
		Enabled:           p.Enabled,
		KeepWithinSeconds: keepWithin,
		KeepDaily:         narrow(p.Retention.KeepDaily),
		KeepWeekly:        narrow(p.Retention.KeepWeekly),
		KeepMonthly:       narrow(p.Retention.KeepMonthly),
	}
}

func toProtoRecoveryKit(k RecoveryKit) *modelsv1.AgentModelRecoveryKit {
	return &modelsv1.AgentModelRecoveryKit{
		AgentName:          k.AgentName,
		Ciphertext:         k.Ciphertext,
		CredentialsVersion: narrow(&k.CredentialsVersion),
		DownloadedAt:       timex.ProtoPtr(k.DownloadedAt),
		CreatedAt:          timestamppb.New(k.CreatedAt),
	}
}

func widen(v *int32) *int64 {
	if v == nil {
		return nil
	}
	return new(int64(*v))
}

// narrow converts values that came from int32 request fields or small counters.
func narrow(v *int64) *int32 {
	if v == nil {
		return nil
	}
	return new(int32(*v)) //nolint:gosec // stored from int32 request fields or small counters
}
