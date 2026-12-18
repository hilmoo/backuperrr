import { index, integer, sqliteTable, text } from "drizzle-orm/sqlite-core";
import { createdAt, id } from "./_columns";
import { apps } from "./apps";

export const commands = sqliteTable(
  "commands",
  {
    ...id(),
    // App whose agent receives the command.
    // @format uuid
    appId: text("app_id")
      .notNull()
      .references(() => apps.id, { onDelete: "cascade" }),
    // What the agent should do. The list is fixed so the controller can never run arbitrary code.
    type: text("type", { enum: ["run_now", "cancel", "send_inventory"] }).notNull(),
    // When the command was handed to the agent in a sync reply. Null while pending.
    deliveredAt: integer("delivered_at", { mode: "timestamp" }),
    ...createdAt(),
  },
  (table) => [index("idx_commands_app_id_delivered_at").on(table.appId, table.deliveredAt)],
);
