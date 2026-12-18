# Run the backup box with Docker Compose

The backup box is four containers from the root [`compose.yaml`](../../compose.yaml):

| Service | Image | Does |
|---|---|---|
| `caddy` | `caddy:2` | TLS on 80/443. Routes `/api/*` and the UI to the controller and `/restic/*` to the gateway |
| `controller` | built from `Dockerfile` (`controller`) | web UI and API, SQLite in the `controller-data` volume |
| `gateway` | `rclone/rclone` | `rclone serve restic --append-only --private-repos`: agents can only add to their own repo |
| `worker` | built from `Dockerfile` (`worker`) | creates repos and logins, retention, prune, check, copy, drills. No port |

Agents connect to the box; the box never connects to them. See [architecture.md](../architecture.md)
for what each part holds.

## What you need

- A Linux host with Docker and Docker Compose 2.23 or newer (`compose.yaml` uses inline
  `configs`).
- A DNS name for the box, with ports 80 and 443 reachable from your agents. Caddy gets the TLS
  certificate itself.
- Storage that rclone supports (S3, B2, SFTP, a local disk, …), and two keys for it:
  - a **full** key for the worker (it creates, prunes and deletes);
  - an **append** key for the gateway, which cannot delete objects. Turn on bucket versioning if
    the backend has it, so a hacked gateway cannot destroy history. restic still writes and
    deletes under `locks/`.
- Optionally a second storage location for the daily copy.
- A clone of this repo on the box: `compose.yaml` builds the controller and worker images from it.

## Layout

Everything secret lives in `secrets/` at the repo root, which git ignores:

```
.env                       compose variables (below)
secrets/
  gateway/rclone.conf      the append-only remote
  worker/config.yaml       worker config (below)
  worker/rclone.conf       the full remote, and the copy remote if any
  worker/identity.age      the worker's own key
  worker/operator.pub      the public half of your operator key
```

The worker runs as uid 1000 and mounts `secrets/worker` read-only at `/etc/worker`, so those files
must be readable by uid 1000.

## 1. Build the images

```sh
docker compose build
docker build --target agent          -t backuperrr-agent:latest .
docker build --target agent-postgres -t backuperrr-agent-postgres:latest .
```

The agent images run on the hosts you back up. Push them to a registry those hosts can pull from
and set `AGENT_IMAGE` in `.env` to the base image's name there (for example
`registry.example.com/backuperrr-agent:1.0`). The UI uses it in the commands it shows, and adds
`-postgres` to the name for agents with a `postgres` source.

## 2. Make the keys

The **operator key** opens every recovery kit. Make it on your laptop and keep the private half
offline, never on the box:

```sh
go run ./packages/backupctl/cmd keygen --out operator.key --pub operator.pub
```

Without Go, use the worker image, which ships `backupctl`:

```sh
docker run --rm -v "$PWD:/out" --user "$(id -u):$(id -g)" --entrypoint backupctl \
  backuperrr-worker:latest keygen --out /out/operator.key --pub /out/operator.pub
```

Copy `operator.pub` to `secrets/worker/operator.pub` on the box. Then make the **worker key** on
the box:

```sh
mkdir -p secrets/gateway secrets/worker
docker run --rm -v "$PWD/secrets/worker:/out" --user 1000:1000 --entrypoint backupctl \
  backuperrr-worker:latest keygen --out /out/identity.age
```

The worker encrypts every repo password in its state with `identity.age`. Without it, a copy of
the `worker-state` volume is useless, so keep a copy of the key somewhere safe.

## 3. Configure storage

Both `rclone.conf` files name the same remote, here `main`, with different keys. An S3 example:

```ini
# secrets/worker/rclone.conf: full access
[main]
type = s3
provider = AWS
region = eu-central-1
access_key_id = AKIA...FULL
secret_access_key = ...

# only with copy_root
[copy]
type = b2
account = ...
key = ...
```

```ini
# secrets/gateway/rclone.conf: no delete permission
[main]
type = s3
provider = AWS
region = eu-central-1
access_key_id = AKIA...APPEND
secret_access_key = ...
```

## 4. Write `.env`

```sh
BACKUP_DOMAIN=backup.example.com
# The remote the gateway serves; the same location as storage_root without "rclone:".
GATEWAY_REMOTE=main:backups
# Each one: `openssl rand -base64 32`, all different.
SECRET=
ADMIN_TOKEN=
WORKER_TOKEN=
# The UI password, 12+ characters.
ADMIN_PASSWORD=
# Optional
NOTIFY_DISCORD_WEBHOOK_URL=
AGENT_IMAGE=backuperrr-agent:latest
LOG_LEVEL=INFO
```

The controller image runs with `APP_ENV=production` and refuses to start with weak or repeated
secrets. Without a Discord webhook, alerts only show in the UI.

## 5. Write `secrets/worker/config.yaml`

```yaml
state_db: /state/worker.db
identity_file: /etc/worker/identity.age
recovery_recipients_file: /etc/worker/operator.pub
# Repos are <storage_root>/<agent name>. The gateway must serve the same location (GATEWAY_REMOTE).
storage_root: "rclone:main:backups"
# Empty turns the daily copy off.
copy_root: ""                        # e.g. "rclone:copy:backups"
gateway_url: "https://backup.example.com/restic"
gateway_htpasswd: /gateway-auth/htpasswd
healthcheck_url: ""                  # pinged after each freshness run, e.g. healthchecks.io
max_snapshot_skew: 24h
# The minimum. An agent's policy can ask for more, never less.
retention:
  keep_within: 336h
  keep_daily: 7
  keep_weekly: 4
  keep_monthly: 12
schedule:
  freshness: "@hourly"
  copy: "@daily"
  prune: "@weekly"
  check: "@weekly"
  drill: "@monthly"
drill:
  full_restore_max_bytes: 1073741824
  sample_percent: 5
repos: []
```

The file is decoded strictly: an unknown field stops the worker. `recovery_recipients_file` can
list several operator keys, one per line. `repos` is only for repos made by hand; leave it empty
otherwise (see `backup-worker adopt` in [reference.md](../reference.md#commands)).

## 6. Start it

```sh
docker compose up -d
docker compose ps
docker compose logs -f controller worker
```

Open `https://backup.example.com` and sign in with `ADMIN_PASSWORD`. A banner says so when the
worker has not synced yet or no notifier is set.

## 7. Add an agent

1. In the UI, **New agent**: a name, a cron schedule and a max age. The token is shown once.
2. Start the agent on the host you back up: [agent.md](agent.md).
3. Compare the fingerprint the UI shows with the one in the agent's log.
4. Within a minute or two the worker creates the repo and the agent turns **ready**. Nothing
   else is needed per agent.
5. Download the **recovery kit** and store it with your operator key. With the kit and the key,
   `backupctl recovery open <kit> --identity operator.key` prints plain restic commands that open
   the repo without any part of this system.

## Day to day

```sh
docker compose exec worker backup-worker repo list
docker compose exec worker backup-worker hold list
docker compose exec worker backup-worker hold clear <name>
docker compose exec worker backup-worker provision retry <name>
docker compose exec worker backup-worker repo delete <name> --confirm <name>
```

Clearing a hold and deleting a repo only exist here, never in the UI. Alerts and what to do about
them: [reference.md](../reference.md#alert-kinds).

**Upgrade:** `git pull`, rebuild the images, then `docker compose up -d`. The controller migrates
its database on start.

**If the box is lost:** the data is in storage. Rebuild the box with the same
`secrets/worker/identity.age` and a copy of the `worker-state` volume, or restore any agent
straight from storage with its recovery kit, the operator key and `backup-agent recover --repo
storage` ([agent.md](agent.md#restore-on-a-new-machine)).
