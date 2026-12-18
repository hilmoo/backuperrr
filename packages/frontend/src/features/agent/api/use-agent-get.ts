import { useQuery } from "@connectrpc/connect-query";
import { AgentService } from "proto/servicesControllerV1";

export function useAgentGet(agentId: string, refetchMs = 5_000) {
  return useQuery(
    AgentService.method.agentGet,
    { agentId },
    { select: (res) => res.data, refetchInterval: refetchMs },
  );
}
