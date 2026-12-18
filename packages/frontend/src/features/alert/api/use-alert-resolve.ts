import { useMutation } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { AlertService } from "proto/servicesControllerV1";
import { alertListQueryKey } from "./use-alert-list";

export function useAlertResolve() {
  const queryClient = useQueryClient();
  return useMutation(AlertService.method.alertResolve, {
    onSuccess: () => queryClient.invalidateQueries({ queryKey: alertListQueryKey() }),
  });
}
