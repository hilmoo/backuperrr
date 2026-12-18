import { useState } from "react";
import { Alert, Button, Code, Group, Loader, Modal, Select, Stack, Text } from "@mantine/core";
import { DbSchemaCommandStatus } from "proto/modelsV1";
import { CommandStatusBadge, useCommandList } from "#/features/command";
import { useRunList } from "#/features/run";
import { useSnapshotList } from "#/features/snapshot";
import { getErrorMessage } from "#/shared/lib/errors";
import { formatDate, shortId } from "#/shared/lib/format";
import { useAgentRestore } from "../api/use-agent-restore";

/** Restores into the agent's restore directory and verifies it. Live data is never touched. */
export function RestoreDialog({
  agentId,
  opened,
  initialSnapshot,
  onClose,
}: {
  agentId: string;
  opened: boolean;
  initialSnapshot?: string;
  onClose: () => void;
}) {
  return (
    <Modal opened={opened} onClose={onClose} title="Restore a snapshot" size="lg">
      {opened && <RestoreForm agentId={agentId} initialSnapshot={initialSnapshot} />}
    </Modal>
  );
}

function RestoreForm({ agentId, initialSnapshot }: { agentId: string; initialSnapshot?: string }) {
  const snaps = useSnapshotList(agentId);
  const restore = useAgentRestore();
  const [snapshot, setSnapshot] = useState<string | null>(initialSnapshot ?? null);
  const [commandId, setCommandId] = useState<string>();

  if (snaps.isPending) {
    return <Loader />;
  }
  const options = (snaps.data ?? []).map((s) => ({
    value: s.snapshotId,
    label: `${shortId(s.snapshotId)}  first seen ${formatDate(s.firstSeenAt)}`,
  }));
  const chosen = snapshot ?? options[0]?.value ?? null;

  if (commandId) {
    return <RestoreProgress agentId={agentId} commandId={commandId} snapshotId={chosen ?? ""} />;
  }
  return (
    <Stack>
      <Text size="sm">
        The agent restores into its restore directory on the host and checks the result. Live data
        is not touched.
      </Text>
      {restore.isError && (
        <Alert color="red" variant="light">
          {getErrorMessage(restore.error)}
        </Alert>
      )}
      <Select label="Snapshot" data={options} value={chosen} onChange={setSnapshot} searchable />
      <Button
        w="fit-content"
        disabled={!chosen}
        loading={restore.isPending}
        onClick={() =>
          chosen &&
          restore.mutate(
            { agentId, snapshotId: chosen },
            { onSuccess: (res) => res.data && setCommandId(res.data.commandId) },
          )
        }
      >
        Restore
      </Button>
    </Stack>
  );
}

function RestoreProgress({
  agentId,
  commandId,
  snapshotId,
}: {
  agentId: string;
  commandId: string;
  snapshotId: string;
}) {
  const { data: commands } = useCommandList(agentId);
  const { data: runs } = useRunList(agentId);
  const command = commands?.find((c) => c.id === commandId);
  const run = runs?.find((r) => r.commandId === commandId);
  const finished =
    command?.status === DbSchemaCommandStatus.DONE ||
    command?.status === DbSchemaCommandStatus.FAILED;

  return (
    <Stack>
      <Group>
        <Text size="sm">Restore command</Text>
        {command ? <CommandStatusBadge command={command} /> : <Loader size="xs" />}
      </Group>
      {!finished && (
        <Text size="sm" c="dimmed">
          The agent picks it up on its next sync, then restores.
        </Text>
      )}
      {run?.restorePath && (
        <Text size="sm">
          Restored into <Code>{run.restorePath}</Code> on the agent host.
        </Text>
      )}
      {run?.error && (
        <Alert color="red" title="Restore or verification failed">
          <Code block>{run.error}</Code>
        </Alert>
      )}
      {finished && command?.status === DbSchemaCommandStatus.DONE && (
        <Alert color="green" variant="light" title="Verified">
          <Stack gap="xs">
            <Text size="sm">
              To put this snapshot back into the live locations, run on the host:
            </Text>
            <Code block>backup-agent restore --snapshot {snapshotId} --in-place</Code>
          </Stack>
        </Alert>
      )}
    </Stack>
  );
}
