import { useMutation } from "@connectrpc/connect-query";
import { AgentService } from "proto/servicesControllerV1";

export function useAgentRestore() {
  return useMutation(AgentService.method.agentRestore);
}
