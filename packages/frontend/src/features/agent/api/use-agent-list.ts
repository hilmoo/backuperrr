import { createConnectQueryKey, useQuery } from "@connectrpc/connect-query";
import type { QueryClient } from "@tanstack/react-query";
import { AgentService } from "proto/servicesControllerV1";

const agentList = AgentService.method.agentList;
const agentGet = AgentService.method.agentGet;

export const agentListQueryKey = () =>
  createConnectQueryKey({ schema: agentList, cardinality: "finite" });
export const agentGetQueryKey = () =>
  createConnectQueryKey({ schema: agentGet, cardinality: "finite" });

/** Refreshes every cached view of agents after a change to one of them. */
export async function invalidateAgents(queryClient: QueryClient) {
  await Promise.all([
    queryClient.invalidateQueries({ queryKey: agentListQueryKey() }),
    queryClient.invalidateQueries({ queryKey: agentGetQueryKey() }),
  ]);
}

export function useAgentList() {
  return useQuery(agentList, {}, { select: (res) => res.data, refetchInterval: 15_000 });
}
