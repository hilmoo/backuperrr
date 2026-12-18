import { useQuery } from "@connectrpc/connect-query";
import { SnapshotService } from "proto/servicesControllerV1";

export function useSnapshotList(agentId: string, limit = 200) {
  return useQuery(
    SnapshotService.method.snapshotList,
    { agentId, limit },
    { select: (res) => res.data, refetchInterval: 10_000 },
  );
}
