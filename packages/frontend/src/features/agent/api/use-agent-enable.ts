import { useMutation } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { AgentService } from "proto/servicesControllerV1";
import { invalidateAgents } from "./use-agent-list";

export function useAgentEnable() {
  const queryClient = useQueryClient();
  return useMutation(AgentService.method.agentEnable, {
    onSuccess: () => invalidateAgents(queryClient),
  });
}
