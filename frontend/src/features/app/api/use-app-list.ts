import { useQuery } from "@connectrpc/connect-query";
import { AppService } from "proto/servicesControllerV1";

export function useAppList() {
  return useQuery(AppService.method.appList, {}, { select: (res) => res.data });
}
