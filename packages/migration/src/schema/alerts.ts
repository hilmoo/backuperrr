import { sql } from "drizzle-orm";
import { index, integer, sqliteTable, text, uniqueIndex } from "drizzle-orm/sqlite-core";
import { createdAt, id } from "./_columns";
import { agents } from "./agents";

export const alerts = sqliteTable(
  "alerts",
  {
    ...id(),
    // Agent the alert is about. Null for system-wide alerts.
    // @format uuid
    agentId: text("agent_id").references(() => agents.id, { onDelete: "cascade" }),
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
        "enrollment_pending",
        "provisioning_failed",
        "worker_missing",
        "backup_anomaly",
        "restore_failed",
      ],
    }).notNull(),
    // Human-readable details of the latest occurrence.
    // @example "no successful run in the last 3h"
    message: text("message").notNull(),
    // How many times the condition was reported while open.
    // @example 3
    count: integer("count").notNull().default(1),
    // When the condition was last reported.
    lastSeenAt: integer("last_seen_at", { mode: "timestamp" })
      .notNull()
      .default(sql`(unixepoch())`),
    // When a notification about the open alert was last sent. Null until the first one.
    notifiedAt: integer("notified_at", { mode: "timestamp" }),
    // When the alert was resolved. Null while open.
    resolvedAt: integer("resolved_at", { mode: "timestamp" }),
    // When the resolve notification was sent. Null until then.
    resolveNotifiedAt: integer("resolve_notified_at", { mode: "timestamp" }),
    ...createdAt(),
  },
  (table) => [
    index("idx_alerts_resolved_at").on(table.resolvedAt),
    uniqueIndex("uq_alerts_open_agent_id_kind")
      .on(table.agentId, table.kind)
      .where(sql`${table.resolvedAt} IS NULL`),
  ],
);
