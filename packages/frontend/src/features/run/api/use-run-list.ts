import { createConnectQueryKey, useQuery } from "@connectrpc/connect-query";
import type { DbSchemaRunKind } from "proto/modelsV1";
import { RunService } from "proto/servicesControllerV1";

const runList = RunService.method.runList;

export const runListQueryKey = () =>
  createConnectQueryKey({ schema: runList, cardinality: "finite" });

export function useRunList(agentId: string, kind?: DbSchemaRunKind, limit = 50) {
  return useQuery(
    runList,
    { agentId, kind, limit },
    { select: (res) => res.data, refetchInterval: 10_000 },
  );
}
