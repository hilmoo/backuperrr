---
name: core-pattern
description: Architecture and coding pattern for the Go backend in controller/ (Connect RPC + sqlc + SQLite (database/sql, modernc)). Use whenever adding or changing a feature, RPC handler, service, repository, sqlc query, transaction, error mapping, access policy, interceptor, or wiring in packages/controller/internal — so every feature follows the same handler → service → repository layering, sentinel-error flow, and per-feature Deps/Provide wiring.
---

# Core Pattern (`controller/`)

The Go backend in `controller/` serves Connect RPC (protobuf) under `/api/`, a health
endpoint, and the embedded frontend. Every feature under `packages/controller/internal/features/<feature>/`
follows the same layering, error flow, and wiring described here.

> **SQLite note.** The `references/` files were written for the Postgres template. When they
> show pgx, read: `pgx.ErrNoRows` → `sql.ErrNoRows`, `pgxpool.Pool` → `*sql.DB` (`helper.HandlerParams.DB`),
> `$1` → `sqlc.arg(name)`, `NOW()` → a `now` unix-seconds argument, `uuid.UUID` ids → `string`
> UUIDv7 from `uuid.NewV7()`, and `UserIDFromContext` → `PrincipalFromContext` / `AgentIDFromContext`.
> Features: `auth` (admin login), `agent`, `run`, `command`, `snapshot`, `alert`, `system`
> (controller spec), `agentsync` (agent spec), `worker` (worker spec). `agent` is the reference for a
> feature with transactions. Alerts are written through `helper.OpenAlert` / `helper.ResolveAlert`
> inside the caller's transaction; background checks live in `internal/checker`, notifications in
> `internal/notify`.

## Stack

| Concern | Choice |
|---|---|
| Transport | Connect RPC (`connectrpc.com/connect`) on `net/http` ServeMux — generated from `proto/` |
| API contract | `openapi/` → proto (`packages/proto/registry/...`) → generated Go in `proto/services/v1`, `proto/models/v1` |
| Validation | `validate:"..."` tags injected into proto structs; `*validx.Validator.ValidatePayload`  |
| DB | SQLite via `database/sql` + `modernc.org/sqlite` (pure Go, `CGO_ENABLED=0`), opened by `internal/db/conn` with WAL, foreign keys and `_txlock=immediate`; queries via `sqlc` engine `sqlite` (`internal/db/sqlc`, package `db`). Timestamps are unix seconds (`int64`); convert with `internal/x/timex`. Text enums convert to proto enums with `internal/x/enumx`. |
| Schema | Migrations in `internal/db/migration/migrations` (authored from `migration/` with drizzle) |
| Errors | Plain Go errors + feature sentinels → `*connectx.Error` → `connectx.ConnectError` |
| Logging | `*slog.Logger`; request/error logging is done once by the `mlog.ConnectLogger` interceptor |
| Auth | `helper.NewAuthInterceptor` + per-procedure `helper.AccessPolicy`. Levels: `AccessAdmin` (default: admin session cookie or `ADMIN_TOKEN` bearer), `AccessPublic`, `AccessAgent` (an agent token; the agent id via `helper.AgentIDFromContext`), `AccessWorker` (`WORKER_TOKEN`). |

## Directory Layout

```
controller/
├── cmd/main.go                    # → internal/cmd.RootCmd()
└── internal/
    ├── cmd/                       # CLI: serve, migrate, healthcheck (urfave/cli)
    ├── config/                    # env config (caarlos0/env)
    ├── app/                       # composition root: deps, server, mux, RegisterConnect
    ├── helper/                    # cross-feature infra: auth interceptor, WithTx, Page, HandlerParams
    ├── db/
    │   ├── packages/migration/migrations/  # *.up.sql (embedded)
    │   ├── queries/<table>.sql    # sqlc input
    │   └── sqlc/                  # sqlc output — generated, never edit
    ├── features/<feature>/        # one package per feature (see below)
    ├── cache/  event/             # future: see references/cache-event-patterns.md
    └── x/typex/                   # tiny generic utilities
```

## Feature Module Layout

```
internal/features/<feature>/
├── types.go        # domain model + service input structs (no proto, no sqlc types)
├── repository.go   # Repository interface + sqliteRepo (sqlc → domain, database errors → sentinels)
├── service.go      # Service interface + service struct (business rules, ownership, quotas)
├── handler.go      # connectHandler: proto ⇄ domain, validation, user context, error dispatch
├── mapper.go       # domain → proto converters (toProto<Feature>)
├── errors.go       # sentinels, toAppError, toConnectError (+ <feature>NotFound(id) if a service checks ownership)
├── provider.go     # Deps + Provide(): repo → service → handler
├── access.go       # AccessPolicy overrides (public / service-only procedures)
├── events.go       # optional: topic constants
└── listeners.go    # optional: registerListeners
```

## Layer Rules

```
Connect request
   │
   ▼
handler   ── validate proto (syntactic) → user from ctx → proto→input → svc → domain→proto
   │          errors: syntactic → connectx.ConnectError(ctx, errH); domain → toConnectError(ctx, err)
   ▼
service   ── semantic rules, ownership (→ NotFound), quotas; returns sentinels / wrapped errors
   │          knows nothing about proto, Connect
   ▼
repository── sqlc calls, transactions (helper.WithTx), row → domain;
              sql.ErrNoRows / unique violation → sentinels via helper.MapDBError;
              other → fmt.Errorf("<feature>: <op>: %w")
```

| Layer | May import | Must NOT import |
|---|---|---|
| handler | service iface, proto, connectx, helper | sqlc, database/sql |
| service | repository iface, domain types, slog | proto, connectx, connect, sqlc |
| repository | sqlc `db`, database/sql, helper.WithTx | proto, connectx, connect |
| feature ↔ feature | — | never import another feature; use consumer-side interfaces wired in `internal/app` |

The import boundaries above are enforced by `depguard` in `.golangci.yml (repo root)`, by file name:
`handler*.go` (no sqlc, database/sql), `service*.go` (no proto, connect, connectx, sqlc, database/sql),
`repository*.go` (no proto, connect, connectx), `types.go` (no proto, connect, connectx, sqlc, database/sql),
and any feature file importing another feature. Name files accordingly: service-side helpers go in
`service*.go`, handler-side helpers in `handler*.go`. `depguard` only sees imports, so two rules
stay a review matter because the layers share a package: the handler talks to the `Service`
interface only (never `Repository`/`postgresRepo`), and the service never refers to the handler.

### Pass-through service methods are intentional

Every feature has a service, even when a method only forwards to the repository (`Me`, `Get`,
`Delete`...). The rule is "every feature has a service", with no per-method or per-feature
exceptions: consistency beats saving three lines, and an exception rule would be a judgment call
repeated on every feature. Do not add, remove or justify the layer based on guesses about what
the method might need later; do not "optimize" a pass-through away.

## Adding a Feature — Checklist

1. **Contract:** add the service/RPCs in `openapi/`, regenerate proto. RPC names are `<Feature><Action>` (e.g. `AuthLogin`); responses wrap payload in `data` (+ `pagination` for lists).
2. **Schema:** add the migration; write `internal/db/queries/<table>.sql`; run `task gen` in `controller/`.
3. **Feature package:** start from [references/reference-feature-note.md](references/reference-feature-note.md) (smallest complete CRUD feature, files in write order), then take the extras (pagination, partial update, transactions) from [references/feature-module-template.md](references/feature-module-template.md).
4. **Errors:** declare sentinels and map them in `toAppError` — [references/error-flow.md](references/error-flow.md).
5. **Access:** list non-default procedures in `access.go` (default = authenticated).
6. **Wire:** in `internal/app/handler.go` `RegisterConnect`, call `register(servicesv1connect.New<Feature>ServiceHandler(<feature>.Provide(<feature>.Deps{...}), opts...))` and pass `<feature>.Access` to `NewAuthInterceptor` — [references/interceptor-wiring.md](references/interceptor-wiring.md).
7. **Test:** `task test` (`TestAllServicesWired` fails if a proto service is not registered); unit-test the service with a fake `Repository`.
8. **Lint:** `task lint:check` and `task fmt:check`.

## Core Rules (summary)

- Services and repositories return plain `error`; only the handler turns errors into connectx errors.
- Repositories map every sqlc error through `helper.MapDBError(err, "<feature>: <op>", notFound, conflict)`: `sql.ErrNoRows` → feature sentinel, unique violation → conflict sentinel, else wrapped. No hand-rolled `ErrNoRows` checks.
- Ownership failure → `NotFound` (never leak existence).
- Never log **and** return an error. The `ConnectLogger` interceptor logs every failed call once; `connectx.ConnectError` attaches the reason/debug to that log line.
- Handlers never use `errors.Is` — they call `toConnectError(ctx, err)` once.
- Proto types stop at the handler; sqlc types stop at the repository. The domain struct is what flows between them.
- Each feature declares its own `Deps` with only what it needs; `Provide()` is its single wiring point.
- Multi-write atomicity uses `helper.WithTx` inside the repository.
- Cache and event bus are optional deps; degrade gracefully when nil.

## References

| File | Covers |
|---|---|
| [references/reference-feature-note.md](references/reference-feature-note.md) | Smallest complete feature (plain CRUD): every file in write order, minimal shape per layer |
| [references/feature-module-template.md](references/feature-module-template.md) | Copy-paste scaffold for every file + SQL queries |
| [references/error-flow.md](references/error-flow.md) | Repository → service → handler → Connect error pipeline |
| [references/interceptor-wiring.md](references/interceptor-wiring.md) | Mux layout, interceptor chain, access policy, user context, consumer-side interfaces |
| [references/response-shape.md](references/response-shape.md) | Proto response shape, pagination, Connect error wire format |
| [references/cache-event-patterns.md](references/cache-event-patterns.md) | Future: Redis cache-aside and in-process event bus |
