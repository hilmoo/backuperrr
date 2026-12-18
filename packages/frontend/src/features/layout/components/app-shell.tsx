import type { ReactNode } from "react";
import { Avatar, Box, Button, Container, Group, Text } from "@mantine/core";
import { Link, useNavigate } from "@tanstack/react-router";
import { useAuthLogout } from "#/features/auth";

export function AppShell({ children }: { children: ReactNode }) {
  const navigate = useNavigate();
  const logout = useAuthLogout();

  return (
    <Box mih="100vh">
      <Box
        component="header"
        h={60}
        px="md"
        style={{
          position: "sticky",
          top: 0,
          zIndex: 100,
          borderBottom: "1px solid var(--mantine-color-default-border)",
          background: "var(--mantine-color-body)",
        }}
      >
        <Container size="xl" h="100%" px={0}>
          <Group h="100%" justify="space-between">
            <Link to="/" style={{ textDecoration: "none", color: "inherit" }}>
              <Group gap="xs">
                <Avatar radius="md" color="blue" variant="filled" size={30}>
                  B
                </Avatar>
                <Text fw={700} size="lg">
                  backuperrr
                </Text>
              </Group>
            </Link>
            <Button
              variant="subtle"
              color="red"
              loading={logout.isPending}
              onClick={() => logout.mutate({}, { onSuccess: () => navigate({ to: "/login" }) })}
            >
              Sign out
            </Button>
          </Group>
        </Container>
      </Box>
      <main>{children}</main>
    </Box>
  );
}
