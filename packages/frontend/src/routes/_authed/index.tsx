import { createFileRoute } from "@tanstack/react-router";
import { AgentsPage } from "#/features/agent";

export const Route = createFileRoute("/_authed/")({
  component: AgentsPage,
});
