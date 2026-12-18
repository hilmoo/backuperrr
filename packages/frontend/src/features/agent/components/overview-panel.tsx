import { Card, Group, SimpleGrid, Stack, Text, Title } from "@mantine/core";
import { DbSchemaRunKind, DbSchemaRunStatus, type AgentModelBase } from "proto/modelsV1";
import { AlertTable } from "#/features/alert";
import { CommandList } from "#/features/command";
import { useRunList } from "#/features/run";
import { describeCron, formatBytes, formatDuration, nextCronRun } from "#/shared/lib/format";

function RecentRuns({ agentId }: { agentId: string }) {
  const { data: runs } = useRunList(agentId, DbSchemaRunKind.BACKUP, 30);
  if (!runs?.length) {
    return (
      <Text c="dimmed" size="sm">
        No backups yet.
      </Text>
    );
  }
  const failed = runs.filter((r) => r.status !== DbSchemaRunStatus.OK).length;
  const latest = runs[0];
  return (
    <Stack gap={4}>
      <Group gap={3} wrap="nowrap">
        {[...runs].reverse().map((r) => (
          <div
            key={r.id}
            title={`${r.status === DbSchemaRunStatus.OK ? "ok" : "failed"}, ${formatBytes(r.bytesAdded)} added`}
            style={{
              width: 8,
              height: 24,
              borderRadius: 2,
              background:
                r.status === DbSchemaRunStatus.OK
                  ? "var(--mantine-color-green-6)"
                  : "var(--mantine-color-red-6)",
            }}
          />
        ))}
      </Group>
      <Text size="sm" c="dimmed">
        Last {runs.length} backups, {failed} failed. Latest took {formatDuration(latest.durationMs)}{" "}
        and added {formatBytes(latest.bytesAdded)} ({latest.filesNew ?? 0} new,{" "}
        {latest.filesChanged ?? 0} changed files).
      </Text>
    </Stack>
  );
}

export function OverviewPanel({ agent }: { agent: AgentModelBase }) {
  const schedule = agent.policy?.schedule ?? "";
  const next = agent.policy?.enabled ? nextCronRun(schedule) : undefined;
  return (
    <Stack>
      <SimpleGrid cols={{ base: 1, md: 2 }}>
        <Card withBorder>
          <Title order={5} mb="xs">
            Backups
          </Title>
          <RecentRuns agentId={agent.id} />
          <Text size="sm" mt="sm">
            {agent.policy?.enabled
              ? `${describeCron(schedule) ?? schedule}; next run ${next?.toLocaleString() ?? "—"}`
              : "Scheduled backups are paused; Run now still works."}
          </Text>
        </Card>
        <Card withBorder>
          <Title order={5} mb="xs">
            Recent actions
          </Title>
          <CommandList agentId={agent.id} />
        </Card>
      </SimpleGrid>
      <Card withBorder>
        <Title order={5} mb="xs">
          Open alerts
        </Title>
        <AlertTable openOnly agentId={agent.id} />
      </Card>
    </Stack>
  );
}
