# `files` driver

Backs up files and folders as they are. Use it for uploads, config and anything an app does not
keep open for writing. For databases use a database driver: a database copied while it is being
written can come back corrupt.

Image: `backuperrr-agent`.

## Configuration

```yaml
sources:
  - name: uploads
    driver: files
    files:
      paths: [/data/uploads, /data/config.json]
      excludes: ["*.tmp", /data/uploads/cache]
```

| Field | Required | Meaning |
|---|---|---|
| `paths` | yes | absolute files or folders to back up |
| `excludes` | no | restic `--exclude` patterns |

No path may overlap `restore_dir`.

## Backup

1. **Validate**: every path must open. A missing path fails the run at `validate`.
2. restic reads the paths directly. Nothing is copied to staging.

The files are read while the app may be writing them. If the app needs a quiet moment, add
`pre_backup` and `post_backup` hooks (`post_backup` always runs). Hooks run inside the agent
container, as argv without a shell, so they can only call what the image has; an HTTP call with
`wget` to an app's maintenance endpoint is one way.

## Restore

**Into the restore folder (UI):** each path appears under `<restore_dir>/<run id>/<path>`, for
example `./restore/<run id>/data/uploads`. The restore fails at `verify_restore` if one of the
configured paths is missing from it.

**In place (`recover`, or `backup-agent restore --in-place`):** per path, the snapshot's copy is
written to `<path>.restore-tmp`, the live path is renamed to `<path>.restore-old`, the copy is
renamed in, and the old one is removed. Missing parent folders are created.

- The whole path is replaced: files that are live but not in the snapshot are gone afterwards,
  including files the `excludes` left out of the backup.
- Paths are replaced one after another, not all at once.
- Restoring a folder needs free space for a second copy of it.
- Restored files belong to the user the restore runs as.

Stop the app first. With Compose:

```sh
docker compose stop app backup-agent
docker run --rm -it --user 0:0 -v myapp_app-data:/data \
  -v "$PWD/<agent>-recovery.age:/in/kit.age:ro" -v "$PWD/operator.key:/in/operator.key:ro" \
  ghcr.io/hilmoo/backuperrr-agent:1.0.0 recover --kit /in/kit.age --identity /in/operator.key \
    --snapshot <id> --source uploads
docker compose start app backup-agent
```

To bring back a single file, restore into the restore folder from the UI and copy that file
yourself.
