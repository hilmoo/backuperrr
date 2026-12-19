# Run an agent with Docker Compose

One agent backs up one thing: an app, a database, a set of folders. It runs next to that thing,
reads it through mounted volumes or the network, and needs to reach only the backup box over
HTTPS. Set up the box first: [backup-box.md](backup-box.md).

## 1. Create the agent

In the UI, **New agent** (or `backupctl agent create <name>`). Keep the token it shows; it is
shown once. If you lose it, rotate it in the agent's settings.

## 2. Pick the image

| Image | Drivers |
|---|---|
| `ghcr.io/hilmoo/backuperrr-agent` | [`files`](../drivers/files.md), [`sqlite`](../drivers/sqlite.md), [`vaultwarden`](../drivers/vaultwarden.md) |
| `ghcr.io/hilmoo/backuperrr-agent-postgres` | the above and [`postgres`](../drivers/postgres.md) |

Both are multi-arch (`linux/amd64`, `linux/arm64`). Tag them with the backup box's version (the
`BACKUPERRR_VERSION` in its `.env`), never `latest`, so agent and controller stay in step.

## 3. Write `agent.yaml`

Which sources to back up and which hooks to run live in `agent.yaml` on the host, never in the
controller. A minimal one:

```yaml
schedule: "15 * * * *"      # used until the controller sends its policy
restore_dir: /restore        # UI restores land here; must not overlap any source
sources:
  - name: data
    driver: files
    files:
      paths: [/data]
```

Every field: [reference.md](../reference.md#agentyaml). Each driver's settings: its page under
[drivers](../drivers/).

## 4. Add the agent to the app's Compose project

Put the agent in the same `compose.yaml` as the app, so it can mount the app's volumes and reach
its network by service name:

```yaml
services:
  app:
    image: example/app
    volumes:
      - app-data:/data

  backup-agent:
    image: ghcr.io/hilmoo/backuperrr-agent:0.0.1
    command: [run]
    environment:
      AGENT_CONTROLLER_URL: https://backup.example.com/api
      AGENT_TOKEN: ${AGENT_TOKEN:?set AGENT_TOKEN in .env}
    volumes:
      - app-data:/data:ro
      - backup-agent-state:/state
      - backup-agent-staging:/staging
      - ./restore:/restore
      - ./agent.yaml:/etc/backup-agent/agent.yaml:ro
    restart: unless-stopped

volumes:
  app-data:
  backup-agent-state:
  backup-agent-staging:
```

Put `AGENT_TOKEN=<token>` in `.env` next to it.


The agent accepts credentials only for a repository on its pinned gateway:
`AGENT_GATEWAY_URL`, or by default `https://backup.example.com/restic` (the controller's host
with path `/restic`, the single-box Caddy layout). Set `AGENT_GATEWAY_URL` if the gateway lives
elsewhere, to the same URL as the worker's `gateway_url`.

| Mount | Why |
|---|---|
| the app's data, read-only | the agent never writes to live data; in-place restores are a separate, manual step |
| `/state` | the agent's key, its repo credentials, its queue of reports. It must persist and stay private: losing it means **Reset enrollment** in the UI |
| `/staging` | database copies and dumps made before each backup. Keep it persistent: the same path every run lets restic find the previous snapshot |
| `/restore` | where UI restores land, one folder per restore |
| `agent.yaml` | the local config |

**User.** The image runs as uid 1000. Set `user:` to a uid that can read every file the app
writes; often that is the app's own uid (`user: "0:0"` when the app runs as root). Make sure
`./restore` is writable by that uid.

**An app in another Compose project.** Mark its volume or network `external: true` and use the
full name (`<project>_app-data`, see `docker volume ls`):

```yaml
volumes:
  app-data:
    external: true
    name: myapp_app-data
```

## 5. Start and check

```sh
docker compose run --rm backup-agent check-config
docker compose up -d backup-agent
docker compose logs backup-agent | grep fingerprint
```

`check-config` validates `agent.yaml` and prints what the controller will see. Compare the
fingerprint in the log with the one the UI shows, once. The agent turns **ready** after the
worker provisions its repo, then backs up on schedule. Use **Run now** in the UI for a first
backup.

Other commands inside the container: `backup-agent snapshots`, `backup-agent backup`,
`backup-agent fingerprint`.

## Restore

There are three ways, from safest to most invasive.

### Into the restore folder (UI)

Agent page → **Restore…**, or a row under **Snapshots**. The agent restores the snapshot into
`<restore_dir>/<run id>/`, checks it with each driver (see each driver's page), and keeps the
newest `keep_restores` folders. Live data is not touched. The restored tree mirrors the original
paths: `/data/uploads` is at `./restore/<run id>/data/uploads`, database copies under
`./restore/<run id>/staging/<source>/`.

Use it to fetch one file, to inspect a snapshot, or to check that backups restore. The controller
also queues one as a monthly drill.

### Over live data, with `recover`

`backup-agent recover` restores in place through the drivers. It needs only the agent's recovery
kit (download it from the UI), the operator key and Docker. It does not use the agent's state or
talk to the controller, so it also works after the agent host is lost.

The UI builds the command (Restore… → *On a new machine*) pinned to a snapshot ID the worker saw
first. For a Compose app, mount each volume at the path it had in the backup agent and leave out
`--root`:

```sh
docker compose stop app backup-agent
docker run --rm -it --user 0:0 \
  -v myapp_app-data:/data \
  -v "$PWD/<agent>-recovery.age:/in/kit.age:ro" \
  -v "$PWD/operator.key:/in/operator.key:ro" \
  ghcr.io/hilmoo/backuperrr-agent:0.0.1 recover --kit /in/kit.age --identity /in/operator.key --snapshot <id>
docker compose start app backup-agent
```

It prints a plan: every path it replaces, every database it restores, every hook it runs and
every `${VAR}` that is unset. It does nothing until you type `yes`. Read the plan: the snapshot
was written by the agent, which an attacker may have controlled.

- `--list` lists the snapshots and exits.
- `--source <name>` (repeatable) restores only some sources.
- `-e VAR=…` passes the variables the sources need (for example `PGPASSWORD`); `--network`
  reaches a database.
- Files are written as the user `recover` runs as. Run it as the app's user when that is root or
  1000 (the image's work dir `/restore` belongs to 1000); otherwise run it as `0:0` and `chown`
  the restored paths afterwards.
- Stopping the agent keeps a scheduled backup from reading a half-restored state.

Every flag: [reference.md](../reference.md#backup-agent-recover).

### Restore on a new machine

When the agent host is gone or untrusted, start the app's Compose project on a new machine with
empty volumes, then run the same `recover` command there. If the backup box is down too, read
storage directly with `--repo storage` (or `--repo copy`) and an rclone config that can read it:

```sh
docker run --rm -it --user 0:0 \
  -v myapp_app-data:/data \
  -v "$HOME/.config/rclone:/config/rclone:ro" -e RCLONE_CONFIG=/config/rclone/rclone.conf \
  -v "$PWD/<agent>-recovery.age:/in/kit.age:ro" \
  -v "$PWD/operator.key:/in/operator.key:ro" \
  ghcr.io/hilmoo/backuperrr-agent:0.0.1 recover --kit /in/kit.age --identity /in/operator.key \
    --snapshot <id> --repo storage
```

Then create a new agent for the new host, or **Reset enrollment** on the old one and start it
with a fresh `/state`. After a reset the worker waits for approval of the new key: on the backup
box run `backup-worker rekey list`, compare the fingerprint with the one in the **agent's log**
(the `key fingerprint` on its `agent starting` line), not the UI, then
`backup-worker rekey approve <agent> --fingerprint <fingerprint>`.

### Without any of this system

`backupctl recovery open <kit> --identity operator.key` prints the restic commands that open the
repo and its copy. Plain `restic restore` brings back the files and the staged database copies.
