import { createFileRoute } from "@tanstack/react-router";
import { AgentDetailPage } from "#/features/agent";

export const Route = createFileRoute("/_authed/agents/$agentId")({
  component: function AgentDetailRoute() {
    const { agentId } = Route.useParams();
    return <AgentDetailPage key={agentId} agentId={agentId} />;
  },
});
