import { Badge } from "@mantine/core";
import {
  DbSchemaAgentStatus,
  DbSchemaAlertKind,
  type AgentModelBase,
  type AlertModelBase,
} from "proto/modelsV1";

type Health = { label: string; color: string };

const late = new Set([DbSchemaAlertKind.RUN_MISSING, DbSchemaAlertKind.SYNC_MISSING]);
const failing = new Set([
  DbSchemaAlertKind.RUN_FAILED,
  DbSchemaAlertKind.REPO_STALE,
  DbSchemaAlertKind.CHECK_FAILED,
  DbSchemaAlertKind.PRUNE_FAILED,
  DbSchemaAlertKind.COPY_FAILED,
  DbSchemaAlertKind.RESTORE_FAILED,
  DbSchemaAlertKind.PROVISIONING_FAILED,
]);
const suspicious = new Set([
  DbSchemaAlertKind.BACKUP_ANOMALY,
  DbSchemaAlertKind.SNAPSHOT_DATE_MISMATCH,
]);

/** Derives one badge from the agent's status and its open alerts, worst first. */
export function agentHealth(agent: AgentModelBase, openAlerts: AlertModelBase[]): Health {
  const kinds = new Set(openAlerts.filter((a) => a.agentId === agent.id).map((a) => a.kind));
  const any = (set: Set<DbSchemaAlertKind>) => [...kinds].some((k) => set.has(k));
  switch (agent.status) {
    case DbSchemaAgentStatus.DISABLED:
      return { label: "Disabled", color: "gray" };
    case DbSchemaAgentStatus.PENDING:
      return { label: "Waiting for agent", color: "blue" };
    case DbSchemaAgentStatus.ENROLLED:
      return {
        label: any(failing) ? "Provisioning failed" : "Provisioning",
        color: any(failing) ? "red" : "blue",
      };
    default:
  }
  if (any(suspicious)) {
    return { label: "Suspicious", color: "orange" };
  }
  if (any(failing)) {
    return { label: "Failing", color: "red" };
  }
  if (any(late)) {
    return { label: "Late", color: "yellow" };
  }
  return { label: "Healthy", color: "green" };
}

export function AgentStatusBadge({
  agent,
  openAlerts,
}: {
  agent: AgentModelBase;
  openAlerts: AlertModelBase[];
}) {
  const h = agentHealth(agent, openAlerts);
  return (
    <Badge color={h.color} variant="light">
      {h.label}
    </Badge>
  );
}
