import { useState } from "react";
import { Container, Group, SegmentedControl, Title } from "@mantine/core";
import { AlertTable } from "../components/alert-table";

export function AlertsPage() {
  const [filter, setFilter] = useState("open");
  return (
    <Container size="xl" py="xl">
      <Group justify="space-between" mb="md">
        <Title order={2}>Alerts</Title>
        <SegmentedControl
          value={filter}
          onChange={setFilter}
          data={[
            { label: "Open", value: "open" },
            { label: "All", value: "all" },
          ]}
        />
      </Group>
      <AlertTable openOnly={filter === "open"} />
    </Container>
  );
}
