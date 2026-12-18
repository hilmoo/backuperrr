import { useMutation } from "@connectrpc/connect-query";
import { AgentService } from "proto/servicesControllerV1";

export function useAgentTokenRotate() {
  return useMutation(AgentService.method.agentTokenRotate);
}
