import { useMutation } from "@connectrpc/connect-query";
import { AgentService } from "proto/servicesControllerV1";

export function useAgentCancel() {
  return useMutation(AgentService.method.agentCancel);
}
