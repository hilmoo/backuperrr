# 2. Frontend

The web UI is the control panel. It can do everything the admin API allows and nothing more. It
cannot edit what an agent reads or runs (D3), restore over live data (D2), or unlock deletion
(D5). Follow the `frontend-pattern` skill (route → page → component → api, `use<Feature><Op>`
hooks, feature `index.ts`).

## 1. Layout

`AppShell` navigation: **Agents**, **Alerts** (with an open-count badge), **System**. A global
banner shows when the worker is missing or no notifier is configured, since both mean failures
could go unnoticed.

## 2. Agents list (`/`)

Table: name, status badge, last backup (age + ok/failed), next scheduled run (computed from cron
in the browser), last sync, open alerts, agent version.

Status badge, derived from agent status + alerts:

| Badge | When |
|---|---|
| Waiting for agent | `pending` |
| Provisioning | `enrolled` |
| Healthy | `ready`, no open alerts |
| Late | open `run_missing` or `sync_missing` |
| Failing | open `run_failed`, `repo_stale`, `check_failed` |
| Suspicious | open `backup_anomaly` or `snapshot_date_mismatch` |
| Disabled | `disabled` |

"New agent" button → wizard.

## 3. New-agent wizard (`/agents/new`)

1. **Name and schedule**: name (validated like the server), cron schedule with a human-readable
   preview ("every hour at :15"), max age.
2. **Start the agent**: shows the token **once** with a copy button and a "I've saved it"
   checkbox, plus ready-to-copy snippets:
   - env lines: `AGENT_CONTROLLER_URL=…`, `AGENT_TOKEN=…`
   - `docker run` example with `/state`, `/staging`, `/restore` volumes and a mounted
     `agent.yaml`
   - a starter `agent.yaml` (files source) to edit locally
3. **Waiting**: polls `AgentGet` every 3 s. Shows "Waiting for agent" → "Enrolled, key
   fingerprint `ab12…cd34` (check it matches the agent's log)" → "Provisioning" → "Ready".
   Offers "Run first backup now".
4. **Recovery kit**: once ready, a download button for the age-encrypted recovery password, with
   a short note on where to keep it (offline, not in an app you back up).

Platform-specific snippets (Kubernetes manifest, systemd unit, …) are later additions to step 2.

## 4. Agent detail (`/agents/$agentId`)

Header: name, status badge, fingerprint, hostname, version, buttons **Run now**, **Cancel** (only
while running), **Restore…**.

Tabs:

- **Overview**: last 30 runs as a small bar chart (duration, `data_added`, files changed; failed
  runs in red), open alerts for this agent, next run time.
- **Runs**: `RunList` table (kind, trigger, status, started, duration, snapshot, data added,
  error). Row → drawer with full error text.
- **Snapshots**: `SnapshotList` (short ID, taken at, first seen at, paths, tags). Highlight rows
  where taken-at and first-seen differ (the same rule the worker uses). Row action
  **Restore this snapshot**.
- **Restore**: history of restore runs, with the restore path on the agent host and the result of
  `VerifyRestore`.
- **Configuration** (read-only): sources and hooks as the agent reported them, plus the config
  hash and when it last changed. The note says: "Edit agent.yaml on the host; the controller
  can't change what an agent reads or runs."
- **Policy** (editable form): schedule, max age, enabled, retention *requests* with the help text
  "The worker keeps at least its own minimum; you can only ask for more."
- **Settings**: rotate token (shows the new token once), reset enrollment (with an explanation of
  when to use it), disable/enable, recovery kit download, delete from controller (only when
  disabled; says the repo is kept).

## 5. Restore dialog

1. Pick a snapshot (defaults to the newest ok one; shows first-seen time).
2. Explain: "The agent restores into its restore directory on the host and checks the result. Live
   data is not touched."
3. Submit → `AgentRestore` → follow the command status (`pending` → `delivered` → `done`/`failed`).
4. On success, show the restore path, verify result and the **in-place restore command** to run on
   the host, pre-filled:
   `backup-agent restore --snapshot <id> --in-place` (see 3_agent.md §5).

## 6. Alerts (`/alerts`)

Open / all toggle; columns agent, kind, message, first seen, last seen, count, source. Row action
**Resolve**. A `snapshot_date_mismatch` row explains that pruning for this agent stays stopped
until it is cleared on the backup box (D5), and shows the worker command.

## 7. System (`/system`)

Worker last sync and version, controller version, notifier status, and a **Send test
notification** button (`NotificationTest`).

## 8. Order of work

1. Alerts page + System page + banner (pairs with the controller notifier work).
2. Rename feature `app` → `agent`; agents list with badges.
3. Agent detail: runs, policy, run now / cancel.
4. New-agent wizard (needs enrollment).
5. Snapshots tab, restore dialog, restore history.

Check each step with `pnpm --filter frontend typecheck` and `task frontend:test`.
