CREATE TABLE `agents` (
	`id` text PRIMARY KEY,
	`name` text NOT NULL UNIQUE,
	`token_hash` text NOT NULL UNIQUE,
	`status` text DEFAULT 'pending' NOT NULL,
	`public_key` text,
	`key_fingerprint` text,
	`enrolled_at` integer,
	`ready_at` integer,
	`enrollment_reset_at` integer,
	`sealed_credentials` text,
	`credentials_version` integer DEFAULT 0 NOT NULL,
	`hostname` text,
	`agent_version` text,
	`config_json` text,
	`config_hash` text,
	`config_changed_at` integer,
	`last_sync_at` integer,
	`disabled_at` integer,
	`created_at` integer DEFAULT (unixepoch()) NOT NULL
);
--> statement-breakpoint
CREATE TABLE `alerts` (
	`id` text PRIMARY KEY,
	`agent_id` text,
	`source` text NOT NULL,
	`kind` text NOT NULL,
	`message` text NOT NULL,
	`count` integer DEFAULT 1 NOT NULL,
	`last_seen_at` integer DEFAULT (unixepoch()) NOT NULL,
	`notified_at` integer,
	`resolved_at` integer,
	`resolve_notified_at` integer,
	`created_at` integer DEFAULT (unixepoch()) NOT NULL,
	CONSTRAINT `fk_alerts_agent_id_agents_id_fk` FOREIGN KEY (`agent_id`) REFERENCES `agents`(`id`) ON DELETE CASCADE
);
--> statement-breakpoint
CREATE TABLE `commands` (
	`id` text PRIMARY KEY,
	`agent_id` text NOT NULL,
	`type` text NOT NULL,
	`snapshot_id` text,
	`status` text DEFAULT 'pending' NOT NULL,
	`result` text,
	`delivered_at` integer,
	`finished_at` integer,
	`created_at` integer DEFAULT (unixepoch()) NOT NULL,
	CONSTRAINT `fk_commands_agent_id_agents_id_fk` FOREIGN KEY (`agent_id`) REFERENCES `agents`(`id`) ON DELETE CASCADE
);
--> statement-breakpoint
CREATE TABLE `policies` (
	`id` text PRIMARY KEY,
	`agent_id` text NOT NULL,
	`version` integer NOT NULL,
	`schedule` text NOT NULL,
	`max_age_seconds` integer NOT NULL,
	`enabled` integer DEFAULT true NOT NULL,
	`keep_within_seconds` integer,
	`keep_daily` integer,
	`keep_weekly` integer,
	`keep_monthly` integer,
	`created_at` integer DEFAULT (unixepoch()) NOT NULL,
	CONSTRAINT `fk_policies_agent_id_agents_id_fk` FOREIGN KEY (`agent_id`) REFERENCES `agents`(`id`) ON DELETE CASCADE,
	CONSTRAINT `uq_policies_agent_id_version` UNIQUE(`agent_id`,`version`)
);
--> statement-breakpoint
CREATE TABLE `recovery_kits` (
	`id` text PRIMARY KEY,
	`agent_id` text NOT NULL,
	`ciphertext` text NOT NULL,
	`credentials_version` integer NOT NULL,
	`downloaded_at` integer,
	`created_at` integer DEFAULT (unixepoch()) NOT NULL,
	CONSTRAINT `fk_recovery_kits_agent_id_agents_id_fk` FOREIGN KEY (`agent_id`) REFERENCES `agents`(`id`) ON DELETE CASCADE
);
--> statement-breakpoint
CREATE TABLE `runs` (
	`id` text PRIMARY KEY,
	`agent_id` text NOT NULL,
	`kind` text NOT NULL,
	`trigger` text NOT NULL,
	`command_id` text,
	`status` text NOT NULL,
	`failed_step` text,
	`snapshot_id` text,
	`bytes_added` integer,
	`files_new` integer,
	`files_changed` integer,
	`total_files` integer,
	`total_bytes` integer,
	`duration_ms` integer,
	`restore_path` text,
	`error` text,
	`warnings` text,
	`started_at` integer NOT NULL,
	`finished_at` integer NOT NULL,
	`received_at` integer DEFAULT (unixepoch()) NOT NULL,
	CONSTRAINT `fk_runs_agent_id_agents_id_fk` FOREIGN KEY (`agent_id`) REFERENCES `agents`(`id`) ON DELETE CASCADE
);
--> statement-breakpoint
CREATE TABLE `sessions` (
	`id` text PRIMARY KEY,
	`token_hash` text NOT NULL UNIQUE,
	`user_agent` text,
	`ip_address` text,
	`expires_at` integer NOT NULL,
	`created_at` integer DEFAULT (unixepoch()) NOT NULL
);
--> statement-breakpoint
CREATE TABLE `snapshots` (
	`id` text PRIMARY KEY,
	`agent_id` text NOT NULL,
	`snapshot_id` text NOT NULL,
	`taken_at` integer NOT NULL,
	`first_seen_at` integer NOT NULL,
	`paths_json` text DEFAULT '[]' NOT NULL,
	`tags_json` text DEFAULT '[]' NOT NULL,
	`created_at` integer DEFAULT (unixepoch()) NOT NULL,
	CONSTRAINT `fk_snapshots_agent_id_agents_id_fk` FOREIGN KEY (`agent_id`) REFERENCES `agents`(`id`) ON DELETE CASCADE,
	CONSTRAINT `uq_snapshots_agent_id_snapshot_id` UNIQUE(`agent_id`,`snapshot_id`)
);
--> statement-breakpoint
CREATE TABLE `worker_state` (
	`id` integer PRIMARY KEY,
	`last_sync_at` integer NOT NULL,
	`version` text NOT NULL
);
--> statement-breakpoint
CREATE INDEX `idx_alerts_resolved_at` ON `alerts` (`resolved_at`);--> statement-breakpoint
CREATE UNIQUE INDEX `uq_alerts_open_agent_id_kind` ON `alerts` (`agent_id`,`kind`) WHERE "alerts"."resolved_at" IS NULL;--> statement-breakpoint
CREATE INDEX `idx_commands_agent_id_status` ON `commands` (`agent_id`,`status`);--> statement-breakpoint
CREATE INDEX `idx_commands_agent_id_created_at` ON `commands` (`agent_id`,`created_at`);--> statement-breakpoint
CREATE INDEX `idx_policies_agent_id` ON `policies` (`agent_id`);--> statement-breakpoint
CREATE INDEX `idx_recovery_kits_agent_id` ON `recovery_kits` (`agent_id`);--> statement-breakpoint
CREATE INDEX `idx_runs_agent_id_finished_at` ON `runs` (`agent_id`,`finished_at`);--> statement-breakpoint
CREATE INDEX `idx_runs_agent_id_kind_status` ON `runs` (`agent_id`,`kind`,`status`);--> statement-breakpoint
CREATE INDEX `idx_sessions_expires_at` ON `sessions` (`expires_at`);--> statement-breakpoint
CREATE INDEX `idx_snapshots_agent_id_first_seen_at` ON `snapshots` (`agent_id`,`first_seen_at`);