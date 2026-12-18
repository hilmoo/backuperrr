# 0. Overview: where the code is, and where it should go

This folder aligns the code with the intended way of using the system:

> From the web UI I create an agent. I start the agent anywhere with just a token and the
> controller URL. I manage agents from the UI: run a backup, restore. Every agent runs the same
> lifecycle (pre-backup, backup, post-backup, …) and drivers plug into it.

The plans are generic on purpose: no Kubernetes, no Vaultwarden, no storage-vendor features.
Those come later as presets or deploy examples on top of the generic parts.

| Plan | Scope |
|---|---|
| [1_controller.md](1_controller.md) | API contracts, schema, enrollment, commands, alerts, notifications |
| [2_frontend.md](2_frontend.md) | Agent list, create wizard, agent detail, restore, alerts, settings |
| [3_agent.md](3_agent.md) | Enrollment, lifecycle spec, generic drivers, hooks, restore, hardening |
| [4_worker.md](4_worker.md) | Provisioning repos, dynamic repo list, retention fixes, drills |
| [5_backup_box.md](5_backup_box.md) | Gateway login management, compose, secrets layout, backupctl's future |

## 1. Is it implemented? (verified 2026-12-18)

All Go modules build, and `go test ./...` passes in each one. Tests cover only the restic wrapper,
tokens, the state queue, the SQLite copy, first-seen retention and a few controller services.
Nothing is tested end to end.

| Area | Status | Notes |
|---|---|---|
| Append-only gateway (rclone) | works | dev gateway in the devcontainer; config only, no code |
| Agent: own cron, cached policy, on-disk report queue, 30 s sync | works | `packages/agent/internal/{agent,state,syncer,runner}` |
| Agent: driver interface | partial | `Prepare / Verify / Restore` only; no post-backup step, no hooks, one driver per agent |
| Agent: files driver | works | `Verify` only checks the paths exist; `Restore` not implemented |
| Agent: SQLite copy (inside the Vaultwarden driver) | works | online backup API + `integrity_check`; no fallback for a stopped app |
| Agent: commands `run_now`, `cancel` | works | `send_inventory` is a stub |
| Agent: restore | **missing** | no command, no subcommand, no driver implements it |
| Agent: retry after a failed backup | **missing** | waits for the next cron tick |
| Worker: first-seen store, skew detection, retention by ID | works | unit tested, including the backdated-junk case |
| Worker: freshness, prune, check, copy jobs | written, untested | the copied repo never gets retention, so it grows forever |
| Worker: skew flag | partial | in memory only; the first listing of an existing repo flags every old snapshot |
| Worker: repo list | static | YAML file; a new app means editing the worker config by hand |
| Controller: sync, runs, policies, run-now, worker reports, admin login | works | |
| Controller: `run_missing` / `sync_missing` checks | **missing** | only the worker's `repo_stale` exists |
| Controller: alert notifications | **missing** | alerts go into a table and nobody is told: **failures are silent today** |
| Controller: alert dedup / resolve | **missing** | the worker re-sends the same alerts every hour, and each one becomes a new row |
| Creating an app | CLI only | `backupctl app add`, then copy files to the gateway and worker by hand |
| Frontend | minimal | login + app table; no detail page, no buttons, no alerts page |

### Bugs and risks found while checking

1. **Silent failures.** No notification channel and no alerts page. The "dangerous failure is the
   silent one" rule from the design doc is not met yet. This is the most important gap.
2. **A bad policy can stop an agent for good.** `syncer.Sync` saves the policy to disk before
   `agent.reschedule` validates it. On the next restart, `Agent.Run` returns the cron parse error and
   the agent exits on every start, so it never syncs again to get a fixed policy. The controller
   validates cron, but a hacked or buggy controller should not be able to do this.
3. **Alert spam.** `CreateAlert` always inserts, and worker freshness runs hourly.
4. **First listing marks everything skewed.** Adopting an existing repo blocks pruning forever
   (`firstseen.Observe` TODO). The same happens for snapshots taken while the worker was down for
   more than `max_snapshot_skew`.
5. **No ransomware signal.** If the app's data is encrypted by ransomware, the agent backs up the
   encrypted files faithfully. First-seen retention protects old snapshots for a while, but nothing
   tells you. restic already reports `files_changed` / `data_added`; nothing uses them.

## 2. Is the idea sound?

Yes, and it fits the design doc with three adjustments. Each one keeps a ransomware protection
that a plain "the UI controls everything" design would lose.

| Your idea | Keep | Adjust |
|---|---|---|
| Create an agent in the UI, start it with token + URL | yes | The agent **self-enrolls**: it sends a public key, the worker creates the repo and passwords and sends them back encrypted to that key. The controller never sees a repo password (decision D1). |
| Manage agents from the UI | yes | The UI controls *when* (schedule, run now, cancel, restore request) and shows *what*. *What to read and run* (sources, hook commands) stays in the agent's local config (D3). |
| Run backup from the UI | yes | already exists as `run_now`; it needs a button |
| Restore from the UI | yes, with a limit | A UI restore writes only into the agent's own **restore directory**, never over live data. An in-place restore is a CLI command you run on the host; the UI shows it pre-filled (D2). |
| One lifecycle shared by many drivers | yes | A `Source` interface with `PreBackup / Verify / PostBackup / PreRestore / VerifyRestore / PostRestore`, no-op defaults, several sources per agent, plus local hooks (see 3_agent.md). |

Why the limits matter: anyone who controls the controller (a web UI bug, a stolen admin session)
can do everything the UI can. If the UI can set hook commands, that becomes code execution on every
host with an agent. If the UI can restore in place, an attacker can roll every app back to an old
or junk snapshot. Neither can happen if those powers live only on the host.

## 3. Decisions (defaults used in these plans)

Change any of them and the affected plan sections change; the rest stays.

| # | Decision | Default in these plans | Alternative |
|---|---|---|---|
| D1 | How secrets reach a new agent | **Self-enrollment**: agent key pair → worker provisions → secrets sealed with age to the agent's key | Controller generates the secrets and shows them once (simpler; the controller briefly sees passwords) |
| D2 | Restore from the UI | **Restore into the agent's restore dir + verify**; in-place restore only via the local CLI | Full in-place from the UI (needs write access to the data; a hacked controller can destroy data) |
| D3 | Where sources and hooks are defined | **Agent's local config file**; the agent reports it, the UI shows it read-only | UI edits paths only / UI edits everything |
| D4 | Naming | **Rename `app` → `agent`** across schema, API and UI (one agent = one repo). Cheap now: no production data exists yet | Keep `app` internally, say "agent" only in the UI |
| D5 | Who can clear a skew flag or delete a repo | **Only a worker CLI on the backup box**, never the controller: both unlock deletion | From the UI (convenient, but a hacked controller could then unlock pruning) |
| D6 | Notifications | **Generic webhook + SMTP**, configured in the controller | Vendor integrations later, as webhook presets |
| D7 | Immutable storage (Object Lock etc.) | **Deferred**: vendor specific. The plans keep the backend an rclone remote | Add per-backend later |

### Known limit of D1

A controller that is hacked *while you enroll a new agent* can swap the agent's public key and get
that one new agent's password. It cannot delete anything or reach existing repos. The agent prints
its key fingerprint at start and the UI shows the fingerprint it received. Compare them once if
you care.

## 4. Target flow

```
UI: "New agent" (name, schedule)
  └─ controller: agent row (status=pending), token shown once
operator: AGENT_CONTROLLER_URL=… AGENT_TOKEN=… backup-agent run --config agent.yaml
agent (1st start): makes an age key pair in its state dir → AgentEnroll(token, public key, sources)
  └─ controller: status=enrolled, queues a provisioning task
worker (polls WorkerSync): restic init on storage, adds agent/worker/recovery keys,
  adds a gateway login, seals {repo URL, gateway login, agent password} to the agent key,
  seals the recovery password to the operator's age key → posts both to the controller
  └─ controller: status=ready, stores only ciphertext
agent (next sync): gets the sealed bundle, decrypts, saves it 0600 in its state dir, starts backing up
UI: run now / cancel / restore to restore dir / runs / snapshots / alerts / recovery-kit download
```

## 5. Build order

Each step ends with a "done when" test, like the design doc.

1. **Hardening and alerting** (1_controller §6–7, 3_agent §6, 4_worker §3). Done when a stopped
   agent, a failed run and a stale repo each produce one notification, not one per hour.
2. **Rename + lifecycle spec** (D4; 3_agent §2–4). Done when the dev agent backs up two sources
   (files + sqlite) into one snapshot, with hooks, and all existing tests pass.
3. **Enrollment and provisioning** (1_controller §3–4, 3_agent §1, 4_worker §1–2, 5_backup_box).
   Done when a fresh agent started with only token + URL makes its first backup, and nobody copied
   a password by hand.
4. **UI management** (2_frontend). Done when you can create, watch, run, cancel and disable an
   agent without a terminal (except starting the agent).
5. **Restore** (3_agent §5, 1_controller §5, 2_frontend §4). Done when a UI restore puts a snapshot
   into the restore dir and its `VerifyRestore` passes, and the in-place CLI restore brings a
   deleted file back.
6. **Ransomware signals and drills** (1_controller §8, 4_worker §4). Done when encrypting the
   sample data raises a `backup_anomaly` alert on the next run, and the monthly drill runs.
7. Later, per target: Kubernetes manifests, app presets (Vaultwarden, …), a Postgres driver,
   point-in-time mode, storage immutability.
