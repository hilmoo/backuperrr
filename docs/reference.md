# Reference

## `agent.yaml`

Decoded strictly: an unknown field is an error. Paths must be absolute. `${VAR}` in hook and
command arguments expands from the environment and the run variables below; the copy sent to the
controller keeps the unexpanded text, so secrets from the environment stay on the host.

```yaml
schedule: "15 * * * *"   # used until the controller sends a valid policy
restore_dir: /restore    # UI restores land here; must not overlap any source path
keep_restores: 1         # restore folders kept (default 1)

sources:                 # backed up together, in this order, into one snapshot
  - name: db
    driver: sqlite
    sqlite: { path: /data/app.sqlite3 }
  - name: files
    driver: files
    files:
      paths: [/data/uploads, /data/config.json]
      excludes: ["*.tmp", /data/cache]
  - name: dump
    driver: command
    command:
      backup: ["pg_dump", "-Fc", "-Z0", "-f", "${BACKUP_STAGING}/db.dump"]
      verify: ["pg_restore", "--list", "${BACKUP_STAGING}/db.dump"]
      verify_restore: ["pg_restore", "--list", "${BACKUP_RESTORED}/db.dump"]
      restore: ["pg_restore", "--clean", "-d", "app", "${BACKUP_RESTORED}/db.dump"]
      timeout: 30m

hooks:                   # argv only, no shell; optional timeout per hook (default 5m)
  pre_backup:   [{ run: ["/usr/local/bin/app-maintenance", "on"], timeout: 30s }]
  post_backup:  [{ run: ["/usr/local/bin/app-maintenance", "off"] }]   # always runs
  on_failure:   []
  pre_restore:  []       # in-place restores only
  post_restore: []
```

| Driver | Backup | Restore |
|---|---|---|
| `files` | reads the paths as they are; `Validate` checks they open | checks the restored paths exist; in place: copy beside the original, swap in with renames |
| `sqlite` | SQLite online backup API into staging; if the read-only open fails (app stopped), a plain copy that fails if a WAL file exists or appears; `PRAGMA integrity_check` | `integrity_check` on the restored copy; in place: move it into place and remove old `-wal`/`-shm` |
| `command` | runs `backup` with `BACKUP_STAGING`, then `verify` | optional `verify_restore`; in place runs `restore` with `BACKUP_RESTORED` |

Run variables: `BACKUP_RUN_ID`, `BACKUP_STAGING` (the source's staging folder),
`BACKUP_STAGING_ROOT`, `BACKUP_SNAPSHOT_ID` and `BACKUP_RESTORED` (restore root, or the source's
restored staging folder for the command driver).

A new driver implements `lifecycle.Source` (`packages/agent/internal/lifecycle/source.go`),
embedding `lifecycle.Base` for the methods it does not need, and is registered in
`packages/agent/cmd/main.go`.

## Lifecycle order

| Backup step | On error |
|---|---|
| 1. `Validate` every source | fail at `validate`; only the hooks in step 5 run |
| 2. `pre_backup` hooks | fail at `pre_backup`; step 5 runs |
| 3. per source: empty staging, `PreBackup`, `Verify` | fail at `prepare` / `verify`; step 5 runs for sources whose `PreBackup` started |
| 4. one `restic backup` | fail at `backup` |
| 5. `PostBackup` in reverse order, `post_backup` hooks, `on_failure` hooks on failure | warnings only |

| Restore step | On error |
|---|---|
| 1. `restic restore` into `<restore_dir>/<run id>` | fail at `restore` |
| 2. `VerifyRestore` per source | fail at `verify_restore` |
| 3. in place only: `pre_restore` hooks, `PreRestore` + `PostRestore` per source, `post_restore` hooks | fail at `in_place` |

## Agent states

| Status | Meaning |
|---|---|
| `pending` | created; the agent never enrolled |
| `enrolled` | the controller has its public key; waiting for the worker |
| `ready` | credentials delivered; backups run |
| `disabled` | syncs refused; data kept |

## Alert kinds

| Kind | Raised by | Resolves when |
|---|---|---|
| `run_failed` | controller, on a failed backup report | the next ok backup |
| `restore_failed` | controller, on a failed restore or drill | the next ok restore |
| `backup_anomaly` | controller, on a backup far above the recent median | by hand |
| `run_missing` | checker | an ok backup arrives |
| `sync_missing` | checker | the agent syncs |
| `enrollment_pending` | checker | the agent is provisioned |
| `worker_missing` | checker | the worker syncs |
| `provisioning_failed` | worker | provisioning succeeds |
| `repo_stale` | worker | a new snapshot appears |
| `snapshot_date_mismatch` | worker (repo on hold) | `backup-worker hold clear <name>` |
| `prune_failed`, `check_failed`, `copy_failed` | worker jobs and drills | the job succeeds |

## Configuration

**Controller** (environment): `DATABASE_URL`, `SECRET`, `ADMIN_PASSWORD`, `ADMIN_TOKEN`,
`WORKER_TOKEN`, `PUBLIC_URL`, `LISTEN_ADDR`, `APP_ENV=production` (enforces strong distinct
secrets), `MIGRATE_ON_START`.
Notifications: `NOTIFY_WEBHOOK_URL`, `SMTP_HOST`, `SMTP_PORT` (587), `SMTP_USERNAME`,
`SMTP_PASSWORD`, `SMTP_FROM`, `SMTP_TO` (comma separated).
Checker: `CHECK_INTERVAL` (1m), `CHECK_SYNC_MISSING_AFTER` (5m),
`CHECK_ENROLLMENT_PENDING_AFTER` (15m), `CHECK_WORKER_MISSING_AFTER` (2h),
`CHECK_REMINDER_INTERVAL` (24h), `CHECK_DRILL_INTERVAL` (720h; 0 turns drills off).
Anomaly: `ANOMALY_HISTORY` (10), `ANOMALY_MIN_HISTORY` (3), `ANOMALY_CHANGED_RATIO` (0.3),
`ANOMALY_CHANGED_FACTOR` (5), `ANOMALY_ADDED_FACTOR` (10), `ANOMALY_ADDED_MIN_BYTES` (100 MiB).

**Agent** (environment): `AGENT_CONTROLLER_URL`, `AGENT_TOKEN`, `AGENT_CONFIG`
(`/etc/backup-agent/agent.yaml`), `AGENT_STATE_DIR` (`/state`), `AGENT_STAGING_DIR`
(`/staging`), `AGENT_SYNC_INTERVAL` (30s), `AGENT_RETRY_LOCK` (2h), `AGENT_RETRY_BACKOFF`
(`5m,15m,45m`), `RESTIC_BINARY`, `LOG_LEVEL`. Setting `RESTIC_REPOSITORY` and
`RESTIC_PASSWORD(_FILE)` switches to manual mode: no enrollment.

State directory: `identity.age`, `credentials.json`, `policy.json`, `agent.json`, `queue/`,
`results/`, `restic-cache/`, `agent.lock`, `run.lock`. Keep it private (0700) and persistent.

**Worker**: environment `WORKER_CONFIG`, `WORKER_CONTROLLER_URL`, `WORKER_TOKEN`,
`WORKER_SYNC_INTERVAL` (1m), `WORKER_SCRATCH_DIR`, `RESTIC_BINARY`; the YAML file is documented
in [`deploy/backup-box/worker/config.example.yaml`](../deploy/backup-box/worker/config.example.yaml).

## Commands

| Command | Runs on | Does |
|---|---|---|
| `backup-agent run` | agent host | the daemon |
| `backup-agent backup` | agent host | one backup now |
| `backup-agent restore --snapshot <id\|latest> [--source <name>] [--in-place] [--yes]` | agent host | restore into the restore dir, or over live data |
| `backup-agent snapshots`, `fingerprint`, `check-config` | agent host | list snapshots, print the key fingerprint, validate `agent.yaml` |
| `backup-worker run` | backup box | the daemon |
| `backup-worker repo list` / `repo delete <name> --confirm <name>` | backup box | list repos; delete a repo and its copy (the only deletion outside retention) |
| `backup-worker hold list` / `hold clear <name>` | backup box | show holds; mark the suspicious snapshots reviewed and let pruning run |
| `backup-worker adopt <name> --repository … --password-file …` | backup box | take over a repo made by hand, its snapshots as trusted baseline |
| `backup-worker provision retry <name>` | backup box | run the remaining provisioning steps now |
| `backupctl keygen --out <file> [--pub <file>]` | laptop | create an operator or worker age key |
| `backupctl agent create <name>` | laptop | the UI wizard's first step, for scripts |
| `backupctl recovery open <kit> --identity <operator.key>` | laptop | decrypt a recovery kit and print restic commands |
