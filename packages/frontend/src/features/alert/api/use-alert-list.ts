import { createConnectQueryKey, useQuery } from "@connectrpc/connect-query";
import { AlertService } from "proto/servicesControllerV1";

const alertList = AlertService.method.alertList;

export const alertListQueryKey = () =>
  createConnectQueryKey({ schema: alertList, cardinality: "finite" });

export function useAlertList(openOnly: boolean, agentId?: string) {
  return useQuery(
    alertList,
    { openOnly, agentId },
    { select: (res) => res.data, refetchInterval: 15_000 },
  );
}
