import { createFileRoute } from "@tanstack/react-router";
import { AlertsPage } from "#/features/alert";

export const Route = createFileRoute("/_authed/alerts")({
  component: AlertsPage,
});
