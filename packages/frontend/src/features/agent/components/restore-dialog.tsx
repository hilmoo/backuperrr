import { useState, type ReactNode } from "react";
import {
  Alert,
  Button,
  Code,
  Group,
  List,
  Loader,
  Modal,
  MultiSelect,
  SegmentedControl,
  Select,
  Stack,
  Tabs,
  Text,
} from "@mantine/core";
import {
  DbSchemaCommandStatus,
  DbSchemaRunKind,
  DbSchemaRunStatus,
  type AgentModelBase,
} from "proto/modelsV1";
import { CommandStatusBadge, useCommandList } from "#/features/command";
import { useRunList } from "#/features/run";
import { useSnapshotList } from "#/features/snapshot";
import { useSystemStatus } from "#/features/system";
import { Snippet } from "#/shared/components/snippet";
import { getErrorMessage } from "#/shared/lib/errors";
import { formatDate, shortId } from "#/shared/lib/format";
import { useAgentRestore } from "../api/use-agent-restore";
import {
  agentImageFor,
  FALLBACK_AGENT_IMAGE,
  recoverCommand,
  reportedSources,
  type RecoverRepo,
  type RecoverTarget,
} from "../recover-command";
import { RecoveryKitDownloadButton } from "./recovery-kit-panel";

export function RestoreDialog({
  agent,
  opened,
  initialSnapshot,
  onClose,
}: {
  agent: AgentModelBase;
  opened: boolean;
  initialSnapshot?: string;
  onClose: () => void;
}) {
  return (
    <Modal opened={opened} onClose={onClose} title="Restore a snapshot" size="xl">
      {opened && <RestoreBody agent={agent} initialSnapshot={initialSnapshot} />}
    </Modal>
  );
}

function RestoreBody({
  agent,
  initialSnapshot,
}: {
  agent: AgentModelBase;
  initialSnapshot?: string;
}) {
  const snaps = useSnapshotList(agent.id);
  const backups = useRunList(agent.id, DbSchemaRunKind.BACKUP);
  const [snapshot, setSnapshot] = useState<string | null>(initialSnapshot ?? null);

  if (snaps.isPending) {
    return <Loader />;
  }
  const options = (snaps.data ?? []).map((s) => ({
    value: s.snapshotId,
    label: `${shortId(s.snapshotId)}  first seen ${formatDate(s.firstSeenAt)}`,
  }));
  const chosen = snapshot ?? options[0]?.value ?? null;
  const known = new Set(options.map((o) => o.value));
  const awaitingWorker = (backups.data ?? []).filter(
    (r) => r.status === DbSchemaRunStatus.OK && r.snapshotId && !known.has(r.snapshotId),
  );
  const picker = (
    <Select label="Snapshot" data={options} value={chosen} onChange={setSnapshot} searchable />
  );

  return (
    <Stack>
      {awaitingWorker.length > 0 && (
        <Alert color="blue" variant="light">
          {awaitingWorker.length === 1
            ? "The latest backup is not restorable yet."
            : `${awaitingWorker.length} recent backups are not restorable yet.`}{" "}
          The worker lists the repository itself before a snapshot can be restored, which can take a
          few minutes.
        </Alert>
      )}
      <Tabs defaultValue="agent">
        <Tabs.List>
          <Tabs.Tab value="agent">On this agent</Tabs.Tab>
          <Tabs.Tab value="new-machine">On a new machine</Tabs.Tab>
        </Tabs.List>
        <Tabs.Panel value="agent" pt="md">
          <RestoreForm agentId={agent.id} snapshotId={chosen} picker={picker} />
        </Tabs.Panel>
        <Tabs.Panel value="new-machine" pt="md">
          <NewMachineForm agent={agent} snapshotId={chosen} picker={picker} />
        </Tabs.Panel>
      </Tabs>
    </Stack>
  );
}

function RestoreForm({
  agentId,
  snapshotId,
  picker,
}: {
  agentId: string;
  snapshotId: string | null;
  picker: ReactNode;
}) {
  const restore = useAgentRestore();
  const [commandId, setCommandId] = useState<string>();

  if (commandId) {
    return (
      <RestoreProgress agentId={agentId} commandId={commandId} snapshotId={snapshotId ?? ""} />
    );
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
      {picker}
      <Button
        w="fit-content"
        disabled={!snapshotId}
        loading={restore.isPending}
        onClick={() =>
          snapshotId &&
          restore.mutate(
            { agentId, snapshotId },
            { onSuccess: (res) => res.data && setCommandId(res.data.commandId) },
          )
        }
      >
        Restore
      </Button>
    </Stack>
  );
}

function NewMachineForm({
  agent,
  snapshotId,
  picker,
}: {
  agent: AgentModelBase;
  snapshotId: string | null;
  picker: ReactNode;
}) {
  const { data: system } = useSystemStatus();
  const [target, setTarget] = useState<RecoverTarget>("in-place");
  const [repo, setRepo] = useState<RecoverRepo>("gateway");
  const [sources, setSources] = useState<string[]>([]);
  const reported = reportedSources(agent.configJson);
  const sourceNames = reported.map((s) => s.name);
  const image = agentImageFor(
    reported.filter((s) => sources.length === 0 || sources.includes(s.name)).map((s) => s.driver),
    system?.agentImage ?? FALLBACK_AGENT_IMAGE,
  );

  return (
    <Stack>
      <Text size="sm">
        Restores through the agent&apos;s drivers on a machine with only Docker, without the old
        host or this controller. Each source is verified before live data is replaced.
      </Text>
      {picker}
      <SegmentedControl
        value={target}
        onChange={(v) => setTarget(v as RecoverTarget)}
        data={[
          { value: "in-place", label: "In place on this host" },
          { value: "folder", label: "Into a folder" },
        ]}
      />
      <Select
        label="Repository"
        value={repo}
        onChange={(v) => v && setRepo(v as RecoverRepo)}
        allowDeselect={false}
        data={[
          { value: "gateway", label: "Gateway (backup box)" },
          { value: "storage", label: "Storage, directly (needs an rclone remote)" },
          { value: "copy", label: "Off-site copy (needs an rclone remote)" },
        ]}
      />
      {sourceNames.length > 0 && (
        <MultiSelect
          label="Sources"
          placeholder="All sources"
          data={sourceNames}
          value={sources}
          onChange={setSources}
          clearable
        />
      )}
      <List type="ordered" size="sm" spacing="xs">
        <List.Item>
          Download the recovery kit into the folder you run the command from.
          <br />
          <RecoveryKitDownloadButton agent={agent} />
        </List.Item>
        <List.Item>
          Put the operator key there as <Code>operator.key</Code>.
        </List.Item>
        <List.Item>Run the command below.</List.Item>
        <List.Item>
          Check the plan it prints (every path it replaces, every command it runs), then type{" "}
          <Code>yes</Code>.
        </List.Item>
      </List>
      {snapshotId ? (
        <Snippet
          code={recoverCommand({
            name: agent.name,
            image: image.image,
            snapshotId,
            target,
            repo,
            sources,
          })}
        />
      ) : (
        <Text c="dimmed">No restorable snapshot yet.</Text>
      )}
      {image.warning && (
        <Text size="xs" c="yellow">
          {image.warning}
        </Text>
      )}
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
