import { index, integer, sqliteTable, text } from "drizzle-orm/sqlite-core";
import { createdAt, id } from "./_columns";
import { agents } from "./agents";

export const commands = sqliteTable(
  "commands",
  {
    ...id(),
    // Agent that receives the command.
    // @format uuid
    agentId: text("agent_id")
      .notNull()
      .references(() => agents.id, { onDelete: "cascade" }),
    // What the agent should do. The list is fixed so the controller can never run arbitrary code.
    type: text("type", { enum: ["run_now", "cancel", "restore"] }).notNull(),
    // Snapshot to restore. Set only for restore.
    // @example "0330d98e"
    snapshotId: text("snapshot_id"),
    // pending: not yet handed out. delivered: in a sync reply. done or failed: reported back by the agent.
    status: text("status", { enum: ["pending", "delivered", "done", "failed"] })
      .notNull()
      .default("pending"),
    // What the agent reported, e.g. the run ID or why it refused.
    // @example "busy"
    result: text("result"),
    // When the command was handed to the agent in a sync reply. Null while pending.
    deliveredAt: integer("delivered_at", { mode: "timestamp" }),
    // When the agent reported the result. Null until then.
    finishedAt: integer("finished_at", { mode: "timestamp" }),
    ...createdAt(),
  },
  (table) => [
    index("idx_commands_agent_id_status").on(table.agentId, table.status),
    index("idx_commands_agent_id_created_at").on(table.agentId, table.createdAt),
  ],
);
