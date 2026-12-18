# Architecture

```
any host                              backup box
┌────────────────────┐  AgentEnroll  ┌──────────────────────────┐
│ agent              ├──AgentSync───►│ controller (SQLite, UI)  │◄── WorkerSync ──┐
│ agent.yaml         │               │ checker, notifier        │                 │
│ identity, state    │ restic data   └──────────────────────────┘                 │
│                    ├──────────────►┌──────────────────────────┐ add only ┌──────┴──────┐
└────────────────────┘               │ gateway: rclone serve    ├─────────►│  storage    │
                                     │ restic --append-only     │          └──────▲──────┘
                                     └──────────────────────────┘                 │
                                     ┌──────────────────────────┐ provision,      │
                                     │ worker (no port)         ├─prune, check────┘
                                     └──────────────────────────┘── restic copy ──► second copy
```

Every connection is opened from left to right or by the worker: nothing connects *to* an agent
or to the worker.

## The parts

| Part | Does | Holds | Can reach |
|---|---|---|---|
| **Agent** (`backup-agent`, one per thing you back up) | Runs its own cron, the backup and restore lifecycle and local hooks; queues reports on disk | its age identity, `credentials.json` (gateway login + its repo password), its token, `agent.yaml` | controller, gateway |
| **Controller** (web UI + API) | Agents, policies, commands, runs, snapshots, alerts; the checker; notifications | token hashes, age ciphertext it cannot open, SQLite | nothing outbound except notifications |
| **Gateway** (`rclone serve restic --append-only --private-repos`) | Lets each agent's login add to its own repo folder only | a storage credential, the login file (read-only) | main storage |
| **Worker** (`backup-worker`) | Provisions repos and logins; first-seen retention, holds, prune, check, copy, drills | full storage credentials, its age identity, its state DB with repo passwords encrypted to that identity, the login file (read-write) | storage, controller, deadman URL |
| **backupctl** (your laptop) | `keygen`, `agent create`, `recovery open` | the operator key, offline | controller |

## What a compromise can and cannot do

| If an attacker controls… | They can | They cannot |
|---|---|---|
| an agent host | read that agent's data and repo; add junk snapshots, also backdated | delete or change existing snapshots (append-only gateway); reach other agents' repos (private repos); make the worker prune real snapshots (first-seen retention + hold) |
| the controller or an admin session | change schedules, trigger backups and restores into the restore directory, disable agents, read reports | read any repo password; run commands on agents (commands are a fixed enum); change what agents read or run; restore over live data; delete or prune data; clear a hold |
| the gateway | append to storage with its own credential | delete history, if its storage key cannot delete and bucket versioning is on |
| the worker | everything on storage | — it is the one part to protect most; it has no listening port |

## Design decisions

- **Self-enrollment.** A new agent makes an age key pair (post-quantum hybrid) in its private
  state directory and sends only the public key. The worker generates every password, keeps its
  own copies encrypted to its own identity, and seals the agent's share to the agent's key and a
  recovery kit to the operator's key. The controller relays ciphertext.
  *Known limit:* a controller compromised *while* an agent enrolls could swap that agent's public
  key and receive that one agent's password. The agent logs its key fingerprint at start and the
  UI shows the fingerprint it received; compare them once.
- **Restore from the UI only into the restore directory.** The agent refuses an `agent.yaml`
  whose `restore_dir` overlaps any source path. Restoring over live data is a CLI command on the
  host, so a hacked controller cannot roll an app back.
- **What to read and run is local.** Sources and hooks live in `agent.yaml` on the host. The
  agent reports them (with `${VAR}` references unexpanded) and the UI shows them read-only.
- **One agent = one repo = one gateway login = one name.**
- **Deleting is local to the backup box.** Clearing a hold and deleting a repo are worker CLI
  commands. The controller can ask for *more* retention, never less.
- **Generic notifications.** A JSON webhook and SMTP, configured by environment on the controller.
- **Storage stays generic.** Every repo is an rclone remote or any restic repository string;
  immutable storage (object lock and similar) is a later, per-backend addition.
