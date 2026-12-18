import { useMutation } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { AgentService } from "proto/servicesControllerV1";
import { invalidateAgents } from "./use-agent-list";

export function useAgentCreate() {
  const queryClient = useQueryClient();
  return useMutation(AgentService.method.agentCreate, {
    onSuccess: () => invalidateAgents(queryClient),
  });
}
