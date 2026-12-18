import { index, integer, sqliteTable, text } from "drizzle-orm/sqlite-core";
import { createdAt, id } from "./_columns";
import { apps } from "./apps";

export const alerts = sqliteTable(
  "alerts",
  {
    ...id(),
    // App the alert is about. Null for system-wide alerts.
    // @format uuid
    appId: text("app_id").references(() => apps.id, { onDelete: "cascade" }),
    // Part of the system that raised the alert.
    source: text("source", { enum: ["controller", "worker", "agent"] }).notNull(),
    // What went wrong.
    kind: text("kind", {
      enum: [
        "run_failed",
        "run_missing",
        "sync_missing",
        "repo_stale",
        "snapshot_date_mismatch",
        "prune_failed",
        "check_failed",
        "copy_failed",
        "wal_chain_broken",
      ],
    }).notNull(),
    // Human-readable details.
    // @example "no successful run in the last 3h"
    message: text("message").notNull(),
    // When the alert was resolved. Null while open.
    resolvedAt: integer("resolved_at", { mode: "timestamp" }),
    ...createdAt(),
  },
  (table) => [index("idx_alerts_resolved_at").on(table.resolvedAt)],
);
