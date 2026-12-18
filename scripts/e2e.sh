#!/usr/bin/env bash
# Needs go, restic, rclone, curl, jq and sqlite3. Uses its own temp dir and ports, not data/.
set -euo pipefail
unset RESTIC_REPOSITORY RESTIC_PASSWORD RESTIC_PASSWORD_FILE AGENT_MANIFEST WORKER_SCRATCH_DIR

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
WORK="$(mktemp -d /tmp/backuperrr-e2e.XXXXXX)"
CTRL_PORT="${E2E_CONTROLLER_PORT:-18080}"
GW_PORT="${E2E_GATEWAY_PORT:-18321}"
API="http://127.0.0.1:${CTRL_PORT}/api"
ADMIN_TOKEN="e2e-admin-token"
PIDS=()

source "$ROOT/scripts/lib.sh"

cleanup() {
  for pid in "${PIDS[@]}"; do kill "$pid" 2>/dev/null || true; done
  wait 2>/dev/null || true
  if [ "${E2E_KEEP:-}" = "" ]; then rm -rf "$WORK"; else echo "kept $WORK"; fi
}
trap cleanup EXIT

on_fail() { for f in "$WORK"/*.log; do echo "--- $f"; tail -n 30 "$f"; done; }

log "build"
mkdir -p "$WORK"/{bin,storage,auth,data,app,restore,agent,worker}
(cd "$ROOT" && go build -o "$WORK/bin/controller" ./packages/controller/cmd \
  && go build -o "$WORK/bin/worker" ./packages/worker/cmd \
  && go build -o "$WORK/bin/agent" ./packages/agent/cmd \
  && go build -o "$WORK/bin/backupctl" ./packages/backupctl/cmd)
touch "$WORK/auth/htpasswd"
"$WORK/bin/backupctl" keygen --out "$WORK/operator.key" --pub "$WORK/operator.pub" >/dev/null
"$WORK/bin/backupctl" keygen --out "$WORK/worker/identity.age" >/dev/null
echo "hello" > "$WORK/data/hello.txt"
sqlite3 "$WORK/app/app.sqlite3" "CREATE TABLE t (v TEXT); INSERT INTO t VALUES ('kept');"

log "start controller and gateway"
DATABASE_URL="file:$WORK/controller.db" MIGRATE_ON_START=true SECRET=e2e-secret ADMIN_PASSWORD=e2e-admin \
  ADMIN_TOKEN="$ADMIN_TOKEN" WORKER_TOKEN=e2e-worker-token LISTEN_ADDR="127.0.0.1:${CTRL_PORT}" \
  PUBLIC_URL="http://127.0.0.1:${CTRL_PORT}" CHECK_INTERVAL=2s ANOMALY_MIN_HISTORY=2 \
  "$WORK/bin/controller" serve >"$WORK/controller.log" 2>&1 &
PIDS+=($!)
rclone serve restic --append-only --private-repos --htpasswd "$WORK/auth/htpasswd" \
  --addr "127.0.0.1:${GW_PORT}" "$WORK/storage" >"$WORK/gateway.log" 2>&1 &
PIDS+=($!)
wait_for 30 "controller health" curl -sf "http://127.0.0.1:${CTRL_PORT}/api/health"

log "start worker"
cat >"$WORK/worker/config.yaml" <<YAML
state_db: $WORK/worker/state.db
identity_file: $WORK/worker/identity.age
recovery_recipients_file: $WORK/operator.pub
storage_root: $WORK/storage
gateway_url: http://127.0.0.1:${GW_PORT}
gateway_htpasswd: $WORK/auth/htpasswd
max_snapshot_skew: 24h
retention: { keep_within: 336h, keep_daily: 7, keep_weekly: 4, keep_monthly: 12 }
schedule: { freshness: "@every 3s", prune: "@every 5s" }
repos: []
YAML
WORKER_CONFIG="$WORK/worker/config.yaml" WORKER_CONTROLLER_URL="$API" WORKER_TOKEN=e2e-worker-token \
  WORKER_SYNC_INTERVAL=2s WORKER_SCRATCH_DIR="$WORK/worker/scratch" \
  "$WORK/bin/worker" run >"$WORK/worker.log" 2>&1 &
PIDS+=($!)

log "create agent"
TOKEN=$("$WORK/bin/backupctl" --controller-url "$API" --admin-token "$ADMIN_TOKEN" \
  agent create e2e --schedule "0 3 * * *" --max-age 1h --token-only)
AGENT_ID=$(agent_id_by_name e2e)
[ -n "$AGENT_ID" ] || fail "agent not listed"

log "start agent: it enrolls, the worker provisions"
cat >"$WORK/agent.yaml" <<YAML
schedule: "0 3 * * *"
restore_dir: $WORK/restore
sources:
  - { name: data, driver: files, files: { paths: [$WORK/data] } }
  - { name: app, driver: sqlite, sqlite: { path: $WORK/app/app.sqlite3 } }
YAML
AGENT_CONTROLLER_URL="$API" AGENT_TOKEN="$TOKEN" AGENT_CONFIG="$WORK/agent.yaml" \
  AGENT_STATE_DIR="$WORK/agent/state" AGENT_STAGING_DIR="$WORK/agent/staging" AGENT_SYNC_INTERVAL=2s \
  "$WORK/bin/agent" run >"$WORK/agent.log" 2>&1 &
PIDS+=($!)
CREDS="$WORK/agent/state/credentials.json"
wait_for 90 "agent ready" agent_status_is DB_SCHEMA_AGENT_STATUS_READY
wait_for 20 "credentials stored" test -f "$CREDS"
grep -q "^e2e:" "$WORK/auth/htpasswd" || fail "no gateway login for e2e"
rpc AgentService/AgentRecoveryKitGet "{\"agentId\":\"$AGENT_ID\"}" | jq -r .data.ciphertext >"$WORK/kit.age"
KIT=$("$WORK/bin/backupctl" recovery open "$WORK/kit.age" --identity "$WORK/operator.key")
grep -q "RESTIC_PASSWORD" <<<"$KIT" \
  || fail "recovery kit does not open with the operator key"

log "run now x3 (each waits for the previous report)"
for i in 1 2 3; do
  echo "change $i" >> "$WORK/data/hello.txt"
  run_now_and_wait
done

log "worker lists the snapshots"
wait_for 30 "snapshots listed" snapshots_at_least 3
SNAP=$(latest_snapshot_id)

log "restore from the UI into the restore dir"
restore_and_wait "$SNAP"
RESTORED=$(find "$WORK/restore" -path "*$WORK/data/hello.txt" | head -1)
[ -n "$RESTORED" ] && grep -q "change 3" "$RESTORED" || fail "restored file missing or old"
grep -q hello "$WORK/data/hello.txt" || fail "live data changed"

log "recover on a clean machine: only the kit, the operator key and an empty state dir"
mkdir -p "$WORK/clean-state"
env -u AGENT_CONTROLLER_URL -u AGENT_TOKEN AGENT_STATE_DIR="$WORK/clean-state" AGENT_CONFIG="$WORK/none.yaml" \
  "$WORK/bin/agent" recover --kit "$WORK/kit.age" --identity "$WORK/operator.key" --snapshot "$SNAP" \
  --root "$WORK/clean" --work-dir "$WORK/recover-work" --yes >"$WORK/recover.log" 2>&1 \
  || fail "recover failed"
grep -q "change 3" "$WORK/clean$WORK/data/hello.txt" || fail "recover did not restore the files source"
[ "$(sqlite3 "$WORK/clean$WORK/app/app.sqlite3" "SELECT v FROM t")" = kept ] \
  || fail "recover did not restore the sqlite source"
[ -z "$(ls -A "$WORK/clean-state")" ] || fail "recover wrote agent state"

log "ransomware: most files change at once"
for i in $(seq 1 40); do echo "file $i" > "$WORK/data/f$i.txt"; done
run_now_and_wait
wait_for 20 "backup_anomaly alert" has_open_alert BACKUP_ANOMALY

log "attack: the agent's gateway login uploads junk dated in the past"
echo junk > "$WORK/junk.txt"
export RESTIC_CACHE_DIR="$WORK/cache"
upload_backdated_junk "$CREDS" "$WORK/junk.txt" e2e
if agent_can_forget "$CREDS" "$SNAP"; then
  fail "the agent's login could delete a snapshot"
fi
wait_for 30 "snapshot_date_mismatch alert" has_open_alert SNAPSHOT_DATE_MISMATCH
sleep 8
real=$(restic_as_agent "$CREDS" snapshots --json | jq '[.[] | select(any(.paths[]; endswith("/data")))] | length')
[ "$real" -ge 4 ] || fail "a real snapshot is gone ($real left)"
grep -q "skipping prune: repo is on hold" "$WORK/worker.log" || fail "prune did not skip the held repo"

log "PASS"
