# 4. Worker

The worker is the only part that can delete, and in this plan also the **key authority**: it
creates each repo and its passwords and hands the agent its share, sealed (D1). It has no
listening port. It talks to the controller only through `WorkerSync`, and keeps working from its
own state when the controller is down.

Storage stays generic: every repo location is an rclone remote path or any restic repository
string. Nothing here depends on a storage vendor.

## 1. Worker config (static, on the backup box)

```yaml
state_db: /state/worker.db
identity_file: /etc/worker/identity.age      # worker's own age key; encrypts passwords in state_db
recovery_recipients:                         # operator age public keys for recovery kits
  - age1…
storage_root: "rclone:main:backups"          # repo = <storage_root>/<agent name>
copy_root: "rclone:second:backups"           # optional second copy; empty = no copy
gateway_url: "https://backup.example.com/restic"   # as agents reach it
gateway_htpasswd: /gateway-auth/htpasswd     # shared with the gateway container
healthcheck_url: ""                          # generic deadman's switch, pinged after freshness
max_snapshot_skew: 24h
retention:                                    # minimum; the controller may only ask for more
  keep_within: 336h
  keep_daily: 7
  keep_weekly: 4
  keep_monthly: 12
schedule: { freshness: "@hourly", copy: "@daily", prune: "@weekly", check: "@weekly", drill: "@monthly" }
repos: []                                     # optional static repos (adopted, not from the controller)
```

The static `repos:` list stays for repos created by hand. Provisioned repos live in `state_db`.

## 2. Provisioning (new)

State DB table `repos`: `agent_id`, `name`, `repository`, `copy_repository`,
`password` (age-encrypted to `identity_file`), `copy_password` (same), `credentials_version`,
`step` (`init`, `keys`, `gateway`, `sealed`, `reported`), `created_at`. Encrypting the passwords
keeps a leaked copy of `worker.db` useless on its own. This closes the old "encrypt
worker.password" TODO.

For each `provision` entry from `WorkerSync`, run these steps idempotently, saving `step` after
each one so a crash resumes instead of re-initialising:

1. **New repo:** generate worker, agent and recovery passwords and a gateway password.
   `restic init` at `<storage_root>/<name>` with the worker password, then `restic key add` the
   agent and recovery passwords. If a repo already exists there and has no row in `repos`, stop
   and report `provisionFailed: "repo exists; adopt it with backup-worker adopt"`. Never
   overwrite.
   **Re-provision** (row exists, the agent sent a new key): generate a new agent password and
   gateway password and `key add` the new password. The old agent key stays (removing it doesn't
   lock anyone out; the design doc's advice for a hacked agent is a new repo).
2. **Copy repo** (if `copy_root` is set): `restic init --from-repo <main> --copy-chunker-params`
   at `<copy_root>/<name>` with its own password, plus the recovery password as a second key.
3. **Gateway login:** rewrite `gateway_htpasswd` atomically (temp file + rename, under a file lock)
   with `name:bcrypt(password)`. rclone 1.75.0 reloads the file on change: checked on
   2026-12-18 for both an appended line and a replaced file, with no restart.
4. **Seal:** for the agent, `{version, repository: "rest:<gateway_url with name:password>/<name>/",
   password: agent}` to the agent's public key. For the operator, `{name, repository,
   copy_repository, recovery password}` to every `recovery_recipients` key.
5. **Report** both ciphertexts in the next `WorkerSync`. Keep the row at `sealed` until the
   controller has accepted them.

Failures go out as `provisionFailed` and are retried every sync, with backoff.

## 3. Fixes to existing jobs (do first)

1. **Persist holds.** New table `holds(name, reason, since)`. Freshness adds holds, prune skips
   held repos, and only the CLI removes them (D5). This replaces the in-memory `skewed` map, so a
   restart cannot let prune go ahead.
2. **Better skew rule:** fewer false alarms, same protection. Keep `last_listed_at` per repo. A
   snapshot first seen now is suspicious only if `taken_at < last_listed_at - max_snapshot_skew`
   (it claims to be older than our last look, yet wasn't there) or
   `taken_at > now + max_snapshot_skew`. Downtime of the worker no longer causes false skew,
   and backdated junk is still caught.
3. **Baseline for adopted repos:** `backup-worker adopt <name> --repository … --password-file …`
   records existing snapshots with `first_seen_at = taken_at`, marked `baseline`, because the
   operator vouches for them. This closes the `firstseen.Observe` TODO.
4. **Alert state, not alert events:** each freshness run sends, per repo, every alert kind it owns
   with `open=true|false`. The controller upserts, so the hourly duplicates stop and alerts resolve
   themselves.
5. **Retention on the copy repo:** after `restic copy`, list the copy repo. Copied snapshots carry
   `original` (parse it in `pkg/restic.Snapshot`). Use the original's first-seen time from the
   main repo, or the copy's own first-seen time if unknown. Run the same `retention.Forget`,
   `forget <ids>` + `prune`.
6. **Merge retention requests:** per field, `max(worker minimum, controller request)`. A request
   that is missing or lower is ignored. Unit-test that a request can never lower the minimum.
7. **Stale locks:** before prune, run `restic unlock` (removes only stale locks, never
   `--remove-all`). If prune still fails on a lock, alert `prune_failed` with the lock's host and
   age from `restic list locks` + `restic cat lock`.
8. **Disabled agents:** keep retention, check and copy running at the minimum. Skip `repo_stale`
   for them.

## 4. Restore drill (repo level)

Monthly, per repo: `restic restore latest --target <scratch>/<name>` (or a random 5 % of files
when `restic stats latest --mode restore-size` is above a configured size), compare file count and
size with the snapshot's stats, delete the scratch folder, and alert `check_failed` on mismatch.
App-level checks (`VerifyRestore`) run on the agent. The controller schedules them, see
1_controller.md §6.

## 5. Sync loop and CLI

- A `WorkerSync` loop every minute in its own goroutine, separate from the job mutex, so a long
  prune doesn't delay provisioning. Jobs read the repo list from `state_db` + static config, never
  live from the controller.
- From the controller's `agents` list, the worker only adds; it never removes a repo.
- CLI (`backup-worker …`, run with `docker compose exec worker`): `run` (default),
  `repo list`, `hold list`, `hold clear <name>` (also marks the currently skewed snapshots as
  reviewed, so they don't re-trigger), `adopt`, `provision retry <name>`, and
  `repo delete <name> --confirm <name>`. That last one is the only way data is deleted outside
  retention.

## 6. Tests

- Provisioning against local-folder repos and a fake controller: happy path, crash after each
  step and resume, existing repo refused, re-provision adds a key.
- The htpasswd writer: atomic, keeps other lines, replaces only the agent's line.
- Skew rule: worker down for 3 days → no skew; junk dated last week → skew and hold.
- Hold survives a restart; only the CLI clears it.
- Copy-repo retention maps through `original`.
- Retention merge never goes below the minimum.
- End-to-end backdated-junk attack (the design doc's step-3 test): the agent login uploads junk
  dated 23:59 on past days; freshness + prune forget no real snapshot and raise one alert.

## 7. Order of work

§3 fixes → §5 sync loop (with alerts as state) → §2 provisioning → §3.5 copy retention → §4 drill.
