import { Alert, Code, Stack, Text } from "@mantine/core";
import type { AgentModelBase } from "proto/modelsV1";
import { formatDate } from "#/shared/lib/format";

function pretty(json: string): string {
  try {
    return JSON.stringify(JSON.parse(json), null, 2);
  } catch {
    return json;
  }
}

export function ConfigPanel({ agent }: { agent: AgentModelBase }) {
  return (
    <Stack>
      <Alert variant="light">
        Edit agent.yaml on the host; the controller can&apos;t change what an agent reads or runs.
      </Alert>
      {agent.configJson ? (
        <>
          <Text size="sm" c="dimmed">
            Hash <Code>{agent.configHash?.slice(0, 16)}</Code>, last changed{" "}
            {formatDate(agent.configChangedAt)}
          </Text>
          <Code block>{pretty(agent.configJson)}</Code>
        </>
      ) : (
        <Text c="dimmed">The agent has not reported its config yet.</Text>
      )}
    </Stack>
  );
}
