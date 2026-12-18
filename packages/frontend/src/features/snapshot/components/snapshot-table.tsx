import { Alert, Badge, Button, Code, Group, Loader, Table, Text, Tooltip } from "@mantine/core";
import type { SnapshotModelBase } from "proto/modelsV1";
import { getErrorMessage } from "#/shared/lib/errors";
import { formatDate, shortId, toDate } from "#/shared/lib/format";
import { useSnapshotList } from "../api/use-snapshot-list";

const SKEW_MS = 24 * 60 * 60 * 1000;

/** True when the client-chosen date is far from when the worker first saw the snapshot. */
export function isSkewed(s: SnapshotModelBase): boolean {
  const taken = toDate(s.takenAt);
  const seen = toDate(s.firstSeenAt);
  return !!taken && !!seen && Math.abs(seen.getTime() - taken.getTime()) > SKEW_MS;
}

export function SnapshotTable({
  agentId,
  onRestore,
}: {
  agentId: string;
  onRestore?: (snapshotId: string) => void;
}) {
  const { data: snaps, isPending, error } = useSnapshotList(agentId);
  if (isPending) {
    return <Loader />;
  }
  if (error) {
    return <Alert color="red">{getErrorMessage(error)}</Alert>;
  }
  if (!snaps?.length) {
    return <Text c="dimmed">The worker has not listed any snapshot for this agent yet.</Text>;
  }
  return (
    <Table striped>
      <Table.Thead>
        <Table.Tr>
          <Table.Th>ID</Table.Th>
          <Table.Th>Taken at</Table.Th>
          <Table.Th>First seen</Table.Th>
          <Table.Th>Paths</Table.Th>
          <Table.Th>Tags</Table.Th>
          {onRestore && <Table.Th />}
        </Table.Tr>
      </Table.Thead>
      <Table.Tbody>
        {snaps.map((s) => (
          <Table.Tr key={s.id} bg={isSkewed(s) ? "var(--mantine-color-orange-light)" : undefined}>
            <Table.Td>
              <Code>{shortId(s.snapshotId)}</Code>
            </Table.Td>
            <Table.Td>
              {isSkewed(s) ? (
                <Tooltip label="The snapshot's own date is far from when the worker first saw it">
                  <Text size="sm" c="orange">
                    {formatDate(s.takenAt)}
                  </Text>
                </Tooltip>
              ) : (
                formatDate(s.takenAt)
              )}
            </Table.Td>
            <Table.Td>{formatDate(s.firstSeenAt)}</Table.Td>
            <Table.Td>
              <Text size="xs" ff="monospace" lineClamp={2}>
                {s.paths.join(", ")}
              </Text>
            </Table.Td>
            <Table.Td>
              <Group gap={4}>
                {s.tags
                  .filter((t) => !t.startsWith("run:"))
                  .map((t) => (
                    <Badge key={t} size="xs" variant="outline">
                      {t}
                    </Badge>
                  ))}
              </Group>
            </Table.Td>
            {onRestore && (
              <Table.Td>
                <Button size="xs" variant="light" onClick={() => onRestore(s.snapshotId)}>
                  Restore…
                </Button>
              </Table.Td>
            )}
          </Table.Tr>
        ))}
      </Table.Tbody>
    </Table>
  );
}
