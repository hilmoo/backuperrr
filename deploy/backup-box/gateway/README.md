Put two files here (both gitignored):

- `htpasswd`: one line per app, appended from `backupctl app add` output (`htpasswd.line`).
- `rclone.conf`: the S3 remote. Its key may write and delete only under `locks/`; with bucket
  versioning on, it must not delete old versions, so a hacked gateway cannot destroy the S3 copy.
