# 1. Controller

The controller is the control panel: it holds agents, policies, commands, runs, snapshots and
alerts, and it sends notifications. It never holds a repo password, a gateway password or
storage credentials. It holds only token hashes and age ciphertext it cannot open.

Workflow for every change here: edit `packages/migration/src/schema` → `task gen:sql`;
edit `packages/openapi/src` → `task gen:api`; edit `packages/controller/internal/db/queries` →
`task controller:gen-sql`. Follow the `core-pattern` skill (handler → service → repository).

## 1. Rename `app` → `agent` (D4)

One agent = one repo = one gateway login = one name. Rename in one commit, before anything else,
while there is no production data:

- schema `apps` → `agents`, every `app_id` → `agent_id`;
- feature folder `features/app` → `features/agent` (the current `features/agent` is the
  agent-facing sync API; rename it `features/agentsync`);
- TypeSpec `controller/app` → `controller/agent`, `AppService` → `AgentService` in the
  controller package (the agent-facing service stays `services.agent.v1.AgentService`, so name
  the admin one `services.controller.v1.AgentAdminService` to avoid the clash);
- frontend `features/app` → `features/agent`.

## 2. Schema changes

`agents`:

| Column | Type | Notes |
|---|---|---|
| `status` | enum `pending`, `enrolled`, `ready`, `disabled` | `pending` = created, agent never seen; `enrolled` = has a public key, waiting for the worker; `ready` = credentials delivered |
| `public_key` | text, null | age X25519 recipient (`age1…`) sent by the agent on enroll |
| `key_fingerprint` | text, null | short hash of `public_key`, shown in the UI and printed by the agent |
| `enrollment_reset_at` | timestamp, null | set by the operator to allow a new public key once (agent lost its state) |
| `sealed_credentials` | blob, null | age ciphertext for the agent; cleared when the agent acknowledges it |
| `credentials_version` | integer | bumped on each provisioning, so the agent knows it has the latest |
| `hostname` | text, null | reported by the agent |
| `config_json` | text, null | sources and hooks *as reported by the agent*, shown read-only (D3) |
| `config_hash` | text, null | the agent sends its config only when the hash changes |
| `disabled_at` | timestamp, null | |

New `recovery_kits`: `agent_id`, `ciphertext` (age, sealed to the operator's key by the worker),
`created_at`, `downloaded_at`. The UI warns until it has been downloaded.

`policies`: add `enabled` (bool, default true) and optional retention *requests*
`keep_within_seconds`, `keep_daily`, `keep_weekly`, `keep_monthly`. The worker uses
`max(its minimum, request)`, so the controller can only ever ask to keep more.

`commands`:

- `type` enum becomes `run_now`, `cancel`, `restore`. Drop `send_inventory`: snapshots come from
  the worker, which is the trusted lister, and config comes with every sync.
- add `snapshot_id` (text, null; required for `restore`), `status` (`pending`, `delivered`,
  `done`, `failed`), `result` (text, null), `finished_at`.

`runs`:

- add `kind` (`backup`, `restore`), `trigger` (`schedule`, `manual`, `retry`), `command_id` (null),
  `files_new`, `files_changed`, `total_files`, `total_bytes`, `duration_ms`, `restore_path` (null).
- the stats feed anomaly detection (§8) and the UI charts.

`snapshots`: add `paths` and `tags` (JSON text) from the worker's listing, for the snapshot picker.

`alerts`:

- add `last_seen_at`, `count`, `notified_at`;
- partial unique index on `(agent_id, kind) WHERE resolved_at IS NULL`, so there is at most one open
  alert per agent and kind;
- add kinds `enrollment_pending`, `worker_missing`, `backup_anomaly`, `restore_failed`,
  `provisioning_failed`.

New `worker_state` (single row): `last_sync_at`, `version`, so the controller can alert when the
worker goes quiet.

## 3. Agent-facing API (`packages/openapi/src/agent`)

Authenticated with the agent token, as today.

**`AgentEnroll`** (new). Request: `publicKey`, `hostname`, `agentVersion`, `config`. Behaviour:

- status `pending` → store the key, set `enrolled`, open `enrollment_pending` only if the worker
  takes too long (checker, §6).
- same key again → idempotent OK (the agent retries until it gets credentials).
- different key while enrolled or ready → `FailedPrecondition`, unless `enrollment_reset_at` is
  set; then accept the key, clear the reset, set `enrolled` so the worker re-provisions.
- `disabled` → `PermissionDenied`.

**`AgentSync`** (extended):

- request adds: `configHash` (+ `config` when the hash differs from the stored one),
  `credentialsVersion` (what the agent holds), command results `[{id, status, result}]`, and
  run stats and `kind` / `trigger` / `commandId` on each run.
- response adds: `credentials {version, sealed}` when the agent's version is older than ours,
  `commands[].snapshotId`, `policy.enabled`.
- when the agent reports `credentialsVersion` equal to ours, clear `sealed_credentials`.
- drop the `app` field from the request: the token already identifies the agent. Keep it as an
  optional sanity check only if it is cheap.

## 4. Worker-facing API (`packages/openapi/src/worker`)

Replace `WorkerReport` with **`WorkerSync`**, called by the worker every minute.

Request:

- `provisioned: [{agentId, credentialsVersion, sealedCredentials, sealedRecovery}]`
- `provisionFailed: [{agentId, message}]`
- `snapshots: [...]` (as today, plus `paths`, `tags`)
- `alerts: [{agentId?, kind, message, open: bool}]`: `open=false` resolves the alert (for example
  a repo is no longer stale).
- `version`

Response:

- `provision: [{agentId, name, publicKey, credentialsVersion}]`: agents in `enrolled`.
- `agents: [{id, name, status}]`: so the worker knows which repos exist. The worker only **adds**
  repos from this list and never forgets or deletes because an agent is missing or disabled.
- `retention: [{agentId, keepWithin, keepDaily, keepWeekly, keepMonthly}]`: requests only.

Service rules: on `provisioned`, store the ciphertext, set status `ready`, insert the recovery
kit. A `provisioned` entry for an agent that is not `enrolled` is ignored and logged.

## 5. Admin API (`packages/openapi/src/controller`)

| RPC | Notes |
|---|---|
| `AgentCreate(name, schedule, maxAgeSeconds)` | Generates the token **in the controller**, stores its hash, returns `{agent, token}` once. The name must match `^[a-z0-9][a-z0-9-]{1,62}$`, since it becomes a repo folder and a login. |
| `AgentList`, `AgentGet` | `AgentGet` includes policy, reported config, key fingerprint, last run, open alerts count |
| `AgentPolicyUpdate` | schedule, max age, enabled, retention requests (validated ≥ 0) |
| `AgentRunNow`, `AgentCancel` | existing run-now, plus cancel |
| `AgentRestore(agentId, snapshotId)` | queues a `restore` command; the snapshot must belong to the agent (from `snapshots`) |
| `AgentDisable`, `AgentEnable` | disable = policy `enabled=false` + reject syncs with a clear error; data stays |
| `AgentTokenRotate` | new token, shown once; the old one stops working immediately |
| `AgentEnrollmentReset` | allows one new public key (agent lost its state dir) |
| `AgentRecoveryKitGet` / `AgentRecoveryKitMarkSaved` | returns the age ciphertext as a download |
| `RunList(agentId, kind?, limit)`, `RunGet` | |
| `CommandList(agentId)` | for the "recent actions" panel |
| `SnapshotList(agentId)` | from worker reports, newest first by `first_seen_at` |
| `AlertList(open?: bool)`, `AlertResolve(id)` | |
| `SystemStatus` | worker last sync and version, controller version, notifier configured or not |
| `NotificationTest` | sends a test message through every configured channel |

There is deliberately **no** RPC to delete an agent's data, clear a skew flag or edit sources and
hooks (D3, D5). `AgentDelete` only removes the controller row and requires the agent to be
disabled; the repo stays, and the worker keeps its minimum retention until someone deletes it on
the backup box.

## 6. Background checker

A goroutine started in `internal/app` (respects the shutdown context), every minute:

| Alert | Condition | Auto-resolve |
|---|---|---|
| `run_missing` | enabled agent in `ready`, newest ok backup run older than `max_age` | when an ok run arrives |
| `sync_missing` | `ready` agent, `last_sync_at` older than 5 min (config) | on next sync |
| `enrollment_pending` | `enrolled` for more than 15 min (worker not provisioning) | on `ready` |
| `worker_missing` | `worker_state.last_sync_at` older than 2 h | on next worker sync |

It also deletes expired sessions (`DeleteExpiredSessions` already exists), and once a month per
`ready` agent it queues a `restore` command as an **app-level restore drill**. A failed restore run
or a failed `VerifyRestore` opens `restore_failed`. The drill restores into the agent's restore
dir, so it is as safe as a manual UI restore.

## 7. Alerts and notifications

- Repository: `OpenAlert(agentId, kind, message)` = upsert into the open row (bump `count`,
  `last_seen_at`, update `message`); `ResolveAlert(agentId, kind)`. Every source (worker, checker,
  run reports) goes through these, which ends the hourly duplicates.
- A `run_failed` alert opens on a failed run and resolves on the next ok run.
- Notifier (`internal/notify`): an interface with two generic implementations, a **webhook** (POST
  JSON `{event: opened|resolved|reminder, agent, kind, message, url}`) and **SMTP**. Configured with
  env (`NOTIFY_WEBHOOK_URL`, `SMTP_*`), so no secrets go into the database. Vendor services (ntfy,
  Telegram, …) can be reached through the webhook later.
- Send on open, on resolve, and as a reminder every 24 h while open (`notified_at`). A failed
  send is logged and retried on the next checker tick. It never blocks a sync.

## 8. Ransomware signal: `backup_anomaly`

On each ok backup run, compare it with the median of the agent's last 10 ok runs:

- `files_changed + files_new` is more than 30 % of `total_files`, and more than 5 × the median; or
- `data_added` is more than 10 × the median and more than 100 MiB.

Either one opens `backup_anomaly`. Thresholds live in controller config with these defaults; tune
them later per agent if needed. The alert message tells you which snapshots predate the jump, so
you know what to restore. The worker's first-seen retention keeps those snapshots safe while you
look.

## 9. Tests

- Repository integration tests on a temp SQLite file: the sync transaction, enroll idempotency and
  key mismatch, alert upsert/resolve, provisioning hand-off, checker queries.
- Service tests: name validation, restore requires a known snapshot, retention requests reject
  negatives, `provisioned` for a non-enrolled agent is ignored.
- Handler test: an agent token cannot call admin or worker RPCs, and the reverse.

## 10. Order of work

1. §7 alert upsert + notifier + §6 checker (stops silent failures; no API break).
2. §1 rename.
3. §2 schema + §3/§4 APIs + enrollment and provisioning services.
4. §5 admin RPCs as the frontend needs them.
5. §8 anomaly.
