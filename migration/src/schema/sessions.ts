import { index, integer, sqliteTable, text } from "drizzle-orm/sqlite-core";
import { createdAt, id } from "./_columns";

export const sessions = sqliteTable(
  "sessions",
  {
    ...id(),
    // Hash of the admin session token.
    tokenHash: text("token_hash").notNull().unique(),
    // User agent of the client that created the session.
    userAgent: text("user_agent"),
    // IP address of the client that created the session.
    ipAddress: text("ip_address"),
    // When the session expires.
    expiresAt: integer("expires_at", { mode: "timestamp" }).notNull(),
    ...createdAt(),
  },
  (table) => [index("idx_sessions_expires_at").on(table.expiresAt)],
);
