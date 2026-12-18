import { useMutation } from "@connectrpc/connect-query";
import { SystemService } from "proto/servicesControllerV1";

export function useSystemNotificationTest() {
  return useMutation(SystemService.method.systemNotificationTest);
}
