import { index, integer, sqliteTable, text, unique } from "drizzle-orm/sqlite-core";
import { createdAt, id } from "./_columns";
import { apps } from "./apps";

export const policies = sqliteTable(
  "policies",
  {
    ...id(),
    // App this policy belongs to.
    // @format uuid
    appId: text("app_id")
      .notNull()
      .references(() => apps.id, { onDelete: "cascade" }),
    // Increases by one on every change. The newest version is the active policy.
    // @example 8
    version: integer("version").notNull(),
    // Cron expression the agent runs backups on.
    // @example "15 * * * *"
    schedule: text("schedule").notNull(),
    // A run older than this raises a missing-backup alert.
    // @example 10800
    maxAgeSeconds: integer("max_age_seconds").notNull(),
    ...createdAt(),
  },
  (table) => [
    unique("uq_policies_app_id_version").on(table.appId, table.version),
    index("idx_policies_app_id").on(table.appId),
  ],
);
