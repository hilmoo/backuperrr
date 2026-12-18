import { useMutation } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { AgentService } from "proto/servicesControllerV1";
import { invalidateAgents } from "./use-agent-list";

export function useAgentRecoveryKitMarkSaved() {
  const queryClient = useQueryClient();
  return useMutation(AgentService.method.agentRecoveryKitMarkSaved, {
    onSuccess: () => invalidateAgents(queryClient),
  });
}
