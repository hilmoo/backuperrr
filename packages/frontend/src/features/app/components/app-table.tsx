import { Alert, Loader, Table, Text } from "@mantine/core";
import { timestampDate } from "@bufbuild/protobuf/wkt";
import { getErrorMessage } from "#/shared/lib/errors";
import { useAppList } from "../api/use-app-list";

export function AppTable() {
  const { data: apps, isPending, error } = useAppList();

  if (isPending) {
    return <Loader />;
  }
  if (error) {
    return <Alert color="red">{getErrorMessage(error)}</Alert>;
  }
  if (!apps?.length) {
    return <Text c="dimmed">No apps yet. Register one with `backupctl app add &lt;name&gt;`.</Text>;
  }

  return (
    <Table striped>
      <Table.Thead>
        <Table.Tr>
          <Table.Th>App</Table.Th>
          <Table.Th>Schedule</Table.Th>
          <Table.Th>Policy</Table.Th>
          <Table.Th>Agent</Table.Th>
          <Table.Th>Last sync</Table.Th>
        </Table.Tr>
      </Table.Thead>
      <Table.Tbody>
        {apps.map((app) => (
          <Table.Tr key={app.id}>
            <Table.Td>{app.name}</Table.Td>
            <Table.Td>
              <code>{app.policy?.schedule}</code>
            </Table.Td>
            <Table.Td>v{app.policy?.version}</Table.Td>
            <Table.Td>{app.agentVersion ?? "never synced"}</Table.Td>
            <Table.Td>
              {app.lastSyncAt ? timestampDate(app.lastSyncAt).toLocaleString() : "—"}
            </Table.Td>
          </Table.Tr>
        ))}
      </Table.Tbody>
    </Table>
  );
}
