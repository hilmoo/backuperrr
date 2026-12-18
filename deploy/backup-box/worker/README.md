Put these here (all gitignored):

- `config.yaml`: copy `worker/config.example.yaml`, set `state_db: /state/worker.db`, and point
  each repo at the bucket directly, e.g. `repository: rclone:s3:my-backups/vaultwarden`.
- `rclone.conf`: the S3 remote (a key that can delete) and the cloud drive remote.
- `<app>.password` and `<app>.copy.password`: from `backupctl app add` (`worker.password`).
