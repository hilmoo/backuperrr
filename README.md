<p align="center">
  <img src="./packages/frontend/public/favicon.svg" alt="backuperrr logo" width="96" height="96">
</p>

# backuperrr

Backups built on [restic](https://restic.net) and [rclone](https://rclone.org). Create an agent
in the web UI, start it anywhere with a token and the controller URL, and manage it from the UI:
run a backup, cancel, restore, watch runs, snapshots and alerts. The design is in
[`Backup system architecture restic + rclone.pdf`](./Backup%20system%20architecture%20restic%20+%20rclone.pdf)
and [`docs/`](./docs).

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
- **Failures are loud.** One alert per agent and condition, auto-resolved, sent to Discord
  with reminders. A silent agent, a silent worker, a failed run, a stale repo and a
  sudden jump in changed files (ransomware) each raise one.
- Restic's format is untouched, so plain `restic` restores everything if this system is gone.

## Project map

```
packages/controller/  Go: Connect RPC API + embedded web UI, SQLite via sqlc, checker, notifier
packages/agent/       Go: lifecycle engine, drivers (files, sqlite, postgres, vaultwarden), enrollment, CLI
packages/worker/      Go: provisioning, first-seen retention, holds, prune/check/copy, drills, CLI
packages/backupctl/   Go: operator CLI on your laptop (keygen, agent create, recovery open)
packages/pkg/         Go: shared restic wrapper, age sealing, token hashing, bearer HTTP client
packages/frontend/    React UI for the controller (Vite, TanStack, Mantine)
packages/migration/   Drizzle SQLite schema, the source of truth for the controller's tables
packages/openapi/     TypeSpec contracts: controller, agent and worker specs
packages/proto/       Generated protobuf + Go/TS clients
docs/                 Deployment guides (Docker Compose), driver guides, architecture, reference
packages/e2e/         Go e2e suite: every image and driver in containers (testcontainers-go)
scripts/dev-scenario.sh  Restore, ransomware and tamper scenarios against `task dev`
scripts/lib.sh           Helpers for dev-scenario.sh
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

1. Open in the devcontainer. It installs devbox (Go, Node, restic 0.19.1, rclone 1.75.1, …),
   pnpm deps and git hooks, creates `.env` and `data/`, and starts an **append-only rclone
   gateway** on `:8321` that reads its logins from `data/gateway-auth/htpasswd`.
2. `task proto:build-typescript` once.
3. `task controller` (`:8080`), then in another terminal `task dev:seed`: it pushes the SQLite
   schema, creates the dev operator key (`data/operator.key`) and worker key, and creates agent
   `dev`, writing its token into `.env`.
4. `task dev` runs controller, frontend, agent and worker together in zellij. The agent enrolls,
   the worker provisions `data/gateway/dev` and its gateway login, and the agent starts backing
   up `data/sample`.

Open <http://localhost:8080> and sign in with `ADMIN_PASSWORD`. `task e2e` builds the
images and runs the whole flow in containers: every driver through backup, restore, in-place
restore and clean-machine recovery, plus the ransomware and backdated-junk attacks.

The schema was reset by the agent rewrite. If your `data/` predates it, delete
`data/controller.db`, `data/gateway/dev` (a repo the worker did not create, so it refuses to
provision over it) and `AGENT_TOKEN` in `.env`, then run `task dev:seed` again.

## Testing behavior

- `task e2e`: automated, isolated check of the whole flow in Docker (`packages/e2e`). Run it before
  committing a change to a driver or the flow; `task e2e -- -run TestPostgres` runs one test,
  `E2E_KEEP=1` keeps the containers. It also runs nightly in CI.
- `task dev:scenario -- <name>`: reproduces a case in the running `task dev` stack so you can watch
  it in the UI. It uses agent `dev` and writes temporary `scenario-*` files into `data/sample`.

| Scenario | What it does | Expect |
| --- | --- | --- |
| `restore` | Backs up a marked file, changes it, restores the snapshot | The original content in `data/agent/restore` |
| `ransomware` | Changes 40 files at once, then backs up | Open `BACKUP_ANOMALY` alert |
| `tamper` | Uploads backdated junk snapshots with the agent's gateway login | Open `SNAPSHOT_DATE_MISMATCH` alert; repo on hold; the login cannot delete snapshots |

`scripts/lib.sh` holds the helpers both scripts share. Override the target with `DEV_AGENT_NAME`,
`DEV_SAMPLE_DIR`, `DEV_CREDENTIALS` and `DEV_RESTORE_DIR`.

## Running it for real

Each `v*` tag publishes multi-arch images to `ghcr.io/hilmoo/backuperrr-{controller,worker,agent,agent-postgres}`
and a GitHub release with `compose.yaml` and the binaries (`backupctl` for Linux, macOS and Windows).
Nothing needs this repo on the box.

- Backup box: [`docs/deploy/backup-box.md`](docs/deploy/backup-box.md).
- Agents: create one in the UI, then start the `agent` image with `AGENT_CONTROLLER_URL`,
  `AGENT_TOKEN`, a private persistent `/state` volume and an `agent.yaml`
  ([`docs/deploy/agent.md`](docs/deploy/agent.md), one page per driver in
  [`docs/drivers/`](docs/drivers/README.md)). `backup-agent check-config` validates the file;
  `backup-agent restore --snapshot <id> --in-place` restores over live data from the host.

## Releasing

From an up-to-date, clean `main`:

```sh
task release -- minor --dry-run   # show the next version
task release:patch                # or release:minor, release:major: bump, commit, tag, push
task release -- 1.2.0-rc.1        # an exact version; tags locally, prints the push command
```

`scripts/release.sh` bumps from the latest stable tag. It first runs `scripts/sync-version.sh`, which
writes the version into the `package.json` files and the TypeSpec `@info` of each API, then
regenerates the OpenAPI, proto and frontend client. For a stable release it also points the image
tags in `docs/` at the new version. Everything lands in one `chore(release)` commit. `task release:check` validates
`.goreleaser.yaml`; `task release:snapshot` builds the binaries into `dist/` without publishing.

[`release.yml`](.github/workflows/release.yml) pushes the four images (`linux/amd64`,
`linux/arm64`, with SBOM and provenance), then GoReleaser ([`.goreleaser.yaml`](.goreleaser.yaml))
publishes the release. A tag with a suffix (`v1.1.0-rc.1`) is a pre-release and does not move
`latest`.

## License

[MIT](./LICENSE)
