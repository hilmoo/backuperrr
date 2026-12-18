# Docs

## Run it

| Doc | Read it for |
|---|---|
| [deploy/backup-box.md](deploy/backup-box.md) | Set up the backup box (controller, gateway, worker, Caddy) with Docker Compose |
| [deploy/agent.md](deploy/agent.md) | Add an agent next to an app with Docker Compose, and restore from it |

## Drivers

What each driver backs up, its settings and how to restore it: [drivers/](drivers/README.md).

| Driver | For |
|---|---|
| [files](drivers/files.md) | files and folders |
| [sqlite](drivers/sqlite.md) | one SQLite database |
| [postgres](drivers/postgres.md) | one PostgreSQL database |
| [vaultwarden](drivers/vaultwarden.md) | Vaultwarden with SQLite |

## How it works

| Doc | Read it for |
|---|---|
| [architecture.md](architecture.md) | The parts, what each one holds and can do, and the design decisions behind them |
| [end-to-end-flow.md](end-to-end-flow.md) | How an agent goes from "New agent" in the UI to verified backups, restores and alerts, step by step |
| [reference.md](reference.md) | `agent.yaml`, the lifecycle order, alert kinds, configuration and CLI commands |

Local development: the root [`README.md`](../README.md). The whole flow runs on one machine with
`task e2e` ([`packages/e2e`](../packages/e2e)), which is the executable version of
[end-to-end-flow.md](end-to-end-flow.md).
