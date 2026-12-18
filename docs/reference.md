# Reference

## `agent.yaml`

Decoded strictly: an unknown field is an error. Paths must be absolute. `${VAR}` in hook
arguments and driver settings expands from the environment (and, for hooks, the run variables
below); the copy sent to the controller and into every snapshot keeps the unexpanded text, so
secrets from the environment stay on the host.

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
  - name: pg
    driver: postgres     # needs the agent-postgres image
    postgres:
      host: ${PGHOST}    # required
      port: 5432         # default 5432
      user: app          # required
      database: app      # required; one database per source
      password: ${PGPASSWORD}  # optional; exactly one ${VAR}, never a literal
      # password_file: /run/secrets/pg   # optional, absolute, instead of password
      sslmode: prefer    # optional, passed as PGSSLMODE
      timeout: 30m       # per pg_dump / pg_restore / psql call (default 5m)
  - name: vault
    driver: vaultwarden
    vaultwarden:
      data_folder: /data # required (DATA_FOLDER)
      # Optional, named after Vaultwarden's env vars and derived from data_folder like it does:
      # database_url: /data/db.sqlite3          # DATABASE_URL; sqlite:// accepted, SQLite only
      # attachments_folder: /data/attachments   # ATTACHMENTS_FOLDER
      # sends_folder: /data/sends               # SENDS_FOLDER
      # rsa_key_filename: /data/rsa_key         # RSA_KEY_FILENAME (prefix of rsa_key.pem)
      # config_file: /data/config.json          # CONFIG_FILE
      include_sends: false                      # back up sends_folder too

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
| `postgres` | `psql -c 'SELECT 1'` checks the connection; `pg_dump -Fc -Z0` into `database.dump` in staging; `pg_restore --list` lists at least one entry | `pg_restore --list` on the restored dump; in place: `pg_restore --clean --if-exists --file=-` piped into `psql --single-transaction -v ON_ERROR_STOP=1` on the configured database (for servers before 17 the driver drops the `SET transaction_timeout` that newer clients emit). A failure rolls back and leaves it unchanged; objects created after the backup stay. Needs the roles the dump owns objects as |
| `vaultwarden` | `data_folder` is a directory and the database opens; SQLite online backup of the database into staging, then the attachments folder, `config.json` and `rsa_key*` (and the sends folder with `include_sends`) as they are, each only if it exists; `PRAGMA integrity_check` on the copy. The icon cache is never backed up | `integrity_check` on the restored database, and every row of its `attachments` table has its file (`<attachments>/<cipher_uuid>/<id>`) in the restored copy: an attachment deleted between the database copy and the file read fails the restore, naming it. In place: the database swapped in with old `-wal`/`-shm` removed, then each other path the snapshot has; live paths the snapshot lacks stay. Vaultwarden must be stopped |

Run variables: `BACKUP_RUN_ID`, `BACKUP_STAGING` (the source's staging folder),
`BACKUP_STAGING_ROOT`, `BACKUP_SNAPSHOT_ID`, `BACKUP_RESTORED` (the restore root) and `BACKUP_ROOT` (the
`--root` of `backup-agent recover`, empty otherwise; set for `pre_restore` / `post_restore`
hooks). A hook that writes to a live location should prefix it with `${BACKUP_ROOT}`.

The postgres driver passes `PGHOST`, `PGPORT`, `PGUSER`, `PGDATABASE`, `PGPASSWORD` and
`PGSSLMODE` to its tools in the environment, never in argv, and drops every inherited `PG*`
variable (`PGSERVICE`, `PGPASSFILE`, …), so the source settings are the only target. `pg_dump`
refuses a server newer than itself, so the image ships the newest client (`POSTGRES_CLIENT` in the `Dockerfile`). Restoring
onto a new server needs the roles the dump names as owners to exist there.

The vaultwarden driver backs up Vaultwarden while it runs. Mount its data folder read-only into
the agent and run the agent as Vaultwarden's user, so it can read everything Vaultwarden writes
(the official image runs as root: give the agent `user: "0:0"`). It supports SQLite only: for
a Postgres or MySQL `DATABASE_URL`, back the database up with the `postgres` driver and the files
with a `files` source. `config.json` can hold the admin token and SMTP password in plaintext;
they end up in the snapshot, which is encrypted. Without `rsa_key.pem` every session is logged
out after a restore.

Restore Vaultwarden with `recover` while it is stopped, with its data mounted read-write. The
agent never stops or starts Vaultwarden itself. With Docker Compose and a named volume
`vaultwarden-data`:

```sh
docker compose stop vaultwarden
docker run --rm -it --user 0:0 -v vaultwarden-data:/data \
  -v "$PWD/<agent>-recovery.age:/in/kit.age:ro" -v "$PWD/operator.key:/in/operator.key:ro" \
  backuperrr-agent:latest recover --kit /in/kit.age --identity /in/operator.key --snapshot <id>
docker compose start vaultwarden
```

`--user` must be Vaultwarden's user, which then owns the restored files. On a new machine the same
command restores onto an empty volume.

In-place restores write to `Restore.LivePath(p)`, which is `p` under `BACKUP_ROOT`, and create
missing parent directories.

Each app gets its own driver. A new driver needs:

- a package `packages/agent/internal/driver/<name>` implementing `lifecycle.Source`
  (`packages/agent/internal/lifecycle/source.go`), embedding `lifecycle.Base` for the methods it
  does not need, and `lifecycle.RestoreDescriber`; registered in `packages/agent/cmd/main.go`;
- when it needs tools the base image lacks, an `agent-<name>` target in the `Dockerfile`
  (`FROM agent`) and in `packages/e2e/docker-bake.hcl`;
- an e2e test file `packages/e2e/<name>_test.go` covering backup, UI restore, in-place restore,
  `recover` and its failure paths.

| Image | Drivers |
|---|---|
| `backuperrr-agent` | `files`, `sqlite`, `vaultwarden` |
| `backuperrr-agent-postgres` | `files`, `sqlite`, `vaultwarden`, `postgres` (adds the Postgres client) |

## Snapshot manifest

Every backup adds `<AGENT_STAGING_DIR>/.backuperrr-manifest.json` to the snapshot, so
`backup-agent recover` can restore without `agent.yaml`:

| Field | Holds |
|---|---|
| `version` | `1`; other versions are rejected |
| `agent`, `agent_version` | the agent name and build |
| `staging_dir` | the staging root at backup time |
| `sources` | name, driver and driver settings, `${VAR}` unexpanded (as reported to the controller) |
| `hooks` | `pre_restore` and `post_restore` only |

The agent wrote it, so `recover` treats it as untrusted: see the plan and `yes` below.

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
`WORKER_TOKEN`, `PUBLIC_URL`, `AGENT_IMAGE` (`backuperrr-agent:latest`; used in the UI's docker
commands), `LISTEN_ADDR`, `APP_ENV=production` (enforces strong distinct
secrets), `MIGRATE_ON_START`.
Notifications: `NOTIFY_DISCORD_WEBHOOK_URL`.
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
| `backup-agent recover --kit <kit> --identity <operator.key> [flags]` | any machine with Docker or restic | restore a snapshot in place through the drivers, without agent state or the controller; see below |
| `backup-worker run` | backup box | the daemon |
| `backup-worker repo list` / `repo delete <name> --confirm <name>` | backup box | list repos; delete a repo and its copy (the only deletion outside retention) |
| `backup-worker hold list` / `hold clear <name>` | backup box | show holds; mark the suspicious snapshots reviewed and let pruning run |
| `backup-worker adopt <name> --repository … --password-file …` | backup box | take over a repo made by hand, its snapshots as trusted baseline |
| `backup-worker provision retry <name>` | backup box | run the remaining provisioning steps now |
| `backupctl keygen --out <file> [--pub <file>]` | laptop | create an operator or worker age key |
| `backupctl agent create <name>` | laptop | the UI wizard's first step, for scripts |
| `backupctl recovery open <kit> --identity <operator.key>` | laptop | decrypt a recovery kit and print restic commands |

### `backup-agent recover`

| Flag | Default | Meaning |
|---|---|---|
| `--kit` | required | the agent's `<agent>-recovery.age` |
| `--identity` | required, or `RECOVER_IDENTITY` | the operator age identity |
| `--snapshot` | `latest` | snapshot ID as the main repo knows it; `latest` warns, since the agent sets snapshot times |
| `--repo` | `gateway` | `gateway`, `storage` or `copy`; kits sealed before `gateway_repository` existed need `storage` or `copy` |
| `--source` | all | repeatable; restore only these sources |
| `--root` | empty | prefix for every live path; empty restores at the paths themselves |
| `--config` | none | YAML with `sources:` and `hooks:` (`pre_restore`, `post_restore`); a source replaces the manifest's source of the same name, present hooks replace the manifest's |
| `--staging-dir` | `/staging` | staging root for snapshots without a manifest (they need `--config` with every source) |
| `--work-dir` | `/restore` | restic restores into `<work-dir>/restores/<run id>` before the swap; put it on the target's filesystem |
| `--list` | | list the agent's snapshots (with original ID and whether they have a manifest) and exit |
| `--yes` | | skip the confirmation |

It prints a plan (snapshot, time, size, each path it replaces, each database it restores, each hook it runs,
unset `${VAR}`s) and waits for `yes`. It never prints a repo URL, which holds a password. Pass
the variables the manifest needs with `docker run -e`.

The agent image runs as `1000:1000`. Restoring into a host bind mount needs `--user 0:0`, which
the UI command adds. The image has restic and rclone. A `postgres` source needs
`backuperrr-agent-postgres`, which adds `pg_restore` and `psql`. Or copy the static binary out with
`docker run --rm --entrypoint cat backuperrr-agent:latest /usr/local/bin/backup-agent > backup-agent`
and run it on the host with restic installed.

The recovery kit (`backupctl recovery open`) holds `agent`, `repository` (storage),
`gateway_repository` (the agent's append-only gateway login), `copy_repository`,
`recovery_password` and `credentials_version`.
