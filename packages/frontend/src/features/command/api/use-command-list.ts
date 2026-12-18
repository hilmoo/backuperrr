import { createConnectQueryKey, useQuery } from "@connectrpc/connect-query";
import { CommandService } from "proto/servicesControllerV1";

const commandList = CommandService.method.commandList;

export const commandListQueryKey = () =>
  createConnectQueryKey({ schema: commandList, cardinality: "finite" });

export function useCommandList(agentId: string, limit = 10) {
  return useQuery(
    commandList,
    { agentId, limit },
    { select: (res) => res.data, refetchInterval: 3_000 },
  );
}
