import { index, integer, sqliteTable, text, unique } from "drizzle-orm/sqlite-core";
import { createdAt, id } from "./_columns";
import { agents } from "./agents";

export const snapshots = sqliteTable(
  "snapshots",
  {
    ...id(),
    // Agent whose repo holds the snapshot.
    // @format uuid
    agentId: text("agent_id")
      .notNull()
      .references(() => agents.id, { onDelete: "cascade" }),
    // Restic snapshot ID.
    // @example "0330d98e"
    snapshotId: text("snapshot_id").notNull(),
    // Snapshot date as written by the client. Untrusted: an agent can backdate it.
    takenAt: integer("taken_at", { mode: "timestamp" }).notNull(),
    // When the worker first listed the snapshot. Retention uses this, not taken_at.
    firstSeenAt: integer("first_seen_at", { mode: "timestamp" }).notNull(),
    // Paths in the snapshot, JSON array.
    // @example "[\"/data\"]"
    pathsJson: text("paths_json").notNull().default("[]"),
    // Tags on the snapshot, JSON array.
    // @example "[\"agent:vaultwarden\"]"
    tagsJson: text("tags_json").notNull().default("[]"),
    ...createdAt(),
  },
  (table) => [
    unique("uq_snapshots_agent_id_snapshot_id").on(table.agentId, table.snapshotId),
    index("idx_snapshots_agent_id_first_seen_at").on(table.agentId, table.firstSeenAt),
  ],
);
