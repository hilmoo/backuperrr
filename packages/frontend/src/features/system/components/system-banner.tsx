import { Alert, Container } from "@mantine/core";
import { useSystemStatus } from "../api/use-system-status";

/** Warns when failures could go unnoticed: no worker, or nobody to notify. */
export function SystemBanner() {
  const { data } = useSystemStatus();
  if (!data) {
    return null;
  }
  const problems: string[] = [];
  if (data.workerMissing) {
    problems.push(
      "The worker is not syncing: nothing checks, prunes, copies or provisions the repos.",
    );
  }
  if (data.notifierChannels.length === 0) {
    problems.push("No notification channel is configured: failures only show here.");
  }
  if (problems.length === 0) {
    return null;
  }
  return (
    <Container size="xl" pt="md">
      <Alert color="orange" variant="light">
        {problems.join(" ")}
      </Alert>
    </Container>
  );
}
