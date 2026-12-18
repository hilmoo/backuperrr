import type { ReactNode } from "react";
import { Container, Paper, Text, Title } from "@mantine/core";

interface AuthLayoutProps {
  title: string;
  subtitle: string;
  children: ReactNode;
}

export function AuthLayout({ title, subtitle, children }: AuthLayoutProps) {
  return (
    <Container size={420} my={80}>
      <Title ta="center">{title}</Title>
      <Text c="dimmed" size="sm" ta="center" mt={5}>
        {subtitle}
      </Text>
      <Paper withBorder shadow="sm" p={30} mt={30} radius="md">
        {children}
      </Paper>
    </Container>
  );
}
