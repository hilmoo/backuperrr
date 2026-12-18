# backuperrr

Backups built on [restic](https://restic.net) and [rclone](https://rclone.org). Create an agent
in the web UI, start it anywhere with a token and the controller URL, and manage it from the UI:
run a backup, cancel, restore, watch runs, snapshots and alerts. The design is in
[`Backup system architecture restic + rclone.pdf`](./Backup%20system%20architecture%20restic%20+%20rclone.pdf)
and [`plans/`](./plans).

```
any host                              backup box
┌────────────────────┐  AgentEnroll  ┌──────────────────────────┐
│ agent              ├──AgentSync───►│ controller (SQLite, UI)  │◄── WorkerSync ──┐
│ agent.yaml: what   │               │ alerts, notifications    │                 │
│ to read and run    │ restic data   └──────────────────────────┘                 │
│ (cron, queue, key) ├──────────────►┌──────────────────────────┐ add only ┌──────┴──────┐
└────────────────────┘               │ gateway: rclone serve    ├─────────►│  storage    │
                                     │ restic --append-only     │          └──────▲──────┘
                                     └──────────────────────────┘ prune, check,  │
                                     ┌──────────────────────────┐ provision      │
                                     │ worker (no port)         ├────────────────┘
                                     └──────────────────────────┘── restic copy ──► second copy
```

- **Agents can add backups but never delete them.** Only the worker deletes, and it picks what to
  delete from the time it **first saw** each snapshot, not the client-chosen date. A snapshot
  that appears backdated stops pruning for that agent until someone clears the hold on the
  backup box.
- **The controller never holds a repo password.** A new agent makes its own age key pair and
  enrolls with the public key. The worker creates the repo, the passwords and the gateway login,
  and seals the agent's share to the agent's key and a recovery kit to the operator's key. The
  controller only relays ciphertext.
- **The controller decides when, the host decides what.** Sources and hooks live in the agent's
  local `agent.yaml`; the UI shows them read-only. A UI restore writes only into the agent's
  restore directory; an in-place restore is a CLI command on the host.
- **Failures are loud.** One alert per agent and condition, auto-resolved, sent through a webhook
  and/or SMTP, with reminders. A silent agent, a silent worker, a failed run, a stale repo and a
  sudden jump in changed files (ransomware) each raise one.
- Restic's format is untouched, so plain `restic` restores everything if this system is gone.

## Project map

```
packages/controller/  Go: Connect RPC API + embedded web UI, SQLite via sqlc, checker, notifier
packages/agent/       Go: lifecycle engine, drivers (files, sqlite, command), enrollment, CLI
packages/worker/      Go: provisioning, first-seen retention, holds, prune/check/copy, drills, CLI
packages/backupctl/   Go: operator CLI on your laptop (keygen, agent create, recovery open)
packages/pkg/         Go: shared restic wrapper, age sealing, token hashing, bearer HTTP client
packages/frontend/    React UI for the controller (Vite, TanStack, Mantine)
packages/migration/   Drizzle SQLite schema, the source of truth for the controller's tables
packages/openapi/     TypeSpec contracts: controller, agent and worker specs
packages/proto/       Generated protobuf + Go/TS clients
deploy/backup-box/    Backup-box secrets layout and setup guide
deploy/agent/         Agent examples (Docker Compose, Kubernetes)
scripts/e2e.sh        End-to-end check of the whole flow on one machine
```

| Spec | Caller | Auth |
|---|---|---|
| `controller` (`AgentService`, `RunService`, `CommandService`, `SnapshotService`, `AlertService`, `SystemService`, `AuthService`) | web UI, backupctl | admin session cookie, or `ADMIN_TOKEN` bearer |
| `agent` (`AgentEnroll`, `AgentSync`) | each agent | its own token (the controller stores only its SHA-256) |
| `worker` (`WorkerSync`) | the worker | `WORKER_TOKEN` bearer |

## Generated code

Edit the source and regenerate; never edit the output.

| Source | Generated | Command |
|---|---|---|
| `packages/migration/src/schema` | `packages/migration/drizzle`, `packages/controller/internal/db/migration/migrations`, `packages/migration/schema.dbml`, `packages/openapi/src/_generated/db.tsp` | `task gen:sql` |
| `packages/openapi/src` | `packages/openapi/*.openapi.json`, `packages/proto/registry`, `packages/proto/gen`, `packages/frontend/src/api` | `task gen:api` |
| `packages/controller/internal/db/queries` | `packages/controller/internal/db/sqlc` | `task controller:gen-sql` |

`task gen:all` runs both pipelines; `task gen:verify` checks for drift.

## Getting started

1. Open in the devcontainer. It installs devbox (Go, Node, restic 0.19.1, rclone 1.75.0, …),
   pnpm deps and git hooks, creates `.env` and `data/`, and starts an **append-only rclone
   gateway** on `:8321` that reads its logins from `data/gateway-auth/htpasswd`.
2. `task proto:build-typescript` once.
3. `task controller` (`:8080`), then in another terminal `task dev:seed`: it pushes the SQLite
   schema, creates the dev operator key (`data/operator.key`) and worker key, and creates agent
   `dev`, writing its token into `.env`.
4. `task dev` runs controller, frontend, agent and worker together in zellij. The agent enrolls,
   the worker provisions `data/gateway/dev` and its gateway login, and the agent starts backing
   up `data/sample`.

Open <http://localhost:8080> and sign in with `ADMIN_PASSWORD`. `task e2e` runs the whole flow,
including a restore and the backdated-junk attack, on its own ports in a temp directory.

The schema was reset by the agent rewrite. If your `data/` predates it, delete
`data/controller.db`, `data/gateway/dev` (a repo the worker did not create, so it refuses to
provision over it) and `AGENT_TOKEN` in `.env`, then run `task dev:seed` again.

## Running it for real

- Backup box: [`deploy/backup-box/README.md`](deploy/backup-box/README.md).
- Agents: create one in the UI, then start the `agent` image with `AGENT_CONTROLLER_URL`,
  `AGENT_TOKEN`, a private persistent `/state` volume and an `agent.yaml`
  ([examples](deploy/agent/)). `backup-agent check-config` validates the file;
  `backup-agent restore --snapshot <id> --in-place` restores over live data from the host.
