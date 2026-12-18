# 3. Agent

One binary, `backup-agent`, runs on any host or container next to the data it backs up. It needs
only `AGENT_CONTROLLER_URL`, `AGENT_TOKEN`, a persistent private state dir and a local
`agent.yaml`. Everything else (repo URL, gateway login, repo password) arrives through
enrollment (D1).

What does not change from the design doc: the agent owns the clock, opens every connection
itself, accepts only a fixed list of commands, and decides *what* to read and run from its local
config only (D3).

## 1. Enrollment and credentials

State dir layout (`AGENT_STATE_DIR`, default `/state`, mode 0700):

```
identity.age        age X25519 private key, created on first start, 0600
credentials.json    {version, repository, password}, written after provisioning, 0600
policy.json         last policy (exists today)
queue/              run and command reports not yet acknowledged (exists today)
restic-cache/       RESTIC_CACHE_DIR
agent.lock          flock: one agent process per state dir
```

Start-up:

1. Take the `agent.lock` flock, or exit with a clear message.
2. Load or create `identity.age`. Log `key fingerprint: ab12…cd34` on every start.
3. **Manual mode:** if `RESTIC_REPOSITORY` and `RESTIC_PASSWORD(_FILE)` are set, skip enrollment
   (repos made by hand or by `backupctl`).
4. Otherwise, without `credentials.json`: call `AgentEnroll(publicKey, hostname, version, config)`
   with backoff (5 s → 5 min) until it succeeds. Keep syncing. Scheduled runs log "waiting for
   provisioning" and are skipped.
5. When a sync reply carries `credentials`: decrypt with the identity, check the repo opens
   (`restic cat config`), write `credentials.json` atomically, then report `credentialsVersion` on
   the next sync. A bundle that fails to decrypt or open is logged and not acknowledged, so the
   controller keeps it and the problem shows up as `enrollment_pending`.
6. If the controller answers `FailedPrecondition` (key mismatch), log the fingerprint and say:
   "reset enrollment for this agent in the UI".

Package layout: `internal/enroll` (identity, enroll loop, decrypt), using `filippo.io/age`.

## 2. Local config: `agent.yaml` (replaces `manifest.yaml`)

```yaml
# Used until the controller sends a policy, and whenever the cached one is invalid.
schedule: "15 * * * *"
# UI-triggered restores go here; must not overlap any source path.
restore_dir: /restore
keep_restores: 1

sources:            # backed up together, in this order, into one snapshot
  - name: db
    driver: sqlite
    sqlite: { path: /data/app.sqlite3 }
  - name: files
    driver: files
    files:
      paths: [/data/uploads, /data/config.json]
      excludes: ["*.tmp", "/data/cache"]
  - name: dump
    driver: command
    command:
      backup: ["pg_dump", "-Fc", "-Z0", "-f", "${BACKUP_STAGING}/db.dump"]
      verify: ["pg_restore", "--list", "${BACKUP_STAGING}/db.dump"]
      restore: ["pg_restore", "--clean", "-d", "app", "${BACKUP_RESTORED}/db.dump"]

hooks:              # argv only, no shell; each has an optional timeout (default 5m)
  pre_backup:   [{ run: ["/usr/local/bin/app-maintenance", "on"], timeout: 30s }]
  post_backup:  [{ run: ["/usr/local/bin/app-maintenance", "off"] }]   # always runs
  on_failure:   []
  pre_restore:  []
  post_restore: []
```

- The agent name comes from the controller (enroll reply / sync), not from this file. The
  `app:` field goes away.
- Strict decoding (`KnownFields`), as today. Each `driver:` decodes its own section through a
  registry: `driver.Register("files", files.New)`.
- `${VAR}` in argv expands from the process environment and the `BACKUP_*` run variables. The
  *reported* config keeps the unexpanded text, so secrets from env never reach the controller.
- On sync, send `configHash` (SHA-256 of the canonical JSON) and the config itself when the hash
  changed. The UI shows it read-only.

## 3. Lifecycle spec (the driver contract)

```go
package lifecycle

// Source is one thing an agent backs up. Embed Base and override only what you need.
type Source interface {
	// Validate runs at start-up and before every run: tools present, paths readable.
	Validate(ctx context.Context) error
	// PreBackup writes a consistent copy into b.Staging (if needed) and returns what restic reads.
	PreBackup(ctx context.Context, b Backup) (Plan, error)
	// Verify checks the prepared copy before upload.
	Verify(ctx context.Context, b Backup, p Plan) error
	// PostBackup always runs once PreBackup was called, with the outcome. Cleanup goes here.
	PostBackup(ctx context.Context, b Backup, o Outcome) error

	// PreRestore runs before anything is written to the live location (in-place only).
	PreRestore(ctx context.Context, r Restore) error
	// VerifyRestore checks the restored copy under r.Restored, e.g. integrity_check.
	VerifyRestore(ctx context.Context, r Restore) error
	// PostRestore puts r.Restored into the live location (in-place only).
	PostRestore(ctx context.Context, r Restore) error
}

type Base struct{} // no-op implementations of every method

type Backup struct {
	RunID   string
	Staging string // <staging>/<source name>: fixed path, emptied before and after each run
}

type Plan struct {
	Paths, Excludes, Tags []string
}

type Outcome struct {
	OK         bool
	Err        error
	SnapshotID string
}

type Restore struct {
	RunID, SnapshotID string
	Restored          string // root of this run's restore under restore_dir
	InPlace           bool
}

// PathFor maps an original absolute path to where restic restored it.
func (r Restore) PathFor(original string) string
```

### Backup run order

| Step | On error |
|---|---|
| 1. `Validate` for every source | abort; nothing else runs except step 5 hooks |
| 2. hooks `pre_backup` | abort → steps 4–5 still run |
| 3. per source, in order: `PreBackup` → `Verify` | abort → steps 4–5 still run for sources whose `PreBackup` ran |
| 4. one `restic backup` of every plan's paths; tags `agent:<name>`, `source:<name>`…, `run:<id>` | outcome = failed |
| 5. per source, **reverse** order: `PostBackup(outcome)`; then hooks `post_backup` (always) and `on_failure` (if failed) | errors are collected into the report, but don't turn an ok backup into a failed one |
| 6. empty staging, queue the report (status, failed step, stats, last 4 KiB of hook output on failure) | |

### Restore run order

1. `restic restore <snapshot> --target <restore_dir>/<run-id>` (always into a fresh folder first).
2. per source: `VerifyRestore`.
3. in-place only: hooks `pre_restore`, per source `PreRestore` → `PostRestore`, hooks
   `post_restore`.
4. Queue a `kind=restore` report with the path and the verify result.

### Fix the staging path

Today each run stages into a new `MkdirTemp` folder, so the paths differ every time and restic
finds no parent snapshot. It then rereads every file, and `files_changed` is meaningless, which
would break anomaly detection. Use a fixed `<staging>/<source name>` per source instead.

## 4. Generic drivers

| Driver | PreBackup / Verify | VerifyRestore / PostRestore |
|---|---|---|
| `files` | returns paths + excludes; `Validate` checks they exist and are readable | restored paths exist; in-place copies each restored top-level path over the original (write to `name.restore-tmp`, then rename) |
| `sqlite` | SQLite online backup API into staging; **fallback** when the read-only open fails (DB closed, WAL removed): plain copy, then check no `-wal` appeared during the copy; `PRAGMA integrity_check` | `integrity_check` on the restored file; in-place moves it into place and deletes leftover `-wal` / `-shm` |
| `command` | runs `backup` argv with `BACKUP_STAGING`, then the optional `verify` argv | optional `verify_restore` argv; in-place runs `restore` argv with `BACKUP_RESTORED` |

Move the SQLite code and its test out of `driver/vaultwarden` into `driver/sqlite`, and delete the
Vaultwarden driver. An app like Vaultwarden becomes an example `agent.yaml` (sqlite + files) later.

## 5. Restore

- **From the controller (`restore` command):** always `InPlace=false`. The agent restores into
  `restore_dir`, runs `VerifyRestore`, reports the path and result, and deletes older restores
  beyond `keep_restores`. At start-up the agent refuses a `restore_dir` that overlaps any source
  path, so a UI restore can never touch live data (D2).
- **From the host (CLI):** `backup-agent restore --snapshot <id|latest> [--source <name>]
  [--in-place] [--yes]`. In-place asks for confirmation unless `--yes`. It runs as whoever
  starts it, so the daemon itself can keep read-only access to the data. The result is queued
  and reported like any run (`trigger=manual`).

## 6. Hardening (do first; small)

1. **Validate policy before saving.** `syncer.Sync` returns the policy; the agent parses the cron
   and only then calls `SavePolicy`. At start-up, an invalid cached policy logs an error and falls
   back to `agent.yaml`'s schedule. The agent never exits because of a controller value.
2. **Retry after a failed backup** with backoff 5 m → 15 m → 45 m, never past the next scheduled
   run, `trigger=retry`.
3. **Report command results:** `run_now` while busy → `{status: failed, result: "busy"}` instead
   of a log line; `cancel` → done; `restore` → done/failed with the run ID.
4. **Report stats:** `files_new`, `files_changed`, `total_files`, `total_bytes`, duration (already
   parsed in `restic.BackupSummary`), plus the failed step.
5. **Policy `enabled=false`:** remove the cron entry; `run_now` still works.
6. Default `RESTIC_CACHE_DIR` to `<state>/restic-cache`.

## 7. CLI shape

`backup-agent run` (daemon; today's behaviour), `backup-agent backup` (one run now),
`backup-agent restore …`, `backup-agent snapshots`, `backup-agent fingerprint`,
`backup-agent check-config`. Use `urfave/cli/v3`, like `backupctl`.

## 8. Tests

- Lifecycle order with fake sources: `PostBackup` runs in reverse order after every failure point,
  `post_backup` hooks always run, `on_failure` only on failure.
- Runner with a fake `restic` (a small Go test binary built in `TestMain`, emitting the JSON
  summary) instead of a real repo.
- Syncer and enrollment against an in-process Connect server: key mismatch, credentials delivery
  and acknowledgment, a bad policy is not saved.
- `sqlite` driver: live copy, stopped-DB fallback, corrupted copy fails verify.
- `command` driver: env expansion, timeout, non-zero exit.
- Config: unknown fields rejected, `restore_dir` overlap rejected, reported config has no expanded
  secrets.
- One end-to-end test in `task test` (tagged `e2e`): dev gateway + controller + agent, a backup,
  then a restore into `restore_dir`.

## 9. Order of work

§6 hardening → §3 lifecycle + staging fix → §4 drivers (files, sqlite, command) → §2 config
format → §1 enrollment → §5 restore → §7 CLI polish.
