import { useMutation } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { AgentService } from "proto/servicesControllerV1";
import { invalidateAgents } from "./use-agent-list";

export function useAgentEnrollmentReset() {
  const queryClient = useQueryClient();
  return useMutation(AgentService.method.agentEnrollmentReset, {
    onSuccess: () => invalidateAgents(queryClient),
  });
}
