CREATE TABLE `alerts` (
	`id` text PRIMARY KEY,
	`app_id` text,
	`source` text NOT NULL,
	`kind` text NOT NULL,
	`message` text NOT NULL,
	`resolved_at` integer,
	`created_at` integer DEFAULT (unixepoch()) NOT NULL,
	CONSTRAINT `fk_alerts_app_id_apps_id_fk` FOREIGN KEY (`app_id`) REFERENCES `apps`(`id`) ON DELETE CASCADE
);
--> statement-breakpoint
CREATE TABLE `apps` (
	`id` text PRIMARY KEY,
	`name` text NOT NULL UNIQUE,
	`token_hash` text NOT NULL UNIQUE,
	`agent_version` text,
	`last_sync_at` integer,
	`created_at` integer DEFAULT (unixepoch()) NOT NULL
);
--> statement-breakpoint
CREATE TABLE `commands` (
	`id` text PRIMARY KEY,
	`app_id` text NOT NULL,
	`type` text NOT NULL,
	`delivered_at` integer,
	`created_at` integer DEFAULT (unixepoch()) NOT NULL,
	CONSTRAINT `fk_commands_app_id_apps_id_fk` FOREIGN KEY (`app_id`) REFERENCES `apps`(`id`) ON DELETE CASCADE
);
--> statement-breakpoint
CREATE TABLE `policies` (
	`id` text PRIMARY KEY,
	`app_id` text NOT NULL,
	`version` integer NOT NULL,
	`schedule` text NOT NULL,
	`max_age_seconds` integer NOT NULL,
	`created_at` integer DEFAULT (unixepoch()) NOT NULL,
	CONSTRAINT `fk_policies_app_id_apps_id_fk` FOREIGN KEY (`app_id`) REFERENCES `apps`(`id`) ON DELETE CASCADE,
	CONSTRAINT `uq_policies_app_id_version` UNIQUE(`app_id`,`version`)
);
--> statement-breakpoint
CREATE TABLE `runs` (
	`id` text PRIMARY KEY,
	`app_id` text NOT NULL,
	`status` text NOT NULL,
	`snapshot_id` text,
	`bytes_added` integer,
	`error` text,
	`started_at` integer NOT NULL,
	`finished_at` integer NOT NULL,
	`received_at` integer DEFAULT (unixepoch()) NOT NULL,
	CONSTRAINT `fk_runs_app_id_apps_id_fk` FOREIGN KEY (`app_id`) REFERENCES `apps`(`id`) ON DELETE CASCADE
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
	`app_id` text NOT NULL,
	`snapshot_id` text NOT NULL,
	`taken_at` integer NOT NULL,
	`first_seen_at` integer NOT NULL,
	`created_at` integer DEFAULT (unixepoch()) NOT NULL,
	CONSTRAINT `fk_snapshots_app_id_apps_id_fk` FOREIGN KEY (`app_id`) REFERENCES `apps`(`id`) ON DELETE CASCADE,
	CONSTRAINT `uq_snapshots_app_id_snapshot_id` UNIQUE(`app_id`,`snapshot_id`)
);
--> statement-breakpoint
CREATE INDEX `idx_alerts_resolved_at` ON `alerts` (`resolved_at`);--> statement-breakpoint
CREATE INDEX `idx_commands_app_id_delivered_at` ON `commands` (`app_id`,`delivered_at`);--> statement-breakpoint
CREATE INDEX `idx_policies_app_id` ON `policies` (`app_id`);--> statement-breakpoint
CREATE INDEX `idx_runs_app_id_finished_at` ON `runs` (`app_id`,`finished_at`);--> statement-breakpoint
CREATE INDEX `idx_sessions_expires_at` ON `sessions` (`expires_at`);--> statement-breakpoint
CREATE INDEX `idx_snapshots_app_id_first_seen_at` ON `snapshots` (`app_id`,`first_seen_at`);