import { index, integer, sqliteTable, text, unique } from "drizzle-orm/sqlite-core";
import { createdAt, id } from "./_columns";
import { apps } from "./apps";

export const snapshots = sqliteTable(
  "snapshots",
  {
    ...id(),
    // App whose repo holds the snapshot.
    // @format uuid
    appId: text("app_id")
      .notNull()
      .references(() => apps.id, { onDelete: "cascade" }),
    // Restic snapshot ID.
    // @example "0330d98e"
    snapshotId: text("snapshot_id").notNull(),
    // Snapshot date as written by the client. Untrusted: an agent can backdate it.
    takenAt: integer("taken_at", { mode: "timestamp" }).notNull(),
    // When the worker first listed the snapshot. Retention uses this, not taken_at.
    firstSeenAt: integer("first_seen_at", { mode: "timestamp" }).notNull(),
    ...createdAt(),
  },
  (table) => [
    unique("uq_snapshots_app_id_snapshot_id").on(table.appId, table.snapshotId),
    index("idx_snapshots_app_id_first_seen_at").on(table.appId, table.firstSeenAt),
  ],
);
