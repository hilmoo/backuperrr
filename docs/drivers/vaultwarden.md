# `vaultwarden` driver

Backs up a running [Vaultwarden](https://github.com/dani-garcia/vaultwarden) with a SQLite
database: the database, attachments, `config.json` and the RSA key.

Image: `backuperrr-agent`.

## Configuration

```yaml
sources:
  - name: vault
    driver: vaultwarden
    vaultwarden:
      data_folder: /data
```

| Field | Default | Vaultwarden variable |
|---|---|---|
| `data_folder` | required | `DATA_FOLDER` |
| `database_url` | `<data_folder>/db.sqlite3` | `DATABASE_URL`; a path or `sqlite://` URL |
| `attachments_folder` | `<data_folder>/attachments` | `ATTACHMENTS_FOLDER` |
| `sends_folder` | `<data_folder>/sends` | `SENDS_FOLDER` |
| `rsa_key_filename` | `<data_folder>/rsa_key` | `RSA_KEY_FILENAME`, the prefix of `rsa_key.pem` |
| `config_file` | `<data_folder>/config.json` | `CONFIG_FILE` |
| `include_sends` | `false` | also back up the sends folder |

Set a field only when you changed the matching variable in Vaultwarden. Every path must be
absolute, as the agent sees it.

**SQLite only.** For a PostgreSQL `DATABASE_URL`, back up the database with a
[`postgres`](postgres.md) source and the data folder with a [`files`](files.md) source. MySQL is
not supported.

## Docker Compose

Mount the data folder read-only and run the agent as Vaultwarden's user, so it can read
everything Vaultwarden writes. The official image runs as root:

```yaml
services:
  vaultwarden:
    image: vaultwarden/server:1.37.5
    environment:
      DOMAIN: https://vault.example.com
    volumes:
      - vaultwarden-data:/data
    restart: unless-stopped

  backup-agent:
    image: ghcr.io/hilmoo/backuperrr-agent:1.0.0
    command: [run]
    user: "0:0"
    environment:
      AGENT_CONTROLLER_URL: https://backup.example.com/api
      AGENT_TOKEN: ${AGENT_TOKEN:?set AGENT_TOKEN in .env}
    volumes:
      - vaultwarden-data:/data:ro
      - backup-agent-state:/state
      - backup-agent-staging:/staging
      - ./restore:/restore
      - ./agent.yaml:/etc/backup-agent/agent.yaml:ro
    restart: unless-stopped

volumes:
  vaultwarden-data:
  backup-agent-state:
  backup-agent-staging:
```

## Backup

Vaultwarden keeps running.

1. **Validate**: `data_folder` is a folder and the database file starts with the SQLite header.
2. **Prepare**: the database is copied with SQLite's online backup API into
   `/staging/<source>/db.sqlite3` (the same way as the [`sqlite`](sqlite.md) driver). Then the
   attachments folder, `config.json`, `rsa_key.pem` (and the older `rsa_key.pub.pem`, `.der`,
   `.pub.der` files) and, with `include_sends`, the sends folder are added as they are, each only
   if it exists.
3. **Verify**: `PRAGMA integrity_check` on the database copy.

Not backed up: the icon cache, and sends unless `include_sends`.

Mind what is in the snapshot:

- `config.json` can hold the admin token and SMTP password in plain text. The snapshot is
  encrypted, but anyone with the repo password can read them.
- Without `rsa_key.pem` every session is logged out after a restore, so keep it in the backup.

## Restore

**Into the restore folder (UI):** the database copy is at
`<restore_dir>/<run id>/staging/<source>/db.sqlite3`, the other files at their paths under
`<restore_dir>/<run id>/`. Besides `integrity_check`, every row of the `attachments` table must
have its file (`<attachments>/<cipher_uuid>/<id>`) in the restored copy. Files are read after the
database is copied, so an attachment deleted in between is missing; the restore then fails at
`verify_restore` and names it.

**In place:** the database is swapped in and its old `-wal` and `-shm` removed, then each other
path the snapshot has replaces the live one. Live paths the snapshot does not have (for example
attachments uploaded since) stay. The agent never stops or starts Vaultwarden: **stop it
yourself**.

The agent's own data mount is read-only, so restore with `recover`, with Vaultwarden stopped and
its data mounted read-write. Run it as Vaultwarden's user, which then owns the restored files:

```sh
docker compose stop vaultwarden backup-agent
docker run --rm -it --user 0:0 -v <project>_vaultwarden-data:/data \
  -v "$PWD/<agent>-recovery.age:/in/kit.age:ro" -v "$PWD/operator.key:/in/operator.key:ro" \
  ghcr.io/hilmoo/backuperrr-agent:1.0.0 recover --kit /in/kit.age --identity /in/operator.key --snapshot <id>
docker compose start vaultwarden backup-agent
```

`<project>` is the Compose project name (`docker volume ls` shows the full volume name). On a new
machine, the same command restores onto an empty volume; start Vaultwarden afterwards.
