import { createFileRoute } from "@tanstack/react-router";
import { AgentDetailPage } from "#/features/agent";

export const Route = createFileRoute("/_authed/agents/$agentId")({
  validateSearch: (search: Record<string, unknown>): { tab?: string; run?: string } => ({
    tab: typeof search.tab === "string" ? search.tab : undefined,
    run: typeof search.run === "string" ? search.run : undefined,
  }),
  component: function AgentDetailRoute() {
    const { agentId } = Route.useParams();
    const { tab, run } = Route.useSearch();
    const navigate = Route.useNavigate();
    return (
      <AgentDetailPage
        key={agentId}
        agentId={agentId}
        tab={tab}
        onTabChange={(next) => navigate({ search: { tab: next }, replace: true })}
        runId={run}
        onRunChange={(next) => navigate({ search: (prev) => ({ ...prev, run: next }) })}
      />
    );
  },
});
