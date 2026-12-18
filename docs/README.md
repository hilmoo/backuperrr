# Docs

| Doc | Read it for |
|---|---|
| [architecture.md](architecture.md) | The parts, what each one holds and can do, and the design decisions behind them |
| [end-to-end-flow.md](end-to-end-flow.md) | How an agent goes from "New agent" in the UI to verified backups, restores and alerts, step by step |
| [reference.md](reference.md) | `agent.yaml`, the lifecycle order, alert kinds, configuration and CLI commands |

Setting up a real backup box: [`deploy/backup-box/README.md`](../deploy/backup-box/README.md).
Local development: the root [`README.md`](../README.md). The whole flow runs on one machine with
`task e2e` ([`scripts/e2e.sh`](../scripts/e2e.sh)), which is the executable version of
[end-to-end-flow.md](end-to-end-flow.md).
