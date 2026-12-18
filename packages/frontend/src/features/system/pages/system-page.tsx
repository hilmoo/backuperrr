import { Container, Title } from "@mantine/core";
import { SystemPanel } from "../components/system-panel";

export function SystemPage() {
  return (
    <Container size="md" py="xl">
      <Title order={2} mb="md">
        System
      </Title>
      <SystemPanel />
    </Container>
  );
}
