#!/usr/bin/env bash
# End-to-end check of the whole flow on one machine, with no shared state with `task dev`:
# controller + append-only gateway + worker + agent, then create agent -> enroll -> provision ->
# backup -> UI restore -> backdated junk -> alerts. Needs go, restic, rclone, curl and jq.
set -euo pipefail
unset RESTIC_REPOSITORY RESTIC_PASSWORD RESTIC_PASSWORD_FILE AGENT_MANIFEST WORKER_SCRATCH_DIR

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
WORK="$(mktemp -d /tmp/backuperrr-e2e.XXXXXX)"
CTRL_PORT="${E2E_CONTROLLER_PORT:-18080}"
GW_PORT="${E2E_GATEWAY_PORT:-18321}"
API="http://127.0.0.1:${CTRL_PORT}/api"
ADMIN_TOKEN="e2e-admin-token"
PIDS=()

cleanup() {
  for pid in "${PIDS[@]}"; do kill "$pid" 2>/dev/null || true; done
  wait 2>/dev/null || true
  if [ "${E2E_KEEP:-}" = "" ]; then rm -rf "$WORK"; else echo "kept $WORK"; fi
}
trap cleanup EXIT

log() { printf '\n== %s\n' "$*"; }
fail() { echo "FAIL: $*" >&2; for f in "$WORK"/*.log; do echo "--- $f"; tail -n 30 "$f"; done; exit 1; }

rpc() { # rpc <Service/Method> <json>
  curl -sf -X POST "${API}/services.controller.v1.$1" -H "Authorization: Bearer ${ADMIN_TOKEN}" \
    -H 'Content-Type: application/json' -d "$2"
}

wait_for() { # wait_for <seconds> <description> <command...>
  local deadline=$((SECONDS + $1)) what=$2; shift 2
  until "$@" >/dev/null 2>&1; do
    [ $SECONDS -lt $deadline ] || fail "timed out waiting for: $what"
    sleep 1
  done
}

log "build"
mkdir -p "$WORK"/{bin,storage,auth,data,restore,agent,worker}
(cd "$ROOT" && go build -o "$WORK/bin/controller" ./packages/controller/cmd \
  && go build -o "$WORK/bin/worker" ./packages/worker/cmd \
  && go build -o "$WORK/bin/agent" ./packages/agent/cmd \
  && go build -o "$WORK/bin/backupctl" ./packages/backupctl/cmd)
touch "$WORK/auth/htpasswd"
"$WORK/bin/backupctl" keygen --out "$WORK/operator.key" --pub "$WORK/operator.pub" >/dev/null
"$WORK/bin/backupctl" keygen --out "$WORK/worker/identity.age" >/dev/null
echo "hello" > "$WORK/data/hello.txt"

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
AGENT_ID=$(rpc AgentService/AgentList '{}' | jq -r '.data[] | select(.name=="e2e") | .id')
[ -n "$AGENT_ID" ] || fail "agent not listed"

log "start agent: it enrolls, the worker provisions"
cat >"$WORK/agent.yaml" <<YAML
schedule: "0 3 * * *"
restore_dir: $WORK/restore
sources:
  - { name: data, driver: files, files: { paths: [$WORK/data] } }
YAML
AGENT_CONTROLLER_URL="$API" AGENT_TOKEN="$TOKEN" AGENT_CONFIG="$WORK/agent.yaml" \
  AGENT_STATE_DIR="$WORK/agent/state" AGENT_STAGING_DIR="$WORK/agent/staging" AGENT_SYNC_INTERVAL=2s \
  "$WORK/bin/agent" run >"$WORK/agent.log" 2>&1 &
PIDS+=($!)
agent_status() { rpc AgentService/AgentGet "{\"agentId\":\"$AGENT_ID\"}" | jq -r .data.status; }
wait_for 90 "agent ready" bash -c "[ \"\$($(declare -f rpc); API=$API ADMIN_TOKEN=$ADMIN_TOKEN rpc AgentService/AgentGet '{\"agentId\":\"$AGENT_ID\"}' | jq -r .data.status)\" = DB_SCHEMA_AGENT_STATUS_READY ]"
[ -f "$WORK/agent/state/credentials.json" ] || wait_for 20 "credentials stored" test -f "$WORK/agent/state/credentials.json"
grep -q "^e2e:" "$WORK/auth/htpasswd" || fail "no gateway login for e2e"
rpc AgentService/AgentRecoveryKitGet "{\"agentId\":\"$AGENT_ID\"}" | jq -r .data.ciphertext >"$WORK/kit.age"
"$WORK/bin/backupctl" recovery open "$WORK/kit.age" --identity "$WORK/operator.key" | grep -q "RESTIC_PASSWORD" \
  || fail "recovery kit does not open with the operator key"

ok_backups() { rpc RunService/RunList "{\"agentId\":\"$AGENT_ID\",\"kind\":\"DB_SCHEMA_RUN_KIND_BACKUP\",\"limit\":50}" \
  | jq '[.data[]? | select(.status=="DB_SCHEMA_RUN_STATUS_OK")] | length'; }

log "run now x3 (each waits for the previous report)"
for i in 1 2 3; do
  echo "change $i" >> "$WORK/data/hello.txt"
  rpc AgentService/AgentRunNow "{\"agentId\":\"$AGENT_ID\"}" >/dev/null
  wait_for 60 "backup $i reported" bash -c "[ \$($(declare -f rpc ok_backups); API=$API ADMIN_TOKEN=$ADMIN_TOKEN AGENT_ID=$AGENT_ID ok_backups) -ge $i ]"
done

log "worker lists the snapshots"
snap_count() { rpc SnapshotService/SnapshotList "{\"agentId\":\"$AGENT_ID\",\"limit\":100}" | jq '.data | length'; }
wait_for 30 "snapshots listed" bash -c "[ \$($(declare -f rpc snap_count); API=$API ADMIN_TOKEN=$ADMIN_TOKEN AGENT_ID=$AGENT_ID snap_count) -ge 3 ]"
SNAP=$(rpc SnapshotService/SnapshotList "{\"agentId\":\"$AGENT_ID\",\"limit\":1}" | jq -r '.data[0].snapshotId')

log "restore from the UI into the restore dir"
CMD=$(rpc AgentService/AgentRestore "{\"agentId\":\"$AGENT_ID\",\"snapshotId\":\"$SNAP\"}" | jq -r .data.commandId)
cmd_status() { rpc CommandService/CommandList "{\"agentId\":\"$AGENT_ID\",\"limit\":20}" | jq -r ".data[] | select(.id==\"$CMD\") | .status"; }
wait_for 60 "restore command done" bash -c "[ \"\$($(declare -f rpc cmd_status); API=$API ADMIN_TOKEN=$ADMIN_TOKEN AGENT_ID=$AGENT_ID CMD=$CMD cmd_status)\" = DB_SCHEMA_COMMAND_STATUS_DONE ]"
RESTORED=$(find "$WORK/restore" -path "*$WORK/data/hello.txt" | head -1)
[ -n "$RESTORED" ] && grep -q "change 3" "$RESTORED" || fail "restored file missing or old"
grep -q hello "$WORK/data/hello.txt" || fail "live data changed"

log "ransomware: most files change at once"
for i in $(seq 1 40); do echo "file $i" > "$WORK/data/f$i.txt"; done
rpc AgentService/AgentRunNow "{\"agentId\":\"$AGENT_ID\"}" >/dev/null
wait_for 60 "backup 4 reported" bash -c "[ \$($(declare -f rpc ok_backups); API=$API ADMIN_TOKEN=$ADMIN_TOKEN AGENT_ID=$AGENT_ID ok_backups) -ge 4 ]"
open_kinds() { rpc AlertService/AlertList "{\"openOnly\":true,\"agentId\":\"$AGENT_ID\"}" | jq -r '.data[]?.kind'; }
wait_for 20 "backup_anomaly alert" bash -c "$(declare -f rpc open_kinds); API=$API ADMIN_TOKEN=$ADMIN_TOKEN AGENT_ID=$AGENT_ID open_kinds | grep -q BACKUP_ANOMALY"

log "attack: the agent's gateway login uploads junk dated in the past"
REPO_URL=$(jq -r .repository "$WORK/agent/state/credentials.json")
REPO_PW=$(jq -r .password "$WORK/agent/state/credentials.json")
echo junk > "$WORK/junk.txt"
for d in 2 3 4; do
  RESTIC_REPOSITORY="$REPO_URL" RESTIC_PASSWORD="$REPO_PW" RESTIC_CACHE_DIR="$WORK/cache" \
    restic backup --quiet --host e2e --time "$(date -d "-$d days" '+%Y-%m-%d 23:59:00')" "$WORK/junk.txt"
done
if RESTIC_REPOSITORY="$REPO_URL" RESTIC_PASSWORD="$REPO_PW" RESTIC_CACHE_DIR="$WORK/cache" \
  restic forget --quiet "$SNAP" 2>/dev/null; then
  fail "the agent's login could delete a snapshot"
fi
wait_for 30 "snapshot_date_mismatch alert" bash -c "$(declare -f rpc open_kinds); API=$API ADMIN_TOKEN=$ADMIN_TOKEN AGENT_ID=$AGENT_ID open_kinds | grep -q SNAPSHOT_DATE_MISMATCH"
sleep 8
real=$(RESTIC_REPOSITORY="$REPO_URL" RESTIC_PASSWORD="$REPO_PW" RESTIC_CACHE_DIR="$WORK/cache" \
  restic snapshots --json | jq '[.[] | select(.paths[0] | endswith("/data"))] | length')
[ "$real" -ge 4 ] || fail "a real snapshot is gone ($real left)"
grep -q "skipping prune: repo is on hold" "$WORK/worker.log" || fail "prune did not skip the held repo"

log "PASS"
