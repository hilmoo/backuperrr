# `sqlite` driver

Backs up one SQLite database while the app keeps running, through SQLite's online backup API.

Image: `backuperrr-agent`.

## Configuration

```yaml
sources:
  - name: db
    driver: sqlite
    sqlite:
      path: /data/app.sqlite3
```

| Field | Required | Meaning |
|---|---|---|
| `path` | yes | absolute path of the database file |

One database per source. Mount the folder that holds the database, not just the file, so the
agent also sees its `-wal` and `-shm` files. The agent's user must be able to read all three.

## Backup

1. **Validate**: the database file exists.
2. **Prepare**: the database is opened read-only and copied with the online backup API into
   `/staging/<source>/<file name>`. While the app holds a write lock, the copy retries for up to
   30 s. A read-only open fails on a stopped app whose WAL is gone; then the file is copied
   plainly instead. The plain copy fails if a `-wal` file exists or appears during the copy, since
   that means the app is writing.
3. **Verify**: `PRAGMA integrity_check` on the copy must say `ok`.
4. restic backs up the copy, not the live file.

## Restore

**Into the restore folder (UI):** the copy is at
`<restore_dir>/<run id>/staging/<source>/<file name>`. The restore fails at `verify_restore`
if `integrity_check` on it fails. You can open it with `sqlite3` or copy it into place yourself.

**In place (`recover`, or `backup-agent restore --in-place`):** the restored copy is written to
`<path>.restore-tmp`, the live `-wal` and `-shm` are deleted (SQLite would otherwise replay them
into the restored file), and the copy is renamed over the live file. Restored files belong to the
user the restore runs as.

The driver does not stop the app. Stop it first, or it keeps writing to the old file:

```sh
docker compose stop app backup-agent
docker run --rm -it --user 0:0 -v myapp_app-data:/data \
  -v "$PWD/<agent>-recovery.age:/in/kit.age:ro" -v "$PWD/operator.key:/in/operator.key:ro" \
  ghcr.io/hilmoo/backuperrr-agent:0.0.1 recover --kit /in/kit.age --identity /in/operator.key \
    --snapshot <id> --source db
docker compose start app backup-agent
```
