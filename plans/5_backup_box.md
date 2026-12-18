# 5. Backup box: gateway, deployment, secrets

The backup box runs four containers: a TLS proxy, the controller, the gateway (rclone, no custom
code) and the worker. This plan covers how they share and split secrets after enrollment
(D1). Host and network choices (VPS or home machine, public HTTPS or a private network) stay open
and don't change anything here.

## 1. Who holds what (after this plan)

| Part | Holds | Can reach |
|---|---|---|
| Controller | token hashes, age ciphertext, SQLite DB, notifier settings (env) | nothing outbound except notifications |
| Gateway | its own storage credential (append-only use), `htpasswd` (read-only mount) | main storage |
| Worker | full storage credentials (main + copy), `identity.age`, `state_db`, `htpasswd` (read-write) | main + copy storage, controller (`WorkerSync`), deadman URL |
| Agent | `identity.age`, `credentials.json` (gateway login + its repo password), token | controller, gateway |
| You (offline) | operator age key; decrypts the recovery kits | |

The controller gets no volume shared with the gateway or the worker. The only path from the
controller to a secret is ciphertext it cannot open.

## 2. `compose.yaml` changes

- New named volume `gateway-auth`: mounted **read-write** in the worker at `/gateway-auth`,
  **read-only** in the gateway at `/etc/gateway/auth`. Gateway flag:
  `--htpasswd=/etc/gateway/auth/htpasswd`.
- The gateway keeps `rclone.conf` from `deploy/backup-box/gateway/` (its own storage credential).
- The worker gets `identity.age` and `rclone.conf` from `deploy/backup-box/worker/` (read-only);
  the state stays in the `worker-state` volume.
- The controller gets new env vars: `NOTIFY_WEBHOOK_URL`, `SMTP_*`, `PUBLIC_URL` (for links in
  notifications and the agent snippet).
- The worker starts with an empty `htpasswd` if the file is missing, so a fresh box comes up
  without manual files.

## 3. First-time setup (replaces most of `backupctl app add`)

1. `age-keygen -o operator.key` on your laptop and keep it offline. Put the public key into the
   worker config as `recovery_recipients`.
2. `age-keygen -o deploy/backup-box/worker/identity.age`.
3. Fill `deploy/backup-box/.env` and both `rclone.conf` files (the gateway's with a key that
   should not delete; the worker's with full access).
4. `docker compose up -d`.
5. Open the UI, create an agent, start it with the shown token. No other per-app step.

Update `deploy/backup-box/*/README.md` and the root README to describe this flow.

## 4. `backupctl`

Its `app add` job moves into the UI + worker. Keep the module, but reduce it to things that run
on your laptop with the operator key:

- `backupctl recovery open <kit.age>`: decrypts a recovery kit and prints the restore commands
  for plain restic, the "everything is gone" path.
- `backupctl agent create`: the same as the UI wizard, through the admin API, for scripts.

Remove `appadd` once enrollment works end to end. The old flow stays usable meanwhile through the
agent's manual mode (3_agent.md §1).

## 5. Devcontainer and `task dev`

- The dev gateway (`:8321`) reads `data/gateway-auth/htpasswd`; the dev worker writes it.
- `task dev:seed` creates the dev operator key and worker identity under `data/`, creates agent
  `dev` through the admin API, and writes `AGENT_TOKEN` into `.env`, so `task dev` shows the full
  enrollment flow locally.
- Add an `e2e` task that runs: create agent → start agent → wait for ready → backup → UI restore →
  backdated-junk attack → assert alerts.

## 6. CI and images

- One `agent` image with the generic drivers (files, sqlite, command) and `restic`. Platform- or
  app-specific images (with `pg_dump` and so on) come later.
- Add the `e2e` task to CI (it needs restic and rclone, which are already in devbox).
- Stamp versions with `--build-arg VERSION` (existing TODO).

## 7. Order of work

§2 volumes + §5 dev wiring alongside worker provisioning → §3 docs → §4 backupctl reduction →
§6 CI e2e.
