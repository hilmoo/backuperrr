import { useState } from "react";
import { Alert, Button, Card, Code, CopyButton, Group, Stack, Text, Title } from "@mantine/core";
import { modals } from "@mantine/modals";
import { notifications } from "@mantine/notifications";
import { DbSchemaAgentStatus, type AgentModelBase } from "proto/modelsV1";
import { getErrorMessage } from "#/shared/lib/errors";
import { useAgentDelete } from "../api/use-agent-delete";
import { useAgentDisable } from "../api/use-agent-disable";
import { useAgentEnable } from "../api/use-agent-enable";
import { useAgentEnrollmentReset } from "../api/use-agent-enrollment-reset";
import { useAgentTokenRotate } from "../api/use-agent-token-rotate";
import { RecoveryKitPanel } from "./recovery-kit-panel";

const onError = (err: unknown) =>
  notifications.show({ message: getErrorMessage(err), color: "red" });

function TokenRotate({ agent }: { agent: AgentModelBase }) {
  const rotate = useAgentTokenRotate();
  const [token, setToken] = useState<string>();
  return (
    <Card withBorder>
      <Title order={5}>Agent token</Title>
      <Text size="sm" c="dimmed" mb="sm">
        A new token replaces the old one at once; update AGENT_TOKEN on the host.
      </Text>
      {token ? (
        <Stack gap="xs">
          <Alert color="yellow" variant="light">
            Shown once. Save it now.
          </Alert>
          <Code block>{token}</Code>
          <CopyButton value={token}>
            {({ copied, copy }) => (
              <Button size="xs" variant="light" w="fit-content" onClick={copy}>
                {copied ? "Copied" : "Copy"}
              </Button>
            )}
          </CopyButton>
        </Stack>
      ) : (
        <Button
          variant="default"
          w="fit-content"
          loading={rotate.isPending}
          onClick={() =>
            modals.openConfirmModal({
              title: "Rotate token?",
              children: <Text size="sm">The agent stops syncing until it has the new token.</Text>,
              labels: { confirm: "Rotate", cancel: "Keep" },
              onConfirm: () =>
                rotate.mutate(
                  { agentId: agent.id },
                  { onSuccess: (res) => setToken(res.data?.token), onError },
                ),
            })
          }
        >
          Rotate token
        </Button>
      )}
    </Card>
  );
}

export function SettingsPanel({
  agent,
  onDeleted,
}: {
  agent: AgentModelBase;
  onDeleted: () => void;
}) {
  const reset = useAgentEnrollmentReset();
  const disable = useAgentDisable();
  const enable = useAgentEnable();
  const remove = useAgentDelete();
  const disabled = agent.status === DbSchemaAgentStatus.DISABLED;

  return (
    <Stack maw={720}>
      <TokenRotate agent={agent} />
      <Card withBorder>
        <Title order={5}>Enrollment</Title>
        <Text size="sm" c="dimmed" mb="sm">
          Use this when the agent lost its state directory and made a new key. It allows one new
          key; the worker then adds a repo key for it. The old key keeps working until you replace
          the repo.
        </Text>
        {agent.enrollmentResetAt ? (
          <Text size="sm">Reset allowed: the next new key the agent sends is accepted.</Text>
        ) : (
          <Button
            variant="default"
            w="fit-content"
            loading={reset.isPending}
            onClick={() => reset.mutate({ agentId: agent.id }, { onError })}
          >
            Reset enrollment
          </Button>
        )}
      </Card>
      <Card withBorder>
        <Title order={5} mb="sm">
          Recovery kit
        </Title>
        <RecoveryKitPanel agent={agent} />
      </Card>
      <Card withBorder>
        <Title order={5}>{disabled ? "Enable" : "Disable"}</Title>
        <Text size="sm" c="dimmed" mb="sm">
          A disabled agent cannot sync and runs no scheduled backups. Its repo and snapshots stay.
        </Text>
        <Group>
          {disabled ? (
            <Button
              loading={enable.isPending}
              onClick={() => enable.mutate({ agentId: agent.id }, { onError })}
            >
              Enable
            </Button>
          ) : (
            <Button
              color="orange"
              variant="light"
              loading={disable.isPending}
              onClick={() => disable.mutate({ agentId: agent.id }, { onError })}
            >
              Disable
            </Button>
          )}
          <Button
            color="red"
            variant="subtle"
            disabled={!disabled}
            loading={remove.isPending}
            onClick={() =>
              modals.openConfirmModal({
                title: `Delete ${agent.name} from the controller?`,
                children: (
                  <Text size="sm">
                    The repo is kept on storage and the worker keeps its minimum retention. Delete
                    the data on the backup box with{" "}
                    <Code>backup-worker repo delete {agent.name}</Code>.
                  </Text>
                ),
                labels: { confirm: "Delete", cancel: "Keep" },
                confirmProps: { color: "red" },
                onConfirm: () =>
                  remove.mutate({ agentId: agent.id }, { onSuccess: onDeleted, onError }),
              })
            }
          >
            Delete from controller
          </Button>
        </Group>
      </Card>
    </Stack>
  );
}
