Put these here (all gitignored):

- `config.yaml`: copy `config.example.yaml` and adjust `storage_root`, `copy_root`, `gateway_url`
  and retention.
- `identity.age`: the worker's own age key, `backupctl keygen --out identity.age`. It encrypts the
  repo passwords in the worker's state; without it a copy of `worker-state` is useless.
- `operator.pub`: the public half of your operator key (`backupctl keygen --out operator.key
  --pub operator.pub` on your laptop; keep `operator.key` offline). Every recovery kit is
  sealed to it.
- `rclone.conf`: the main storage remote with a key that can delete, and the copy remote if any.

Run worker commands with `docker compose exec worker backup-worker <command>`: `repo list`,
`hold list`, `hold clear <name>`, `adopt <name> --repository ... --password-file ...`,
`provision retry <name>` and `repo delete <name> --confirm <name>`.
