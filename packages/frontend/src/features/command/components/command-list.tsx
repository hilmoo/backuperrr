import { Alert, Badge, Group, Loader, Stack, Text } from "@mantine/core";
import { DbSchemaCommandStatus, DbSchemaCommandType, type CommandModelBase } from "proto/modelsV1";
import { getErrorMessage } from "#/shared/lib/errors";
import { formatAgo, shortId } from "#/shared/lib/format";
import { useCommandList } from "../api/use-command-list";

const typeLabel: Record<DbSchemaCommandType, string> = {
  [DbSchemaCommandType.UNSPECIFIED]: "—",
  [DbSchemaCommandType.RUN_NOW]: "Run now",
  [DbSchemaCommandType.CANCEL]: "Cancel",
  [DbSchemaCommandType.RESTORE]: "Restore",
};

const statusColor: Record<DbSchemaCommandStatus, string> = {
  [DbSchemaCommandStatus.UNSPECIFIED]: "gray",
  [DbSchemaCommandStatus.PENDING]: "gray",
  [DbSchemaCommandStatus.DELIVERED]: "blue",
  [DbSchemaCommandStatus.DONE]: "green",
  [DbSchemaCommandStatus.FAILED]: "red",
};

export function CommandStatusBadge({ command }: { command: CommandModelBase }) {
  return (
    <Badge color={statusColor[command.status]} variant="light">
      {DbSchemaCommandStatus[command.status].toLowerCase()}
    </Badge>
  );
}

export function CommandList({ agentId }: { agentId: string }) {
  const { data: commands, isPending, error } = useCommandList(agentId);
  if (isPending) {
    return <Loader size="sm" />;
  }
  if (error) {
    return <Alert color="red">{getErrorMessage(error)}</Alert>;
  }
  if (!commands?.length) {
    return (
      <Text c="dimmed" size="sm">
        No actions yet.
      </Text>
    );
  }
  return (
    <Stack gap="xs">
      {commands.map((c) => (
        <Group key={c.id} justify="space-between" wrap="nowrap">
          <Text size="sm">
            {typeLabel[c.type]}
            {c.snapshotId && ` ${shortId(c.snapshotId)}`}
            <Text span c="dimmed" size="xs">
              {" "}
              {formatAgo(c.createdAt)}
            </Text>
          </Text>
          <Group gap="xs" wrap="nowrap">
            {c.result && (
              <Text size="xs" c="dimmed" lineClamp={1} maw={220}>
                {c.result}
              </Text>
            )}
            <CommandStatusBadge command={c} />
          </Group>
        </Group>
      ))}
    </Stack>
  );
}
