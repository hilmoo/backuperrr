import { Alert, Badge, Button, Card, Group, Loader, Stack, Text } from "@mantine/core";
import { notifications } from "@mantine/notifications";
import { getErrorMessage } from "#/shared/lib/errors";
import { formatAgo } from "#/shared/lib/format";
import { useSystemNotificationTest } from "../api/use-system-notification-test";
import { useSystemStatus } from "../api/use-system-status";

export function SystemPanel() {
  const { data, isPending, error } = useSystemStatus();
  const test = useSystemNotificationTest();
  if (isPending) {
    return <Loader />;
  }
  if (error || !data) {
    return <Alert color="red">{getErrorMessage(error)}</Alert>;
  }
  return (
    <Stack>
      <Card withBorder>
        <Group justify="space-between">
          <Text fw={600}>Worker</Text>
          <Badge color={data.workerMissing ? "red" : "green"}>
            {data.workerMissing ? "missing" : "syncing"}
          </Badge>
        </Group>
        <Text size="sm" c="dimmed">
          Last sync {formatAgo(data.workerLastSyncAt)}, version {data.workerVersion ?? "—"}
        </Text>
      </Card>
      <Card withBorder>
        <Text fw={600}>Controller</Text>
        <Text size="sm" c="dimmed">
          Version {data.controllerVersion}, public URL {data.publicUrl}
        </Text>
      </Card>
      <Card withBorder>
        <Group justify="space-between">
          <Text fw={600}>Notifications</Text>
          <Badge color={data.notifierChannels.length ? "green" : "orange"}>
            {data.notifierChannels.length ? data.notifierChannels.join(", ") : "none"}
          </Badge>
        </Group>
        <Text size="sm" c="dimmed" mb="sm">
          Configure NOTIFY_WEBHOOK_URL or SMTP_* on the controller.
        </Text>
        <Button
          variant="light"
          w="fit-content"
          disabled={!data.notifierChannels.length}
          loading={test.isPending}
          onClick={() =>
            test.mutate(
              {},
              {
                onSuccess: () =>
                  notifications.show({ message: "Test notification sent", color: "green" }),
                onError: (err) =>
                  notifications.show({ message: getErrorMessage(err), color: "red" }),
              },
            )
          }
        >
          Send test notification
        </Button>
      </Card>
    </Stack>
  );
}
