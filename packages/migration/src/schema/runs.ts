import { index, integer, sqliteTable, text } from "drizzle-orm/sqlite-core";
import { sql } from "drizzle-orm";
import { agents } from "./agents";

export const runs = sqliteTable(
  "runs",
  {
    // Run identifier chosen by the agent, so a resent report is a duplicate.
    // @format uuid
    id: text("id").primaryKey(),
    // Agent that ran it.
    // @format uuid
    agentId: text("agent_id")
      .notNull()
      .references(() => agents.id, { onDelete: "cascade" }),
    // Backup or restore.
    kind: text("kind", { enum: ["backup", "restore"] }).notNull(),
    // What started the run.
    trigger: text("trigger", { enum: ["schedule", "manual", "retry"] }).notNull(),
    // Command that started the run. Null for scheduled runs.
    // @format uuid
    commandId: text("command_id"),
    // Outcome of the run.
    status: text("status", { enum: ["ok", "failed"] }).notNull(),
    // Lifecycle step that failed. Null when the run succeeded.
    failedStep: text("failed_step", {
      enum: [
        "validate",
        "pre_backup",
        "prepare",
        "verify",
        "backup",
        "restore",
        "verify_restore",
        "in_place",
      ],
    }),
    // Restic snapshot the run created or restored.
    // @example "0330d98e"
    snapshotId: text("snapshot_id"),
    // New data restic added to the repo.
    // @example 41233
    bytesAdded: integer("bytes_added"),
    // Files restic saw for the first time.
    // @example 12
    filesNew: integer("files_new"),
    // Files that changed since the parent snapshot.
    // @example 3
    filesChanged: integer("files_changed"),
    // Files in the snapshot.
    // @example 1200
    totalFiles: integer("total_files"),
    // Bytes in the snapshot.
    // @example 52428800
    totalBytes: integer("total_bytes"),
    // How long the run took.
    // @example 8123
    durationMs: integer("duration_ms"),
    // Where a restore run wrote its files on the agent host.
    // @example "/restore/01937b4e-6f1a-7c3e-9d2b-4a5f6e7d8c9b"
    restorePath: text("restore_path"),
    // Why the run failed, with the tail of hook output. Null when it succeeded.
    error: text("error"),
    // Non-fatal problems, such as a failed post-backup hook after a good backup.
    warnings: text("warnings"),
    // When the agent started the run.
    startedAt: integer("started_at", { mode: "timestamp" }).notNull(),
    // When the agent finished the run.
    finishedAt: integer("finished_at", { mode: "timestamp" }).notNull(),
    // When the controller received the report.
    receivedAt: integer("received_at", { mode: "timestamp" })
      .notNull()
      .default(sql`(unixepoch())`),
  },
  (table) => [
    index("idx_runs_agent_id_finished_at").on(table.agentId, table.finishedAt),
    index("idx_runs_agent_id_kind_status").on(table.agentId, table.kind, table.status),
  ],
);
