import { useQuery } from "@connectrpc/connect-query";
import { SystemService } from "proto/servicesControllerV1";

export function useSystemStatus() {
  return useQuery(
    SystemService.method.systemStatus,
    {},
    { select: (res) => res.data, refetchInterval: 60_000 },
  );
}
