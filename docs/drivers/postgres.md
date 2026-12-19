# `postgres` driver

Backs up one PostgreSQL database over the network with `pg_dump`, and restores it with
`pg_restore` and `psql` in one transaction.

Image: `backuperrr-agent-postgres`. It ships the newest PostgreSQL client (`POSTGRES_CLIENT` in
the `Dockerfile`), because `pg_dump` refuses a server newer than itself.

## Configuration

```yaml
sources:
  - name: db
    driver: postgres
    postgres:
      host: ${PGHOST}
      port: 5432
      user: app
      database: app
      password: ${PGPASSWORD}
      sslmode: prefer
      timeout: 30m
```

| Field | Required | Meaning |
|---|---|---|
| `host` | yes | server host name or address |
| `port` | no | default `5432` |
| `user` | yes | role to connect as; it must be able to read everything in the database |
| `database` | yes | one database per source; add a source per database |
| `password` | no | exactly one `${VAR}`, never the password itself |
| `password_file` | no | absolute path to a file holding the password; instead of `password` |
| `sslmode` | no | passed as `PGSSLMODE` |
| `timeout` | no | per `pg_dump`, `pg_restore` or `psql` call; default `5m` |

`${VAR}` in any field expands from the agent's environment. `password` must be a reference
because `agent.yaml` is reported to the controller and stored in every snapshot unexpanded.

The settings go to the tools as `PGHOST`, `PGPORT`, `PGUSER`, `PGDATABASE`, `PGPASSWORD` and
`PGSSLMODE`, never in argv. Every other inherited `PG*` variable (`PGSERVICE`, `PGPASSFILE`, …) is
dropped, so the source settings are the only target.

## Docker Compose

The agent joins the database's network and reaches it by service name:

```yaml
services:
  db:
    image: postgres:18
    environment:
      POSTGRES_USER: app
      POSTGRES_DB: app
      POSTGRES_PASSWORD: ${PGPASSWORD:?set PGPASSWORD in .env}
    volumes:
      - db-data:/var/lib/postgresql

  backup-agent:
    image: ghcr.io/hilmoo/backuperrr-agent-postgres:0.0.1
    command: [run]
    environment:
      AGENT_CONTROLLER_URL: https://backup.example.com/api
      AGENT_TOKEN: ${AGENT_TOKEN:?set AGENT_TOKEN in .env}
      PGHOST: db
      PGPASSWORD: ${PGPASSWORD:?set PGPASSWORD in .env}
    volumes:
      - backup-agent-state:/state
      - backup-agent-staging:/staging
      - ./restore:/restore
      - ./agent.yaml:/etc/backup-agent/agent.yaml:ro
    restart: unless-stopped

volumes:
  db-data:
  backup-agent-state:
  backup-agent-staging:
```

No data volume is mounted: the dump comes over the network. For a database in another Compose
project, join its network as an `external` network.

## Backup

1. **Validate**: `pg_dump`, `pg_restore` and `psql` are installed, and `psql -c 'SELECT 1'`
   connects.
2. **Prepare**: `pg_dump --format=custom --compress=0` writes `/staging/<source>/database.dump`.
   The dump is a consistent snapshot of the database; the app keeps running. It is uncompressed
   so restic can deduplicate it between runs.
3. **Verify**: `pg_restore --list` on the dump must list at least one entry.

Roles and other cluster-wide objects are not in a database dump.

## Restore

**Into the restore folder (UI):** the dump is at
`<restore_dir>/<run id>/staging/<source>/database.dump`, checked with `pg_restore --list`.
Load it yourself with `pg_restore`, for example into a scratch database to look at old rows.

**In place (`recover`, or `backup-agent restore --in-place`):**

1. `psql` checks the server answers.
2. `pg_restore --clean --if-exists` turns the dump into SQL that drops and recreates each object
   in it, and `psql --single-transaction -v ON_ERROR_STOP=1` runs that SQL on the configured
   database.

- Any error rolls the whole restore back and leaves the database as it was.
- Tables and other objects created after the backup are not in the dump, so they stay.
- The database must already exist, and the roles that own objects in the dump must exist.
- For servers before 17 the driver drops the `SET transaction_timeout` line newer clients emit.
- Stop the app first; it would otherwise wait on, or fail against, the restore's locks.

```sh
docker compose stop app backup-agent
docker run --rm -it --network myapp_default \
  -e PGHOST=db -e PGPASSWORD \
  -v "$PWD/<agent>-recovery.age:/in/kit.age:ro" -v "$PWD/operator.key:/in/operator.key:ro" \
  ghcr.io/hilmoo/backuperrr-agent-postgres:0.0.1 recover --kit /in/kit.age --identity /in/operator.key \
    --snapshot <id> --source db
docker compose start app backup-agent
```

`-e PGPASSWORD` takes the value from your shell; without it, `recover` lists `${PGPASSWORD}` as
unset in its plan. No volume and no `--user` are needed: only the database changes.

**On a new server:** start an empty PostgreSQL with the same database name and roles, then run the
same command against it.
