# TODO

Follow-up work, in the build order from the design doc
(`Backup system architecture restic + rclone.pdf`). Each step has a "done when" test. Finish
it before moving on: after step 3 you already have automatic, protected, tested backups.

Status key: `[x]` done, `[~]` scaffolded but unfinished, `[ ]` not started.

## 0. Get the dev environment running

- [ ] Replace your `.env` with `.env.example` (the old one points at Postgres).
- [ ] Rebuild the devcontainer, so the rclone gateway starts on `:8321` and restic/rclone
      are installed.
- [ ] `task proto:build-typescript`, then `task controller`, then `task dev:seed` in a
      second terminal.
- [ ] `task dev`, open <http://localhost:8080>, sign in with `ADMIN_PASSWORD`, and check
      that app `dev` gets a run within 15 minutes (or send `AppRunNow`, see README).
- [ ] Merge `feat/backup-system-scaffold` into `main` once you're happy with it.

## Decisions for you (from the design doc)

These change config and deploy files, not code structure. Decide them before step 1.

- [ ] **Where does the backup box run?** A small VPS or a separate machine at home, but
      not the k3s host.
- [ ] **How do agents reach it?** Public HTTPS on 443, or Tailscale/WireGuard. This sets
      `BACKUP_DOMAIN`, the Caddyfile and the agent NetworkPolicy `ipBlock`.
- [ ] **Which S3 provider?** It needs bucket versioning and per-path delete rules, and
      check its download fees, since the daily copy and weekly verify read data back.
- [ ] **Which cloud drive for the second copy?** For Google Drive: your own client ID,
      and an OAuth app that's published (not "Testing").
- [ ] **Which databases need point-in-time recovery?** Keep the list short.

## 1. Gateway and storage (no custom code)

Done when a manual backup from your laptop works and a delete is refused.

- [x] Dev gateway in the devcontainer (`rclone serve restic --append-only --private-repos`).
- [ ] Create the S3 bucket with versioning on.
- [ ] Create two S3 keys:
      - gateway key: write, plus delete only under `locks/`; no deleting old versions.
      - worker key: full access.
- [ ] Fill `deploy/backup-box/gateway/rclone.conf` and `htpasswd`, `deploy/backup-box/.env`.
- [ ] `docker compose up -d caddy gateway` on the backup box.
- [ ] From your laptop: `restic -r rest:https://<user>:<pw>@<domain>/restic/<app>/ backup`,
      then `restic forget <id>` and confirm it fails with 403.

## 2. Agent core and Vaultwarden driver

Done when you restore last night's backup into a spare Vaultwarden and log in.

- [x] Agent core: own cron, cached policy, on-disk report queue, sync loop
      (`packages/agent/internal/agent`, `runner`, `state`, `syncer`).
- [x] Files driver (`packages/agent/internal/driver/files`).
- [~] Vaultwarden driver (`packages/agent/internal/driver/vaultwarden`):
  - [x] Online SQLite backup + `PRAGMA integrity_check`, then `attachments/`, `sends/`,
        `config.json`, `rsa_key*`; skip `icon_cache/`.
  - [ ] Stopped-app fallback: when the read-only open fails, copy `db.sqlite3` as a plain
        file, check no `-wal` file appeared, then run the integrity check.
  - [ ] `Restore`: restore to a temp folder, integrity check, move into place, delete
        leftover `db.sqlite3-wal` / `-shm`.
- [ ] Files driver `Restore`.
- [ ] Restore Job manifest (`deploy/k8s/restore-vaultwarden.yaml`) and a `restore`
      subcommand in the agent binary that the Job runs.
- [ ] Agent: retry with backoff after a failed backup, instead of waiting for the next tick.
- [ ] Agent: `send_inventory` command (`packages/agent/internal/agent/agent.go`); it needs an API
      field to carry the result.
- [ ] Test the agent image in k3s with `readOnlyRootFilesystem` (restic cache on `/state`).
- [ ] Tests: runner (fake driver + fake restic binary), syncer (in-process Connect server).

## 3. Worker

Done when the backdated-junk attack deletes nothing and raises an alert.

- [x] First-seen store, skew detection, first-seen retention with a backdated-junk test
      (`packages/worker/internal/retention`, `firstseen`).
- [x] Jobs: freshness, prune, check (rotating tenth), copy (`packages/worker/internal/jobs`).
- [ ] **Baseline for the first listing** of an existing repo: today every old snapshot
      looks backdated and blocks pruning (`firstseen.Observe` TODO).
- [ ] Keep the skew flag across restarts (it's in memory now, so a restart before the next
      freshness run would let prune go ahead). Store it in the first-seen DB.
- [ ] Clear a skew flag deliberately: a command or config flag after you've looked.
- [ ] Apply first-seen retention to the second repo after `restic copy`.
- [ ] Create the second repo with `restic init --copy-chunker-params` (backupctl or a docs
      step).
- [ ] Confirm `restic copy --pack-size 64` (set in `jobs.Copy`) stays within Google Drive's rate limits.
- [ ] Encrypt the worker's password files (age or sops) instead of plain files
      (`packages/backupctl/internal/appadd` TODO).
- [ ] Healthchecks.io deadman's switch: set `healthcheck_url`.
- [ ] Prune failure alert when a stale lock from a killed agent blocks pruning.
- [ ] End-to-end test of the attack: agent login uploads junk dated 23:59 on past days,
      run freshness + prune, and confirm no real snapshot is forgotten and an alert is raised.

## 4. Controller

Done when stopping it for a day causes no missed backups.

- [x] Sync endpoint, run history, worker reports, alerts, policies, run-now, admin login.
- [ ] Background checker: `run_missing` (no ok run within `max_age`) and `sync_missing`
      (no sync for N minutes) alerts. Add a goroutine in `packages/controller/internal/app`.
- [ ] Notifications for new alerts (email, ntfy, Telegram, …).
- [ ] Resolve alerts (`AlertResolve` RPC + `resolved_at`).
- [ ] Clean up expired sessions (`DeleteExpiredSessions` query exists, nothing calls it).
- [ ] UI pages (`packages/frontend/src/features/`):
  - [ ] app detail: runs, policy editor, run-now button
  - [ ] alerts list
  - [ ] snapshots list, and "generate restore Job manifest" for a chosen snapshot
- [ ] Integration tests for repositories against a temp SQLite file (the agent sync
      transaction especially).
- [ ] The controller may ask the worker to keep more than its minimum retention, never
      less. This needs a worker → controller "get retention" call.

## 5. Postgres dump driver

Done when a restored database passes the app's own checks.

- [ ] `packages/agent/internal/driver/postgres`: `pg_dump -Fc -Z0` per database +
      `pg_dumpall --globals-only`.
- [ ] Dockerfile target `agent-postgres` with `pg_dump` matching the server's major version.
- [ ] k8s example: no data mount, egress to 5432, staging volume big enough for a full dump.

## 6. Postgres point-in-time mode (only where an hour of loss hurts)

Done when you recover to a moment just before a deliberate `DROP TABLE`.

- [ ] Weekly `pg_basebackup -X stream`, plus `pg_receivewal` into a local folder that
      restic uploads every 5 minutes.
- [ ] Replication slot capped with `max_slot_wal_keep_size`. Raise `wal_chain_broken` and
      take a new base backup if the cap is hit.
- [ ] Keep 48h of WAL locally; worker `keep_within: 48h` for that repo.

## 7. Automated monthly restore drills

- [ ] Worker job: restore the latest snapshot into a scratch container and run the app's
      check (`packages/worker/internal/jobs` TODO).

## Deployment and operations

- [ ] Recovery kit, printed or on an offline USB stick (not only in Vaultwarden):
      the recovery password per repo (S3 and cloud drive), S3 credentials, rclone config,
      account logins with 2FA backup codes, and the restore commands.
- [ ] Practise "everything is gone": restore with plain `restic -r rclone:s3:...` from a
      fresh machine.
- [ ] External uptime check on the controller.
- [ ] Publish images (GHCR) from CI on tags, stamping the agent version with
      `--build-arg VERSION`.
- [ ] Decide how agents get `AGENT_TOKEN` rotated, and document "agent hacked → new repo".

## Housekeeping

- [ ] `.agents/skills/core-pattern/references/*` and `frontend-pattern/references/*` still
      show Postgres-era examples (users, pgx). Rewrite them around the `app` and `run`
      features.
- [ ] `protoforge` maps SQLite `integer` to `int32`; consider asking upstream for a way to
      mark int64 columns, so models don't have to redeclare fields.
- [ ] `openapi:lint` (spectral) has not been run on the new specs yet.
