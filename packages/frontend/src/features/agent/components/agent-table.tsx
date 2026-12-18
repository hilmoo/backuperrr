import { Alert, Anchor, Code, Loader, Table, Text } from "@mantine/core";
import { Link } from "@tanstack/react-router";
import { DbSchemaRunStatus } from "proto/modelsV1";
import { useAlertList } from "#/features/alert";
import { getErrorMessage } from "#/shared/lib/errors";
import { formatAgo, nextCronRun } from "#/shared/lib/format";
import { useAgentList } from "../api/use-agent-list";
import { AgentStatusBadge } from "./status-badge";

export function AgentTable() {
  const { data: agents, isPending, error } = useAgentList();
  const { data: openAlerts } = useAlertList(true);

  if (isPending) {
    return <Loader />;
  }
  if (error) {
    return <Alert color="red">{getErrorMessage(error)}</Alert>;
  }
  if (!agents?.length) {
    return <Text c="dimmed">No agents yet. Create one with “New agent”.</Text>;
  }
  return (
    <Table striped highlightOnHover>
      <Table.Thead>
        <Table.Tr>
          <Table.Th>Name</Table.Th>
          <Table.Th>Status</Table.Th>
          <Table.Th>Last backup</Table.Th>
          <Table.Th>Next run</Table.Th>
          <Table.Th>Last sync</Table.Th>
          <Table.Th>Alerts</Table.Th>
          <Table.Th>Version</Table.Th>
        </Table.Tr>
      </Table.Thead>
      <Table.Tbody>
        {agents.map((agent) => {
          const next = agent.policy?.enabled ? nextCronRun(agent.policy.schedule) : undefined;
          const last = agent.lastBackup;
          return (
            <Table.Tr key={agent.id}>
              <Table.Td>
                <Anchor
                  fw={600}
                  renderRoot={(props) => (
                    <Link {...props} to="/agents/$agentId" params={{ agentId: agent.id }} />
                  )}
                >
                  {agent.name}
                </Anchor>
              </Table.Td>
              <Table.Td>
                <AgentStatusBadge agent={agent} openAlerts={openAlerts ?? []} />
              </Table.Td>
              <Table.Td>
                {last ? (
                  <Text size="sm" c={last.status === DbSchemaRunStatus.OK ? undefined : "red"}>
                    {formatAgo(last.finishedAt)}{" "}
                    {last.status === DbSchemaRunStatus.OK ? "" : "(failed)"}
                  </Text>
                ) : (
                  <Text size="sm" c="dimmed">
                    none yet
                  </Text>
                )}
              </Table.Td>
              <Table.Td>
                {next ? (
                  next.toLocaleString()
                ) : (
                  <Code>{agent.policy?.enabled ? "?" : "paused"}</Code>
                )}
              </Table.Td>
              <Table.Td>{formatAgo(agent.lastSyncAt)}</Table.Td>
              <Table.Td>
                {agent.openAlerts ? <Text c="red">{agent.openAlerts}</Text> : "—"}
              </Table.Td>
              <Table.Td>{agent.agentVersion ?? "—"}</Table.Td>
            </Table.Tr>
          );
        })}
      </Table.Tbody>
    </Table>
  );
}
