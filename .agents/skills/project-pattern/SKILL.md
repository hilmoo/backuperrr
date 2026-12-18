---
name: project-pattern
description: Map of this monorepo (restic + rclone backup system: Go controller, agent, worker, backupctl and shared pkg modules; React frontend; Drizzle SQLite schema; TypeSpec openapi with packages/controller/agent/worker specs; generated proto) and the end-to-end workflow for changing it. Use whenever adding a new feature or endpoint, changing a table/column, editing an API contract, regenerating code, running `task` commands (gen, migrate, lint, test, build, dev, dev:seed), or when unsure where a file belongs or whether a file is generated, even if the user only names one layer ("add a field to runs", "new page for X", "add a driver", "run codegen"). Read it before touching migration/, openapi/, proto/, or any *_generated / gen / sqlc directory.
---

# Project Pattern

A backup system built on restic and rclone. The design doc is
`Backup system architecture restic + rclone.pdf` at the repo root; read it before changing
how the parts talk to each other. Short version:

- An **agent** is created in the UI and started anywhere with a token and the controller URL.
  It makes its own age key, enrolls (`AgentEnroll`), owns its schedule, syncs every 30s
  (`AgentSync`) and sends restic data to the **gateway** (`rclone serve restic --append-only`,
  no custom code). What it reads and runs lives only in its local `agent.yaml`.
- The **controller** (web UI + API, SQLite) holds agents, policies, commands, runs, snapshots
  and alerts, runs the checker and sends notifications. It never sees a repo password (only
  age ciphertext) and cannot run code on agents (commands are a fixed enum).
- The **worker** (no listening port) is the only part that deletes and the key authority: it
  provisions repos, passwords and gateway logins, applies first-seen retention with persistent
  holds, prunes, checks, copies and drills. It talks to the controller through `WorkerSync`.
- **backupctl** runs on the operator's laptop: `keygen`, `agent create`, `recovery open`.

For the controller's Go layering (handler → service → repository, errors, Deps/Provide
wiring), load the **core-pattern** skill. For the React layering, load
**frontend-pattern**. For API contracts, load **typespec-pattern**. This skill covers the
parts that cross packages.

## Project map

```
packages/controller/      Go: Connect RPC server, sqlc on SQLite, embeds the built SPA (module backuperrr/controller)
packages/agent/           Go: lifecycle engine, drivers (files, sqlite, postgres, vaultwarden), enrollment, CLI (backuperrr/agent)
packages/worker/          Go: first-seen retention, prune/check/copy jobs, reports (backuperrr/worker)
packages/backupctl/       Go: operator CLI: keygen, agent create, recovery open (backuperrr/backupctl)
packages/pkg/             Go: code shared by the binaries: restic wrapper, token hashing, bearer HTTP client (backuperrr/pkg)
packages/frontend/        Vite + React app for the controller UI
packages/migration/       Drizzle SQLite schema: source of truth for the controller's tables
packages/openapi/         TypeSpec: three specs (controller, agent, worker) -> *.openapi.json
packages/proto/         Generated .proto registry + Go module ("proto") + TS package ("proto")
packages/e2e/           Go e2e suite (backuperrr/e2e): shipped images in containers via testcontainers-go
docs/        deployment (compose), per-driver guides, architecture, reference; secrets/ (gitignored) holds backup-box config
scripts/     protoforge shim, kill-orphans.sh, dev-reset.sh, dev-scenario.sh (+ lib.sh)
```

All Go modules are in `go.work` and share the root `.golangci.yml`.

| Path                                                          | Purpose                                                                               |
| ------------------------------------------------------------- | ------------------------------------------------------------------------------------- |
| `packages/migration/src/schema/<table>.ts`                    | One `sqliteTable` per file; `_columns.ts` holds the shared `id` / `createdAt` columns |
| `packages/openapi/src/controller/<feature>/`                  | Controller feature `interface` (main.tsp) + models (model.tsp)                        |
| `packages/openapi/src/agent/`, `packages/openapi/src/worker/` | Single-interface specs for the agent and worker                                       |
| `packages/controller/internal/db/queries/<entity>.sql`        | Hand-written sqlc queries (SQLite syntax, `sqlc.arg(name)`)                           |
| `packages/controller/internal/features/<feature>/`            | Handler, service, repository, errors, access policy                                   |
| `packages/controller/internal/app/handler.go`                 | `RegisterConnect`: Provide each feature, register its handler, merge access policies  |
| `packages/controller/internal/helper/auth.go`                 | Access levels: admin (default), public, agent, worker                                 |
| `packages/agent/internal/lifecycle/`                          | `Source` contract and the backup/restore engine; drivers in `internal/driver/<name>`                    |
| `packages/worker/internal/retention/`                         | First-seen retention and skew detection (pure, unit-tested)                           |
| `packages/pkg/restic/`                                        | `restic ... --json` runner used by agent, worker and backupctl                        |

### Naming

Pick one singular feature name and use it in every layer:

| Layer                                        | Convention                      | Example                                               |
| -------------------------------------------- | ------------------------------- | ----------------------------------------------------- |
| Table / Drizzle file                         | plural snake_case               | `runs`, `schema/runs.ts`                              |
| Query file                                   | singular entity                 | `queries/run.sql`                                     |
| TypeSpec folder, Go package, frontend folder | feature name                    | `packages/openapi/src/controller/run`, `features/run` |
| Connect service                              | `<Feature>Service`              | `RunService`                                          |
| RPC / route                                  | `<Feature><Op>` (feature first) | `RunList`, `AgentPolicyUpdate`                          |

Query names in `.sql` are verb-first (`ListRunsByAgent`, `InsertRunIgnoringDuplicate`).

Root tooling: `Taskfile.yml` (+ one per package, Go modules share `.task/go-common.yml`),
`protoforge.yaml` (generation pipeline), `.task/protoforge.yml` (vendored protoforge tasks),
`devbox.jsonc` (runtimes, restic, rclone and CLIs), `tools/go.mod` (Go codegen tools, run with
`go tool`), `.lefthook.yml`, `.github/workflows/ci.yml`, `.github/workflows/release.yml` (on `v*` tags:
images to ghcr.io, then GoReleaser), `.goreleaser.yaml` (release binaries), `Dockerfile` (targets
`controller`, `worker`, `agent`, `agent-postgres`), `compose.yaml` (the backup box, pulls the
ghcr.io images at `BACKUPERRR_VERSION`; attached to each release), `zellij-dev.kdl`.

## Generated code: edit the source, never the output

```
Drizzle schema ─► SQL migrations ─► sqlc Go (controller)
      └────────► TypeSpec db.tsp ─► {controller,agent,worker}.openapi.json ─► .proto ─► Go + TS clients
                                         └── controller only ──► zod schemas (orval)
```

| Source (edit this)                                      | Generated (do not edit)                                                                                                                                            |
| ------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `packages/migration/src/schema/`                        | `packages/migration/drizzle/`, `packages/migration/schema.dbml`, `packages/controller/internal/db/migration/migrations/`, `packages/openapi/src/_generated/db.tsp` |
| `packages/openapi/src/`                                 | `packages/openapi/*.openapi.json`, `packages/proto/registry/`, `packages/proto/gen/`                                                                               |
| `packages/controller/internal/db/queries/` + migrations | `packages/controller/internal/db/sqlc/`                                                                                                                            |
| `packages/openapi/controller.openapi.json`              | `packages/frontend/src/api/schemas/`                                                                                                                               |
| `packages/frontend/src/routes/`                         | `packages/frontend/src/routeTree.gen.ts`                                                                                                                           |

Generated files are committed. Fix the source or generator config and regenerate; a hand
edit is overwritten next run and fails CI drift checks. Never hand-write a migration.

Known generator quirks (handle them in the source):

- SQLite `integer` becomes `int32` in TypeSpec. Redeclare a field as `int64` in the model
  when it can exceed 2^31 (bytes, sizes).
- protoforge's `go_tags` emit `validate:"int32"` / `"int64"`; `validx` registers both as no-ops.
- List fields in requests must be optional (`runs?: Run[]`), or an empty list fails `required`.

## `task` commands

Run `task --list` for the full set. Namespaces: `gen:`, `controller:`, `agent:`, `worker:`,
`backupctl:`, `pkg:`, `frontend:`, `migration:`, `openapi:`, `proto:`.

**Codegen** (`gen:*` from `.task/protoforge.yml`):

| Command                   | Does                                                                                                                  | Needs DB?         |
| ------------------------- | --------------------------------------------------------------------------------------------------------------------- | ----------------- |
| `task gen:all`            | `gen:sql` then `gen:api`                                                                                              | yes (SQLite file) |
| `task gen:sql`            | Drizzle generate + **push to the dev SQLite DB**, sync migrations into the controller, then `task controller:gen-sql` | yes               |
| `task gen:api`            | TypeSpec → 3 OpenAPI docs → .proto → buf (Go + TS) → orval                                                            | no                |
| `task gen:preview`        | Drizzle → DBML + OpenAPI only                                                                                         | no                |
| `task gen:verify`         | CI-style drift check                                                                                                  | no                |
| `task controller:gen-sql` | format queries, then sqlc only                                                                                        | no                |

The dev database is `data/controller.db` (`DATABASE_URL=file:../data/controller.db`, relative
to `migration/` and `controller/`). `push` keeps it in sync. `task controller:migrate-*` is
for production databases only; the controller image runs `migrate up` on start
(`MIGRATE_ON_START=true`).

**Dev:**

- `task controller` (`:8080`, serves `/api` and proxies Vite), `task frontend` (`:3000`),
  `task agent`, `task worker`. `task dev` runs all four in zellij.
- The devcontainer runs an append-only rclone gateway on `:8321` that reads its logins from
  `data/gateway-auth/htpasswd` and stores into `data/gateway/`. The dev worker provisions
  `data/gateway/<agent>` and the login, the way the real worker uses the bucket.
- `task dev:seed` (controller running) pushes the schema, creates `data/operator.key` and the
  worker key, and creates agent `dev`, writing its token into `.env`.
- `task backupctl -- <command>` runs the operator CLI; `task e2e` builds the images
  (`task e2e:images`, docker buildx bake) and runs `packages/e2e` against them (`-- -run X` for
  one test, `E2E_KEEP=1` keeps containers). Test files carry `//go:build e2e`.

**Checks:** `task <module>:lint`, `:lint:check`, `:fmt`, `:fmt:check`, `:test`, `:compile`
for every Go module; `task frontend:<x>`; `pnpm --filter frontend typecheck`.
Root shortcuts: `task lint`, `task test`, `task build`.

## Adding a controller feature (end to end)

1. **Table**: `packages/migration/src/schema/<table>.ts` (`...id()`, `...createdAt()` from
   `_columns.ts`, snake_case names, a `//` doc per column, `// @format uuid` on uuid text
   columns, `text({ enum: [...] })` for enums, `integer({ mode: "timestamp" })` for times).
2. **API contract**: `packages/openapi/src/controller/<feature>/` per typespec-pattern; import it
   from `packages/openapi/src/controller/main.tsp`.
3. **Generate**: `task gen:all`.
4. **Queries**: `packages/controller/internal/db/queries/<entity>.sql`, then `task controller:gen-sql`.
5. **Backend**: `packages/controller/internal/features/<feature>/` per core-pattern, then
   `<feature>.Provide(...)` and `controllerv1connect.Register<Feature>ServiceHandler` in
   `packages/controller/internal/app/handler.go`. Procedures are admin-only by default.
6. **Frontend**: `packages/frontend/src/features/<feature>/` per frontend-pattern, importing services
   from `proto/servicesControllerV1`.
7. **Verify**: checklist below.

Agent- or worker-facing endpoints go in `packages/openapi/src/agent` or `packages/openapi/src/worker`, get an
`Access` entry (`helper.AccessAgent` / `helper.AccessWorker`) in their feature package, and
their client side lives in `packages/agent/internal/syncer` or `packages/worker/internal/syncer`.

## Adding an agent driver

Implement `lifecycle.Source` in `packages/agent/internal/driver/<name>/`: embed `lifecycle.Base`
and override what you need (PreBackup writes a consistent copy to the fixed staging path, Verify
proves it, VerifyRestore checks a restored copy, PostRestore puts it in place). `New(decode)`
decodes the source's `<name>:` section of agent.yaml strictly. Register it in
`packages/agent/cmd/main.go` `drivers()`, implement `lifecycle.LivePaths` if it reads live data,
and follow the checklist below. There is no generic command driver: every app gets its own.

`backup-agent recover` runs drivers on a clean machine, maybe under `--root`. So `PostRestore`
must write to `r.LivePath(p)` (never the configured path itself) and create missing parent
directories. Every driver also implements `lifecycle.RestoreDescriber`, whose lines (what the
in-place restore replaces or runs) appear in the plan the operator confirms. Restores fetch only
`LivePaths()` plus the source's staging folder, so a driver that backs up anything else must
list it in `LivePaths`.

New-driver checklist:

1. Package `packages/agent/internal/driver/<name>` with unit tests; registered in `drivers()`.
2. If it needs tools the base image lacks (a database client, …): an `agent-<name>` target in the
   `Dockerfile` (`FROM agent`, install as root, back to `USER 1000:1000`), the same target in
   `packages/e2e/docker-bake.hcl` and the `images` matrix in `.github/workflows/release.yml`, `TOOL_DRIVERS` in
   `packages/frontend/src/features/agent/recover-command.ts`, and the image table in
   `docs/reference.md`.
3. `packages/e2e/<name>_test.go`: backup + UI restore, in-place restore, `recover` on a clean
   container, and the failure paths. Run it with `task e2e -- -run Test<Name>`.
4. Secrets in settings only as `${VAR}`: the reported config goes to the controller and into
   every snapshot manifest unexpanded.

## Before finishing

- `task lint` and `task test` (or per module), `task gen:verify` after contract changes
- `pnpm --filter frontend typecheck`, `task frontend:lint:check`, `task frontend:fmt:check`
- `task migration:lint:check` if the schema changed
- Generated files committed alongside their sources

## Configuration

`.env` (git-ignored, copy from `.env.example`) holds the controller's variables
(`DATABASE_URL`, `SECRET`, `ADMIN_PASSWORD`, `ADMIN_TOKEN`, `WORKER_TOKEN`), and the dev
agent's (`AGENT_*`, `RESTIC_*`) and dev worker's (`WORKER_*`) variables. `APP_ENV=production`
enforces strong distinct secrets. New controller config goes in
`packages/controller/internal/config/` and `.env.example`; agent and worker config live in their own
`internal/config` packages.
