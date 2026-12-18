import { Alert, Badge, Code, Drawer, Loader, Stack, Table, Text } from "@mantine/core";
import {
  DbSchemaRunKind,
  DbSchemaRunStatus,
  DbSchemaRunTrigger,
  type RunModelBase,
} from "proto/modelsV1";
import { getErrorMessage } from "#/shared/lib/errors";
import { formatBytes, formatDate, formatDuration, shortId } from "#/shared/lib/format";
import { useRunList } from "../api/use-run-list";

const triggerLabel: Record<DbSchemaRunTrigger, string> = {
  [DbSchemaRunTrigger.UNSPECIFIED]: "—",
  [DbSchemaRunTrigger.SCHEDULE]: "schedule",
  [DbSchemaRunTrigger.MANUAL]: "manual",
  [DbSchemaRunTrigger.RETRY]: "retry",
};

export function RunStatusBadge({ run }: { run: RunModelBase }) {
  const ok = run.status === DbSchemaRunStatus.OK;
  return (
    <Badge color={ok ? "green" : "red"} variant="light">
      {ok ? "ok" : "failed"}
    </Badge>
  );
}

export function RunTable({
  agentId,
  kind,
  selectedId,
  onSelect,
}: {
  agentId: string;
  kind?: DbSchemaRunKind;
  selectedId?: string;
  onSelect: (runId?: string) => void;
}) {
  const { data: runs, isPending, error } = useRunList(agentId, kind);
  const selected = runs?.find((run) => run.id === selectedId);

  if (isPending) {
    return <Loader />;
  }
  if (error) {
    return <Alert color="red">{getErrorMessage(error)}</Alert>;
  }
  if (!runs?.length) {
    return <Text c="dimmed">No runs yet.</Text>;
  }
  const restores = kind === DbSchemaRunKind.RESTORE;

  return (
    <>
      <Table striped highlightOnHover>
        <Table.Thead>
          <Table.Tr>
            <Table.Th>Status</Table.Th>
            {!kind && <Table.Th>Kind</Table.Th>}
            <Table.Th>Trigger</Table.Th>
            <Table.Th>Finished</Table.Th>
            <Table.Th>Duration</Table.Th>
            <Table.Th>Snapshot</Table.Th>
            {restores ? <Table.Th>Restored to</Table.Th> : <Table.Th>Data added</Table.Th>}
            <Table.Th>Error</Table.Th>
          </Table.Tr>
        </Table.Thead>
        <Table.Tbody>
          {runs.map((run) => (
            <Table.Tr key={run.id} style={{ cursor: "pointer" }} onClick={() => onSelect(run.id)}>
              <Table.Td>
                <RunStatusBadge run={run} />
              </Table.Td>
              {!kind && (
                <Table.Td>{run.kind === DbSchemaRunKind.RESTORE ? "restore" : "backup"}</Table.Td>
              )}
              <Table.Td>{triggerLabel[run.trigger]}</Table.Td>
              <Table.Td>{formatDate(run.finishedAt)}</Table.Td>
              <Table.Td>{formatDuration(run.durationMs)}</Table.Td>
              <Table.Td>
                <Code>{shortId(run.snapshotId)}</Code>
              </Table.Td>
              {restores ? (
                <Table.Td>
                  <Code>{run.restorePath ?? "—"}</Code>
                </Table.Td>
              ) : (
                <Table.Td>{formatBytes(run.bytesAdded)}</Table.Td>
              )}
              <Table.Td>
                <Text size="sm" lineClamp={1} c={run.error ? "red" : "dimmed"}>
                  {run.error ?? (run.warnings ? "warnings" : "—")}
                </Text>
              </Table.Td>
            </Table.Tr>
          ))}
        </Table.Tbody>
      </Table>
      <Drawer
        opened={!!selected}
        onClose={() => onSelect(undefined)}
        title="Run"
        position="right"
        size="lg"
      >
        {selected && <RunDetail run={selected} />}
      </Drawer>
    </>
  );
}

function RunDetail({ run }: { run: RunModelBase }) {
  return (
    <Stack>
      <RunStatusBadge run={run} />
      <Text size="sm">
        Run <Code>{run.id}</Code>
      </Text>
      <Text size="sm">
        Started {formatDate(run.startedAt)}, finished {formatDate(run.finishedAt)}
      </Text>
      {run.snapshotId && (
        <Text size="sm">
          Snapshot <Code>{run.snapshotId}</Code>
        </Text>
      )}
      {run.kind === DbSchemaRunKind.BACKUP && (
        <Text size="sm">
          {run.filesNew ?? 0} new, {run.filesChanged ?? 0} changed of {run.totalFiles ?? 0} files;{" "}
          {formatBytes(run.bytesAdded)} added, {formatBytes(run.totalBytes)} total
        </Text>
      )}
      {run.restorePath && (
        <Text size="sm">
          Restored into <Code>{run.restorePath}</Code> on the agent host
        </Text>
      )}
      {run.error && (
        <Alert color="red" title={run.failedStep ? `Failed at step ${run.failedStep}` : "Failed"}>
          <Code block>{run.error}</Code>
        </Alert>
      )}
      {run.warnings && (
        <Alert color="yellow" title="Warnings">
          <Code block>{run.warnings}</Code>
        </Alert>
      )}
    </Stack>
  );
}
