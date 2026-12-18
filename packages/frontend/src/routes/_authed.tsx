import { createFileRoute } from "@tanstack/react-router";
import { requireAuth } from "#/features/auth";
import { AppShell } from "#/features/layout";

export const Route = createFileRoute("/_authed")({
  beforeLoad: requireAuth,
  component: AppShell,
});
