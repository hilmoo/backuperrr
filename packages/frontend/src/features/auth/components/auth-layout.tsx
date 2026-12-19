import type { ReactNode } from "react";
import { Container, Image, Paper, Text, Title } from "@mantine/core";

interface AuthLayoutProps {
  title: string;
  subtitle: string;
  children: ReactNode;
}

export function AuthLayout({ title, subtitle, children }: AuthLayoutProps) {
  return (
    <Container size={420} my={80}>
      <Image src="/logo-dark.svg" alt="" w={56} h={56} mx="auto" mb="md" />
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
