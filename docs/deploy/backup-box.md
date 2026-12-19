# Run the backup box with Docker Compose

The backup box is four containers from [`compose.yaml`](../../compose.yaml). Every
[release](https://github.com/hilmoo/backuperrr/releases) attaches that file and publishes its
images to `ghcr.io/hilmoo`, for `linux/amd64` and `linux/arm64`:

| Service | Image | Does |
|---|---|---|
| `caddy` | `caddy:2` | TLS on 80/443. Routes `/api/*` and the UI to the controller and `/restic/*` to the gateway |
| `controller` | `ghcr.io/hilmoo/backuperrr-controller` | web UI and API, SQLite in the `controller-data` volume |
| `gateway` | `rclone/rclone` | `rclone serve restic --append-only --private-repos`: agents can only add to their own repo |
| `worker` | `ghcr.io/hilmoo/backuperrr-worker` | creates repos and logins, retention, prune, check, copy, drills. No port |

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

## Layout

One folder on the box, say `/opt/backuperrr`:

```
compose.yaml               from the release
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

## 1. Get `compose.yaml`

Pick a version from the [releases](https://github.com/hilmoo/backuperrr/releases) and use it for
both the file and the images:

```sh
VERSION=0.0.1
mkdir -p /opt/backuperrr/secrets/gateway /opt/backuperrr/secrets/worker
cd /opt/backuperrr
curl -fsSLO "https://github.com/hilmoo/backuperrr/releases/download/v${VERSION}/compose.yaml"
echo "BACKUPERRR_VERSION=${VERSION}" > .env
```

The agents run `ghcr.io/hilmoo/backuperrr-agent` (or `-agent-postgres`) at the same version. The
UI puts that image in the commands it shows. To serve the images from your own registry, set
`AGENT_IMAGE` in `.env` and change the `image:` lines in `compose.yaml`.

## 2. Make the keys

The **operator key** opens every recovery kit. Make it on your laptop and keep the private half
offline, never on the box. Download `backupctl` for your OS from the release, then:

```sh
backupctl keygen --out operator.key --pub operator.pub
```

Or with Docker, from the worker image, which ships `backupctl`:

```sh
docker run --rm -v "$PWD:/out" --user "$(id -u):$(id -g)" --entrypoint backupctl \
  ghcr.io/hilmoo/backuperrr-worker:0.0.1 keygen --out /out/operator.key --pub /out/operator.pub
```

Copy `operator.pub` to `secrets/worker/operator.pub` on the box. Then make the **worker key** on
the box:

```sh
docker run --rm -v "$PWD/secrets/worker:/out" --user 1000:1000 --entrypoint backupctl \
  "ghcr.io/hilmoo/backuperrr-worker:${VERSION}" keygen --out /out/identity.age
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

## 4. Finish `.env`

```sh
BACKUPERRR_VERSION=0.0.1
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
# Defaults to ghcr.io/hilmoo/backuperrr-agent:${BACKUPERRR_VERSION}
AGENT_IMAGE=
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

**Upgrade:** read the release notes, download that release's `compose.yaml`, set `BACKUPERRR_VERSION`
in `.env`, then `docker compose pull && docker compose up -d`. The controller migrates its database
on start, so back up the `controller-data` volume first. Then move each agent to the same version
(its image tag, then `docker compose up -d`).

From the release that runs the gateway as `1000:1000`: the gateway must be able to read
`secrets/gateway/rclone.conf` (`chown 1000:1000 secrets/gateway/rclone.conf`), and existing
gateway volumes may need `chown -R 1000:1000`.

**If the box is lost:** the data is in storage. Rebuild the box with the same
`secrets/worker/identity.age` and a copy of the `worker-state` volume, or restore any agent
straight from storage with its recovery kit, the operator key and `backup-agent recover --repo
storage` ([agent.md](agent.md#restore-on-a-new-machine)).
