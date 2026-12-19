# End-to-end flow

This follows one agent from "New agent" in the UI to verified backups, restores and alerts.
Every step names the code that does it. [`packages/e2e`](../packages/e2e) (`task e2e`) runs
the same steps against the shipped images in containers and fails if any of them breaks.

```mermaid
sequenceDiagram
    actor Op as Operator
    participant UI as Controller (UI + API)
    participant A as Agent
    participant W as Worker
    participant G as Gateway
    participant S as Storage

    Op->>UI: New agent (name, schedule, max age)
    UI-->>Op: token, shown once
    Op->>A: start with AGENT_CONTROLLER_URL, AGENT_TOKEN, agent.yaml
    A->>A: create age identity, log fingerprint
    A->>UI: AgentEnroll(public key)
    W->>UI: WorkerSync
    UI-->>W: provision: agent, public key, version 1
    W->>S: restic init, add agent + recovery keys (+ copy repo)
    W->>G: write gateway login (htpasswd)
    W->>UI: WorkerSync(sealed credentials, sealed recovery kit)
    A->>UI: AgentSync
    UI-->>A: credentials (sealed to the agent)
    A->>G: check the repo opens, save credentials.json
    A->>UI: AgentSync(credentialsVersion 1): controller forgets the ciphertext
    loop on schedule or "Run now"
        A->>G: restic backup (append only)
        A->>UI: AgentSync(run report)
    end
    W->>S: list snapshots, record first-seen
    W->>UI: WorkerSync(snapshots, alert states)
```

## 1. Create the agent

In the UI, **New agent** asks for a name, a cron schedule and a max age
(`features/agent/components/create-agent-form.tsx`). `AgentCreate`
(`controller/internal/features/agent`) checks the name (`^[a-z0-9][a-z0-9-]{1,62}$`, since it
becomes the repo folder and the gateway login) and the cron expression, generates a random
token, stores only its SHA-256, and writes policy version 1. The agent row starts as
**`pending`**.

The UI shows the token **once**, with ready-to-copy environment lines, a `docker run` example
and a starter `agent.yaml`. Scripts can do the same with `backupctl agent create <name>`.

## 2. Start the agent

The operator writes `agent.yaml` on the host (what to back up, which hooks to run, where UI
restores may go; see [reference.md](reference.md)) and starts `backup-agent run` with
`AGENT_CONTROLLER_URL`, `AGENT_TOKEN` and a private, persistent state directory.

At start the agent (`agent/cmd/main.go`, `internal/agent/daemon.go`):

1. takes `agent.lock` in the state directory, so only one daemon uses it;
2. parses `agent.yaml` strictly and refuses a `restore_dir` that overlaps any source path;
3. loads or creates `identity.age`, an age post-quantum hybrid key, and logs its **fingerprint**;
4. starts its own cron from the cached policy, or from `agent.yaml`'s schedule if there is no
   valid cached policy. A bad value from the controller never stops the agent from starting.

## 3. Enroll

Without credentials (and without `RESTIC_REPOSITORY` set, which is manual mode for repos made
by hand), the agent calls **`AgentEnroll(publicKey, hostname, version)`**, retrying with backoff
from 5 s to 5 min. The controller (`features/agentsync`):

| Agent state | Result |
|---|---|
| `pending` | stores the key and fingerprint, status **`enrolled`** |
| same key again | OK, nothing changes (the agent may retry) |
| different key, no reset | refused (`FailedPrecondition`); the agent logs "reset enrollment for this agent in the UI" |
| different key after **Reset enrollment** in the UI | accepted once; status `enrolled` again. The worker re-keys only after `backup-worker rekey approve <name> --fingerprint <fp>` on the backup box; until then it reports `provisioning_failed` naming that command |
| `disabled` | refused (`PermissionDenied`) |

The wizard polls `AgentGet` and shows the fingerprint the controller received. Compare it with
the agent's log line.

## 4. Provision (worker)

The worker calls **`WorkerSync`** every minute (`worker/internal/syncer`). The reply lists every
`enrolled` agent with its public key and the next credentials version. For each one the
provisioner (`worker/internal/provision`) runs these steps and saves progress after each, so a
crash resumes instead of starting over:

| Step | What happens |
|---|---|
| start | if `<storage_root>/<name>` already holds a repo the worker did not create, stop: "repo exists; adopt it with backup-worker adopt". Otherwise generate the worker, agent, recovery, copy and gateway passwords, encrypted to the worker's own identity |
| `init` | `restic init` with the worker password |
| `keys` | `restic key add` the agent and recovery passwords; with `copy_root`, create the copy repo with the same chunker parameters and add the recovery key to it |
| `rekey` | instead of the two above, for an agent that enrolled with a new key and whose key an operator approved on the backup box (`backup-worker rekey list`, `rekey approve`): add a new agent password |
| `gateway` | write `name:bcrypt(password)` into the gateway's htpasswd file, atomically under a lock; rclone reloads it |
| `sealed` | seal `{repository: rest:https://name:pw@gateway/name/, password}` to the agent's key, and `{repository, copy repository, recovery password}` to the operator's key(s) |
| `reported` | the next `WorkerSync` carries both ciphertexts; once the controller accepts them the step is final |

The controller stores the sealed credentials on the agent row, sets status **`ready`**, stores
the recovery kit and resolves `enrollment_pending` / `provisioning_failed`. A failing step is
reported as `provisioning_failed` and retried with backoff (1 min up to 1 h).

## 5. Hand over the credentials

On its next **`AgentSync`** the agent reports `credentialsVersion: 0`; the controller answers
with the sealed bundle. The agent decrypts it with its identity, checks the repo opens
(`restic cat config`), and writes `credentials.json` (0600). The following sync reports the new
version, and the controller **deletes the ciphertext**. A bundle that does not decrypt or open
is not acknowledged, so the controller keeps offering it and the problem stays visible.

The UI offers the **recovery kit** download. `backupctl recovery open <kit> --identity
operator.key` prints plain restic commands that open the repo and its copy without any part of
this system.

## 6. Back up

A run starts from the agent's cron, from a **Run now** command, or as a retry. Only one run at a
time: `run.lock` in the state directory is shared with the CLI. The engine
(`agent/internal/lifecycle/engine.go`) runs every source from `agent.yaml` into **one**
snapshot:

1. `Validate` every source (tools present, paths readable).
2. `pre_backup` hooks.
3. Per source, in order: empty its fixed staging folder `<staging>/<source>`, then `PreBackup`
   (e.g. the SQLite online backup API copies the database) and `Verify` (e.g.
   `PRAGMA integrity_check`).
4. One `restic backup` of every plan's paths, host = agent name, tags `agent:<name>`,
   `source:<name>`…, `run:<id>`.
5. `PostBackup` per started source in **reverse** order, then `post_backup` hooks (always) and
   `on_failure` hooks (on failure). Their errors become warnings, never a failed backup.
6. Empty staging and queue the report: status, failed step, files new/changed/total, bytes
   added/total, duration, error with the tail of hook output.

Staging paths never change between runs, so restic finds the parent snapshot and the change
counts are meaningful. A failed scheduled backup is retried after 5, 15 and 45 minutes, never
past the next scheduled run.

Reports and command results wait on disk until a sync succeeds, so a controller outage only
delays them. On each sync the controller (`features/agentsync`):

- stores new runs (a resent report is a duplicate and ignored);
- opens **`run_failed`** on a failed backup and resolves it on the next ok one;
- compares an ok backup with the median of the agent's last 10 ok backups and opens
  **`backup_anomaly`** when new + changed files exceed 30 % of all files and 5× the usual, or
  data added exceeds 10× the usual and 100 MiB. The message names the last snapshot before the
  jump;
- marks commands delivered and records their results (`busy`, `run <id> ok`, …);
- returns a newer policy, which the agent validates **before** saving; `enabled: false` removes
  the cron entry but Run now still works.

## 7. The worker watches the repos

The worker's jobs (`worker/internal/jobs`) read the repo list from its own state and static
config, never live from the controller:

| Job (default) | Does |
|---|---|
| freshness (hourly) | lists snapshots, records **first-seen** times, flags backdated ones and puts the repo **on hold**, reports `repo_stale` when nothing new arrived within the agent's max age, pings the deadman URL |
| prune (weekly) | skips held repos; when first-seen retention drops something (worker minimum raised by the agent's retention requests): removes the agent's gateway login, runs `restic check --read-data`, then removes stale locks, forgets by ID and prunes, and puts the login back; lock holders go into `prune_failed` |
| check (weekly) | `restic check` reading a different tenth of the data each week → `check_failed` |
| copy (daily) | `restic copy` into the second repo, then the same first-seen retention there, mapped through each copy's `original` snapshot |
| drill (monthly) | restores the latest snapshot into scratch space (a random sample of files above a size limit) and compares it with what restic says the snapshot holds |

Prune reads every pack before it forgets anything: when a blob is stored in several packs, restic
prune keeps one copy and deletes the others without reading them, so a pack an agent forged with
wrong data under real blob IDs could become the only copy. While it runs the agent's
backups fail with 401 and are retried. If the data check fails, prune forgets nothing, opens
`check_failed` and tries again on its next run. To repair: on the backup box run
`restic check --read-data`, then `restic repair packs <ids>` and `restic repair snapshots --forget`.

New first-seen snapshots (with paths and tags) and alert **states** go to the controller on the
next `WorkerSync`. The controller keeps **one open alert per agent and kind**: a repeat bumps its
count and last-seen time, a "closed" state resolves it.

## 8. The controller watches the watchers

Every minute the checker (`controller/internal/checker`) opens or resolves:

| Alert | When |
|---|---|
| `run_missing` | a ready, enabled agent's newest ok backup (or its ready time) is older than its max age |
| `sync_missing` | a ready agent has not synced for 5 min |
| `enrollment_pending` | an agent has been `enrolled` for 15 min without credentials |
| `worker_missing` | the worker has not synced for 2 h (or never) |

It also queues a monthly **restore drill** per ready agent (a restore command for the newest
snapshot; a failure opens `restore_failed`), deletes expired sessions, and sends notifications
to Discord: when an alert opens, every 24 h while it stays open, and once
when it resolves. A failed send is retried on the next tick and never blocks a sync. The UI shows
a banner when the worker is missing or no notifier is configured.

## 9. Restore

**From the UI** (agent page → Restore…, or a row in Snapshots): `AgentRestore` checks the
snapshot belongs to the agent and queues a `restore` command. On its next sync the agent:

1. restores the snapshot into a new folder `<restore_dir>/<run id>`;
2. runs `VerifyRestore` for every source (files exist, `integrity_check` on the database copy,
   `pg_restore --list` on a Postgres dump);
3. deletes older restore folders beyond `keep_restores`;
4. reports a `restore` run with the path, and the command as done or failed.

The dialog follows the command and then shows the in-place command to run on the host.

**On the host**: `backup-agent restore --snapshot <id|latest> --in-place` does the same, then
runs `pre_restore` hooks, `PreRestore` and `PostRestore` per source (copy beside the live path,
swap it in with renames, remove a replaced database's WAL files) and `post_restore` hooks. It
asks for confirmation unless `--yes`, runs as whoever starts it (so the daemon can keep
read-only access to the data), and its report goes out with the daemon's next sync.

**On a clean machine** (agent page → Restore… → *On a new machine*): when the agent host is gone
or untrusted. The dialog builds a `docker run … recover` command pinned to a snapshot ID the
worker saw first. The operator runs it where the kit and `operator.key` are:

```mermaid
sequenceDiagram
  participant O as Operator (new machine)
  participant R as backup-agent recover
  participant G as Gateway (or storage / copy)
  O->>R: kit + operator.key + snapshot ID
  R->>R: open the kit (repo URLs, recovery password)
  R->>G: restic snapshots, dump the manifest
  R->>O: plan: paths to replace, commands to run, unset variables
  O->>R: yes
  R->>G: restic restore (only the chosen sources)
  R->>R: VerifyRestore every source, then pre_restore, PostRestore, post_restore
```

`recover` reads the gateway by default. The kit carries the agent's append-only login, and a
restore only reads. If the backup box is down, `--repo storage` or `--repo copy` reads storage
through an rclone remote, and copy-repo IDs are matched through their original ID. `--root
<dir>` prefixes every live path (`/host` when the host's `/` is mounted), so live data is
restored in place on the host. Nothing is reported to the controller.

## 10. When something attacks the backups

- **Ransomware encrypts the source.** The agent backs up the encrypted files faithfully, but the
  jump in changed files opens `backup_anomaly`, naming the last snapshot from before. First-seen
  retention keeps the older snapshots.
- **A hacked agent tries to delete history.** The gateway is append-only, so `forget` fails.
- **A hacked agent uploads junk dated in the past** to push real snapshots out of the daily and
  weekly buckets. Retention counts by when the worker *first saw* a snapshot, so the junk counts
  as new. A snapshot that claims to be older than the previous listing yet was not in it is
  flagged: the repo goes **on hold**, prune skips it, and `snapshot_date_mismatch` stays open
  with the command to run. Only `backup-worker hold clear <name>` on the backup box lifts it.
  Worker downtime does not cause false alarms: an older last listing only widens the window.

## 11. Day-to-day management

| Action | Where | Effect |
|---|---|---|
| Change schedule, max age, pause | Policy tab | new policy version; the agent applies it on its next sync |
| Ask for longer retention | Policy tab | the worker keeps `max(its minimum, request)` |
| Rotate token | Settings | the old token stops working at once |
| Reset enrollment | Settings | lets an agent that lost its state enroll with a new key; after `backup-worker rekey approve` on the backup box, the worker adds a key for it |
| Disable / enable | Settings | a disabled agent's syncs are refused and the worker stops `repo_stale` for it; data stays |
| Delete | Settings (disabled agents only) | removes the controller row only; the repo stays until `backup-worker repo delete <name> --confirm <name>` |
| Take over a repo made by hand | `backup-worker adopt <name> …` | its snapshots become the trusted baseline |
