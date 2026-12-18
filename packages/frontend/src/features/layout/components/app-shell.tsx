import { Avatar, Badge, Box, Button, Container, Group, Text } from "@mantine/core";
import { Link, Outlet, useNavigate } from "@tanstack/react-router";
import { useAlertList } from "#/features/alert";
import { useAuthLogout } from "#/features/auth";
import { SystemBanner } from "#/features/system";

function NavLink({
  to,
  label,
  badge,
}: {
  to: "/" | "/alerts" | "/system";
  label: string;
  badge?: number;
}) {
  return (
    <Button
      component={Link}
      to={to}
      variant="subtle"
      color="gray"
      activeOptions={{ exact: to === "/" }}
      activeProps={{
        "data-active": true,
        style: { color: "var(--mantine-color-text)", fontWeight: 700 },
      }}
      rightSection={
        badge ? (
          <Badge size="xs" color="red" circle>
            {badge}
          </Badge>
        ) : undefined
      }
    >
      {label}
    </Button>
  );
}

/** The signed-in chrome: navigation, the system banner and the current page. */
export function AppShell() {
  const navigate = useNavigate();
  const logout = useAuthLogout();
  const { data: openAlerts } = useAlertList(true);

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
            <Group gap="lg">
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
              <Group gap={4}>
                <NavLink to="/" label="Agents" />
                <NavLink to="/alerts" label="Alerts" badge={openAlerts?.length} />
                <NavLink to="/system" label="System" />
              </Group>
            </Group>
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
      <SystemBanner />
      <main>
        <Outlet />
      </main>
    </Box>
  );
}
