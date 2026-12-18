package worker

import (
	"time"

	modelsv1 "proto/models/v1"
	workerv1 "proto/services/worker/v1"

	"backuperrr/controller/internal/x/enumx"
)

const (
	alertKindPrefix   = "DB_SCHEMA_ALERT_KIND_"
	agentStatusPrefix = "DB_SCHEMA_AGENT_STATUS_"
)

func fromProtoSync(req *workerv1.WorkerSyncRequest) SyncInput {
	in := SyncInput{
		Version:         req.GetVersion(),
		Provisioned:     make([]Provisioned, 0, len(req.GetProvisioned())),
		ProvisionFailed: make([]ProvisionFailure, 0, len(req.GetProvisionFailed())),
		Snapshots:       make([]SnapshotReport, 0, len(req.GetSnapshots())),
		Alerts:          make([]AlertReport, 0, len(req.GetAlerts())),
	}
	for _, p := range req.GetProvisioned() {
		in.Provisioned = append(in.Provisioned, Provisioned{
			AgentID:            p.GetAgentId(),
			CredentialsVersion: p.GetCredentialsVersion(),
			SealedCredentials:  p.GetSealedCredentials(),
			SealedRecovery:     p.GetSealedRecovery(),
		})
	}
	for _, f := range req.GetProvisionFailed() {
		in.ProvisionFailed = append(
			in.ProvisionFailed,
			ProvisionFailure{AgentID: f.GetAgentId(), Message: f.GetMessage()},
		)
	}
	for _, s := range req.GetSnapshots() {
		in.Snapshots = append(in.Snapshots, SnapshotReport{
			Agent:       s.GetAgent(),
			SnapshotID:  s.GetSnapshotId(),
			TakenAt:     s.GetTakenAt().AsTime(),
			FirstSeenAt: s.GetFirstSeenAt().AsTime(),
			Paths:       s.GetPaths(),
			Tags:        s.GetTags(),
		})
	}
	for _, a := range req.GetAlerts() {
		in.Alerts = append(in.Alerts, AlertReport{
			Agent:   a.GetAgent(),
			Kind:    enumx.ToDB(a.GetKind().String(), alertKindPrefix),
			Message: a.GetMessage(),
			Open:    a.GetOpen(),
		})
	}
	return in
}

func toProtoSync(res SyncResult) *modelsv1.WorkerSyncModelResponse {
	out := &modelsv1.WorkerSyncModelResponse{
		Provision: make([]*modelsv1.WorkerSyncModelProvisionRequest, 0, len(res.Provision)),
		Agents:    make([]*modelsv1.WorkerSyncModelAgentRef, 0, len(res.Agents)),
		Retention: make([]*modelsv1.WorkerSyncModelRetentionRequest, 0, len(res.Retention)),
	}
	for _, p := range res.Provision {
		out.Provision = append(out.Provision, &modelsv1.WorkerSyncModelProvisionRequest{
			AgentId: p.AgentID, Name: p.Name, PublicKey: p.PublicKey, CredentialsVersion: &p.CredentialsVersion,
		})
	}
	for _, a := range res.Agents {
		status, _ := enumx.FromDB[modelsv1.DbSchemaAgentStatus](
			a.Status,
			agentStatusPrefix,
			modelsv1.DbSchemaAgentStatus_value,
		)
		out.Agents = append(out.Agents, &modelsv1.WorkerSyncModelAgentRef{
			AgentId:       a.AgentID,
			Name:          a.Name,
			Status:        status,
			MaxAgeSeconds: narrow(new(int64(a.MaxAge / time.Second))),
		})
	}
	for _, r := range res.Retention {
		out.Retention = append(out.Retention, &modelsv1.WorkerSyncModelRetentionRequest{
			Name:              r.Name,
			KeepWithinSeconds: narrow(r.KeepWithinSeconds),
			KeepDaily:         narrow(r.KeepDaily),
			KeepWeekly:        narrow(r.KeepWeekly),
			KeepMonthly:       narrow(r.KeepMonthly),
		})
	}
	return out
}

func narrow(v *int64) *int32 {
	if v == nil {
		return nil
	}
	return new(int32(*v)) //nolint:gosec // stored from int32 request fields
}
