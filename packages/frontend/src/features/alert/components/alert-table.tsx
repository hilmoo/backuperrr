import { Alert, Anchor, Badge, Button, Code, Loader, Stack, Table, Text } from "@mantine/core";
import { notifications } from "@mantine/notifications";
import { Link } from "@tanstack/react-router";
import { DbSchemaAlertKind, DbSchemaAlertSource, type AlertModelBase } from "proto/modelsV1";
import { getErrorMessage } from "#/shared/lib/errors";
import { formatAgo, formatDate } from "#/shared/lib/format";
import { useAlertList } from "../api/use-alert-list";
import { useAlertResolve } from "../api/use-alert-resolve";

export function alertKindName(kind: DbSchemaAlertKind): string {
  return DbSchemaAlertKind[kind].toLowerCase();
}

export function AlertTable({ openOnly, agentId }: { openOnly: boolean; agentId?: string }) {
  const { data: alerts, isPending, error } = useAlertList(openOnly, agentId);
  if (isPending) {
    return <Loader />;
  }
  if (error) {
    return <Alert color="red">{getErrorMessage(error)}</Alert>;
  }
  if (!alerts?.length) {
    return <Text c="dimmed">{openOnly ? "No open alerts." : "No alerts."}</Text>;
  }
  return (
    <Table striped>
      <Table.Thead>
        <Table.Tr>
          {!agentId && <Table.Th>Agent</Table.Th>}
          <Table.Th>Kind</Table.Th>
          <Table.Th>Message</Table.Th>
          <Table.Th>First seen</Table.Th>
          <Table.Th>Last seen</Table.Th>
          <Table.Th>Count</Table.Th>
          <Table.Th>Source</Table.Th>
          <Table.Th />
        </Table.Tr>
      </Table.Thead>
      <Table.Tbody>
        {alerts.map((a) => (
          <AlertRow key={a.id} alert={a} showAgent={!agentId} />
        ))}
      </Table.Tbody>
    </Table>
  );
}

function AlertRow({ alert, showAgent }: { alert: AlertModelBase; showAgent: boolean }) {
  const resolve = useAlertResolve();
  const open = !alert.resolvedAt;
  return (
    <Table.Tr>
      {showAgent && (
        <Table.Td>
          {alert.agentId ? (
            <Anchor
              renderRoot={(props) => (
                <Link {...props} to="/agents/$agentId" params={{ agentId: alert.agentId ?? "" }} />
              )}
            >
              {alert.agentName ?? alert.agentId}
            </Anchor>
          ) : (
            <Text c="dimmed">system</Text>
          )}
        </Table.Td>
      )}
      <Table.Td>
        <Badge color={open ? "red" : "gray"} variant="light">
          {alertKindName(alert.kind)}
        </Badge>
      </Table.Td>
      <Table.Td>
        <Stack gap={4}>
          <Text size="sm">{alert.message}</Text>
          {alert.kind === DbSchemaAlertKind.SNAPSHOT_DATE_MISMATCH && open && (
            <Text size="xs" c="dimmed">
              Pruning for this agent stays stopped until the hold is cleared on the backup box:{" "}
              <Code>
                docker compose exec worker backup-worker hold clear {alert.agentName ?? "<name>"}
              </Code>
            </Text>
          )}
        </Stack>
      </Table.Td>
      <Table.Td>{formatDate(alert.createdAt)}</Table.Td>
      <Table.Td>{formatAgo(alert.lastSeenAt)}</Table.Td>
      <Table.Td>{alert.count ?? 1}</Table.Td>
      <Table.Td>{DbSchemaAlertSource[alert.source].toLowerCase()}</Table.Td>
      <Table.Td>
        {open && (
          <Button
            size="xs"
            variant="subtle"
            loading={resolve.isPending}
            onClick={() =>
              resolve.mutate(
                { alertId: alert.id },
                {
                  onError: (err) =>
                    notifications.show({ message: getErrorMessage(err), color: "red" }),
                },
              )
            }
          >
            Resolve
          </Button>
        )}
      </Table.Td>
    </Table.Tr>
  );
}
