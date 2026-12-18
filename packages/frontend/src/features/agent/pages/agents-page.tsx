import { Button, Container, Group, Title } from "@mantine/core";
import { Link } from "@tanstack/react-router";
import { AgentTable } from "../components/agent-table";

export function AgentsPage() {
  return (
    <Container size="xl" py="xl">
      <Group justify="space-between" mb="md">
        <Title order={2}>Agents</Title>
        <Button component={Link} to="/agents/new">
          New agent
        </Button>
      </Group>
      <AgentTable />
    </Container>
  );
}
