import { Button, Code, Group, Stack, Text, Title, Tooltip } from "@mantine/core";
import { notifications } from "@mantine/notifications";
import { DbSchemaAgentStatus, type AgentModelBase } from "proto/modelsV1";
import { useAlertList } from "#/features/alert";
import { getErrorMessage } from "#/shared/lib/errors";
import { formatAgo } from "#/shared/lib/format";
import { useAgentCancel } from "../api/use-agent-cancel";
import { useAgentRunNow } from "../api/use-agent-run-now";
import { AgentStatusBadge } from "./status-badge";

export function AgentHeader({
  agent,
  onRestore,
}: {
  agent: AgentModelBase;
  onRestore: () => void;
}) {
  const { data: openAlerts } = useAlertList(true);
  const runNow = useAgentRunNow();
  const cancel = useAgentCancel();
  const disabled = agent.status === DbSchemaAgentStatus.DISABLED;
  const ready = agent.status === DbSchemaAgentStatus.READY;
  const notify = (message: string) => ({
    onSuccess: () => notifications.show({ message, color: "green" }),
    onError: (err: unknown) => notifications.show({ message: getErrorMessage(err), color: "red" }),
  });

  return (
    <Group justify="space-between" align="flex-start">
      <Stack gap={4}>
        <Group>
          <Title order={2}>{agent.name}</Title>
          <AgentStatusBadge agent={agent} openAlerts={openAlerts ?? []} />
        </Group>
        <Text size="sm" c="dimmed">
          {agent.hostname ?? "no host yet"} · version {agent.agentVersion ?? "—"} · last sync{" "}
          {formatAgo(agent.lastSyncAt)}
          {agent.keyFingerprint && (
            <>
              {" "}
              · key <Code>{agent.keyFingerprint}</Code>
            </>
          )}
        </Text>
      </Stack>
      <Group>
        <Button
          disabled={disabled}
          loading={runNow.isPending}
          onClick={() => runNow.mutate({ agentId: agent.id }, notify("Backup requested"))}
        >
          Run now
        </Button>
        <Tooltip label="Stops the backup or restore in progress, if any">
          <Button
            variant="default"
            disabled={disabled}
            loading={cancel.isPending}
            onClick={() => cancel.mutate({ agentId: agent.id }, notify("Cancel requested"))}
          >
            Cancel
          </Button>
        </Tooltip>
        <Button variant="light" disabled={!ready} onClick={onRestore}>
          Restore…
        </Button>
      </Group>
    </Group>
  );
}
