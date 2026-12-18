import { Container, Title } from "@mantine/core";
import { AppTable } from "#/features/app";
import { AppShell } from "#/features/layout";

export function HomePage() {
  return (
    <AppShell>
      <Container size="lg" py="xl">
        <Title order={2} mb="md">
          Apps
        </Title>
        <AppTable />
      </Container>
    </AppShell>
  );
}
