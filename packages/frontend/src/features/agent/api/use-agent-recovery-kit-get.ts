import { useQuery } from "@connectrpc/connect-query";
import { AgentService } from "proto/servicesControllerV1";

export function useAgentRecoveryKitGet(agentId: string, enabled: boolean) {
  return useQuery(
    AgentService.method.agentRecoveryKitGet,
    { agentId },
    { select: (res) => res.data, enabled },
  );
}
