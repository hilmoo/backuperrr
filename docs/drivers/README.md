# Drivers

A driver knows how to back up and restore one kind of source consistently. An agent's
`agent.yaml` lists its sources, each with one driver; all of them go into one snapshot per run.

| Driver | For | Image |
|---|---|---|
| [`files`](files.md) | files and folders read as they are | `backuperrr-agent` |
| [`sqlite`](sqlite.md) | one SQLite database, while the app runs | `backuperrr-agent` |
| [`postgres`](postgres.md) | one PostgreSQL database, over the network | `backuperrr-agent-postgres` |
| [`vaultwarden`](vaultwarden.md) | Vaultwarden with SQLite: database, attachments, keys, config | `backuperrr-agent` |

Every page covers the settings, what a backup does and checks, and the three ways to restore:
into the restore folder from the UI, in place, and on a new machine. The steps every driver
shares, and what fails a run at which step: [reference.md](../reference.md#lifecycle-order).
Adding a driver: [reference.md](../reference.md#adding-a-driver).
