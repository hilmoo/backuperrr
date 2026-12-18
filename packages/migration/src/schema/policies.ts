import { index, integer, sqliteTable, text, unique } from "drizzle-orm/sqlite-core";
import { createdAt, id } from "./_columns";
import { agents } from "./agents";

export const policies = sqliteTable(
  "policies",
  {
    ...id(),
    // Agent this policy belongs to.
    // @format uuid
    agentId: text("agent_id")
      .notNull()
      .references(() => agents.id, { onDelete: "cascade" }),
    // Increases by one on every change. The newest version is the active policy.
    // @example 8
    version: integer("version").notNull(),
    // Cron expression the agent runs backups on.
    // @example "15 * * * *"
    schedule: text("schedule").notNull(),
    // A run older than this raises a missing-backup alert.
    // @example 10800
    maxAgeSeconds: integer("max_age_seconds").notNull(),
    // Scheduled backups run only while enabled; run-now still works.
    enabled: integer("enabled", { mode: "boolean" }).notNull().default(true),
    // Retention request: keep every snapshot first seen within this many seconds. The worker never keeps less than its own minimum.
    // @example 1209600
    keepWithinSeconds: integer("keep_within_seconds"),
    // Retention request: daily snapshots to keep.
    // @example 7
    keepDaily: integer("keep_daily"),
    // Retention request: weekly snapshots to keep.
    // @example 4
    keepWeekly: integer("keep_weekly"),
    // Retention request: monthly snapshots to keep.
    // @example 12
    keepMonthly: integer("keep_monthly"),
    ...createdAt(),
  },
  (table) => [
    unique("uq_policies_agent_id_version").on(table.agentId, table.version),
    index("idx_policies_agent_id").on(table.agentId),
  ],
);
