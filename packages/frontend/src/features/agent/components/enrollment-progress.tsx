import { Alert, Button, Code, Loader, Stack, Stepper, Text } from "@mantine/core";
import { notifications } from "@mantine/notifications";
import { DbSchemaAgentStatus } from "proto/modelsV1";
import { getErrorMessage } from "#/shared/lib/errors";
import { useAgentGet } from "../api/use-agent-get";
import { useAgentRunNow } from "../api/use-agent-run-now";
import { RecoveryKitPanel } from "./recovery-kit-panel";

const stepOf: Record<DbSchemaAgentStatus, number> = {
  [DbSchemaAgentStatus.UNSPECIFIED]: 0,
  [DbSchemaAgentStatus.PENDING]: 0,
  [DbSchemaAgentStatus.ENROLLED]: 1,
  [DbSchemaAgentStatus.READY]: 3,
  [DbSchemaAgentStatus.DISABLED]: 0,
};

/** Follows a new agent from first contact to ready, then offers the first backup. */
export function EnrollmentProgress({ agentId }: { agentId: string }) {
  const { data: agent, error } = useAgentGet(agentId, 3_000);
  const runNow = useAgentRunNow();
  if (error) {
    return <Alert color="red">{getErrorMessage(error)}</Alert>;
  }
  if (!agent) {
    return <Loader />;
  }
  const step = stepOf[agent.status];
  return (
    <Stack>
      <Stepper active={step} orientation="vertical" size="sm">
        <Stepper.Step
          label="Waiting for the agent"
          description="Start it with the token; it enrolls on its first sync"
          loading={step === 0}
        />
        <Stepper.Step
          label="Enrolled"
          description={
            agent.keyFingerprint ? (
              <Text size="sm" span>
                Key fingerprint <Code>{agent.keyFingerprint}</Code>: check it matches the
                agent&apos;s log
              </Text>
            ) : undefined
          }
        />
        <Stepper.Step
          label="Provisioning"
          description="The worker creates the repo and seals the credentials"
          loading={step === 1}
        />
        <Stepper.Step label="Ready" description="Backups run on schedule" />
      </Stepper>
      {agent.status === DbSchemaAgentStatus.READY && (
        <>
          <Button
            w="fit-content"
            loading={runNow.isPending}
            onClick={() =>
              runNow.mutate(
                { agentId },
                {
                  onSuccess: () =>
                    notifications.show({ message: "First backup requested", color: "green" }),
                  onError: (err) =>
                    notifications.show({ message: getErrorMessage(err), color: "red" }),
                },
              )
            }
          >
            Run first backup now
          </Button>
          <RecoveryKitPanel agent={agent} />
        </>
      )}
    </Stack>
  );
}
