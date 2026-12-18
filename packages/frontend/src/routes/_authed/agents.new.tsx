import { createFileRoute } from "@tanstack/react-router";
import { AgentNewPage } from "#/features/agent";

export const Route = createFileRoute("/_authed/agents/new")({
  component: AgentNewPage,
});
