# Backup box

Four containers: a TLS proxy (Caddy), the controller, the append-only gateway (rclone, no custom
code) and the worker. Host and network choices (VPS or home machine, public HTTPS or a private
network) do not change anything here.

## Who holds what

| Part | Holds | Can reach |
|---|---|---|
| Controller | token hashes, age ciphertext, SQLite DB, notifier settings (env) | nothing outbound except notifications |
| Gateway | its own storage credential (append-only use), the logins (read-only volume) | main storage |
| Worker | full storage credentials (main + copy), `identity.age`, its state DB, the logins (read-write) | main and copy storage, the controller, the deadman URL |
| Agent | its age identity, `credentials.json` (gateway login + its repo password), its token | controller, gateway |
| You (offline) | the operator key; it opens the recovery kits | |

## First-time setup

1. On your laptop: `backupctl keygen --out operator.key --pub operator.pub`. Keep
   `operator.key` offline. Copy `operator.pub` to `deploy/backup-box/worker/`.
2. `backupctl keygen --out deploy/backup-box/worker/identity.age`.
3. Fill `.env` from `.env.example`, `worker/config.yaml` from `worker/config.example.yaml`, and
   both `rclone.conf` files (the gateway's with a key that should not delete, the worker's with
   full access).
4. `docker compose up -d`.
5. Open the UI, create an agent and start it with the token it shows. Nothing else per agent:
   the worker creates the repo, the gateway login and the passwords, and seals the agent's share
   to the agent's own key.
6. Download the agent's recovery kit from the UI and store it with your operator key.

If everything else is gone: `backupctl recovery open <kit> --identity operator.key` prints the
plain restic commands that restore from storage.
