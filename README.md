# backuperrr

Backups for a small k3s homelab, built on [restic](https://restic.net) and
[rclone](https://rclone.org). The design is in
[`Backup system architecture restic + rclone.pdf`](./Backup%20system%20architecture%20restic%20+%20rclone.pdf).

```
k3s                               backup box (outside k3s)
┌──────────────┐  AgentSync   ┌──────────────────────────┐
│ agent per app├─────────────►│ controller  (SQLite, UI) │◄── WorkerReport ──┐
│ (cron, queue)│              └──────────────────────────┘                   │
│              │  restic data ┌──────────────────────────┐  add only  ┌──────┴─────┐
│              ├─────────────►│ gateway  rclone serve    ├──────────► │ S3 bucket  │
└──────────────┘              │ restic --append-only     │            └──────▲─────┘
                              └──────────────────────────┘   prune, verify   │
                              ┌──────────────────────────┐───────────────────┘
                              │ worker (no port)          │── restic copy ──► cloud drive
                              └──────────────────────────┘
```

Agents can add backups but never delete them. Only the worker deletes, and it picks what
to delete from the time it **first saw** each snapshot, not the client-chosen snapshot
date. Restic's format is untouched, so plain `restic` restores everything if this system is gone.

## Project map

```
packages/controller/      Go: Connect RPC API + embedded web UI, SQLite via sqlc
packages/agent/           Go: agent core, drivers (files, vaultwarden), cron, on-disk report queue
packages/worker/          Go: first-seen retention, prune, check, second copy, freshness alerts
packages/backupctl/       Go: operator CLI (`app add <name>`)
packages/pkg/             Go: shared restic wrapper, token hashing, bearer HTTP client
packages/frontend/        React UI for the controller (Vite, TanStack, Mantine)
packages/migration/       Drizzle SQLite schema, the source of truth for the controller's tables
packages/openapi/         TypeSpec contracts: controller, agent and worker specs
packages/proto/           Generated protobuf + Go/TS clients
deploy/      Backup-box Caddyfile and secrets layout, k8s agent manifest
```

| Spec | Caller | Auth |
|---|---|---|
| `controller` (`AppService`, `RunService`, `AlertService`, `AuthService`) | web UI, backupctl | admin session cookie, or `ADMIN_TOKEN` bearer |
| `agent` (`AgentService/AgentSync`) | each agent, every 30s | that app's agent token (the controller stores only its SHA-256) |
| `worker` (`WorkerService/WorkerReport`) | the worker | `WORKER_TOKEN` bearer |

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
   gateway** on `:8321` (login `dev`/`dev`) that stores into `data/gateway/`.
   If your `.env` predates the SQLite switch, recreate it from `.env.example`.
2. `task proto:build-typescript` once.
3. `task controller` (`:8080`), then in another terminal `task dev:seed`: it pushes the SQLite
   schema, runs `restic init` on the dev repo and registers app `dev`.
4. `task dev` runs controller, frontend, agent and worker together in zellij.

Open <http://localhost:8080> and sign in with `ADMIN_PASSWORD`. The dev agent backs up
`data/sample` on its schedule. To trigger a backup now:

```bash
curl -X POST localhost:8080/api/services.controller.v1.AppService/AppRunNow \
  -H "Authorization: Bearer $ADMIN_TOKEN" -H 'Content-Type: application/json' \
  -d '{"appId":"<id from AppList>"}'
```

Inspect the repo with plain restic: `restic snapshots` (uses `RESTIC_REPOSITORY` from `.env`).
Deleting through the gateway login fails with 403, which is the point.

## Configuration

`.env` (git-ignored; see `.env.example`):

| Variable | Used by | Notes |
|---|---|---|
| `DATABASE_URL` | controller, migration | `file:../data/controller.db` |
| `SECRET` | controller | hashes admin session tokens |
| `ADMIN_PASSWORD` | controller | web UI login |
| `ADMIN_TOKEN`, `WORKER_TOKEN` | controller, backupctl, worker | bearer tokens |
| `APP_ENV=production` | controller | secure cookies, panic recovery, enforces 32+ char distinct tokens |
| `MIGRATE_ON_START` | controller | `migrate up` before serving (on in the image) |
| `AGENT_*`, `RESTIC_*` | dev agent | see `packages/agent/internal/config`; manifest in `packages/agent/manifest.example.yaml` |
| `WORKER_*` | dev worker | config file in `packages/worker/config.example.yaml` |

## Tests and checks

| Task | Go modules (`controller`, `agent`, `worker`, `backupctl`, `pkg`) | frontend | migration |
|---|:-:|:-:|:-:|
| `test` | yes | yes | |
| `lint` / `lint:check` | yes | yes | yes |
| `fmt` / `fmt:check` | yes | yes | yes |
| `compile` | yes | | |

Run as `task <package>:<task>`. Root shortcuts: `task lint`, `task test`, `task build`.
Frontend typecheck: `pnpm --filter frontend typecheck`. CI runs all of these plus `sqlc diff`
and the three Docker builds. lefthook lints staged files on commit.

## Production

The backup box runs `compose.yaml`: Caddy (TLS) in front of the controller (`/`, `/api`)
and the gateway (`/restic`), plus the worker with no published port. Each gets only its own
secrets. See `deploy/backup-box/*/README.md` for the files to provide.

```bash
cp deploy/backup-box/.env.example .env   # fill in
docker compose up -d --build
```

For each app:

```bash
task backupctl -- --controller-url https://backup.example.com/api --admin-token "$ADMIN_TOKEN" \
  app add vaultwarden --repo rclone:s3:my-backups/vaultwarden
```

It writes `secrets/vaultwarden/` (the agent Secret, an htpasswd line, the worker and recovery
passwords), initialises the repo with three separate keys, and registers the app. Then build
the agent image (`docker build --target agent .`) and apply something like
`deploy/k8s/agent-vaultwarden.yaml`.

## Build order and status

The steps follow the design doc.

1. Gateway and storage: works (devcontainer gateway; verified that agents back up and a delete gets 403).
2. Agent core and Vaultwarden driver: core, files driver and Vaultwarden online backup are done. TODO: stopped-app fallback and `Restore`.
3. Worker: freshness, first-seen records, skew alerts, retention, prune, check and copy are written. TODO: first-listing baseline, retention on the second repo, restore drills, encrypted secrets.
4. Controller: sync, run history, alerts, policies and run-now are done. TODO: `run_missing` / `sync_missing` checks, UI pages beyond the app list, `send_inventory`.
5–7. Postgres dump driver, point-in-time mode and monthly restore drills: not started.
