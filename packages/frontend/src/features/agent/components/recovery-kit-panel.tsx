import { Alert, Button, Code, Stack, Text } from "@mantine/core";
import { notifications } from "@mantine/notifications";
import { DbSchemaAgentStatus, type AgentModelBase } from "proto/modelsV1";
import { getErrorMessage } from "#/shared/lib/errors";
import { formatDate } from "#/shared/lib/format";
import { useAgentRecoveryKitGet } from "../api/use-agent-recovery-kit-get";
import { useAgentRecoveryKitMarkSaved } from "../api/use-agent-recovery-kit-mark-saved";

function download(filename: string, content: string) {
  const url = URL.createObjectURL(new Blob([content], { type: "application/octet-stream" }));
  const a = document.createElement("a");
  a.href = url;
  a.download = filename;
  a.click();
  URL.revokeObjectURL(url);
}

function isProvisioned(agent: AgentModelBase): boolean {
  return (agent.credentialsVersion ?? 0) > 0 || agent.status === DbSchemaAgentStatus.READY;
}

export function RecoveryKitDownloadButton({ agent }: { agent: AgentModelBase }) {
  const kit = useAgentRecoveryKitGet(agent.id, isProvisioned(agent));
  const markSaved = useAgentRecoveryKitMarkSaved();

  if (kit.error) {
    return <Alert color="red">{getErrorMessage(kit.error)}</Alert>;
  }
  return (
    <Button
      w="fit-content"
      disabled={!kit.data}
      loading={kit.isPending || markSaved.isPending}
      onClick={() => {
        if (!kit.data) {
          return;
        }
        download(`${agent.name}-recovery.age`, kit.data.ciphertext);
        markSaved.mutate(
          { agentId: agent.id },
          {
            onError: (err) => notifications.show({ message: getErrorMessage(err), color: "red" }),
          },
        );
      }}
    >
      Download recovery kit
    </Button>
  );
}

export function RecoveryKitPanel({ agent }: { agent: AgentModelBase }) {
  const kit = useAgentRecoveryKitGet(agent.id, isProvisioned(agent));

  if (!isProvisioned(agent)) {
    return (
      <Text c="dimmed">The recovery kit appears once the worker has provisioned this agent.</Text>
    );
  }
  return (
    <Stack>
      {agent.recoveryKitPending && (
        <Alert color="orange" variant="light">
          Download the recovery kit and keep it offline, not in an app this system backs up.
        </Alert>
      )}
      <Text size="sm">
        Encrypted to the operator&apos;s age key. Open it on your own machine with{" "}
        <Code>backupctl recovery open {agent.name}-recovery.age --identity operator.key</Code>.
      </Text>
      <Text size="sm">
        To restore this agent on a new machine, use Restore → On a new machine; it builds the
        command.
      </Text>
      {kit.data?.downloadedAt && (
        <Text size="sm" c="dimmed">
          Last saved {formatDate(kit.data.downloadedAt)}
        </Text>
      )}
      <RecoveryKitDownloadButton agent={agent} />
    </Stack>
  );
}
