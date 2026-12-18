#!/usr/bin/env bash
# Usage: dev-scenario.sh restore|ransomware|tamper. Runs against the stack started by `task dev`.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
set -a
source "$ROOT/.env"
set +a

API="${AGENT_CONTROLLER_URL:?set AGENT_CONTROLLER_URL in .env}"
AGENT_NAME="${DEV_AGENT_NAME:-dev}"
SAMPLE_DIR="${DEV_SAMPLE_DIR:-$ROOT/data/sample}"
CREDS="${DEV_CREDENTIALS:-$ROOT/data/agent/state/credentials.json}"
RESTORE_DIR="${DEV_RESTORE_DIR:-$ROOT/data/agent/restore}"
SCENARIO_PREFIX="scenario-"

source "$ROOT/scripts/lib.sh"

remove_scenario_files() { rm -f "$SAMPLE_DIR/${SCENARIO_PREFIX}"*; }
trap remove_scenario_files EXIT

require_ready_agent() {
  AGENT_ID=$(agent_id_by_name "$AGENT_NAME")
  [ -n "$AGENT_ID" ] || fail "agent $AGENT_NAME not found; run task dev:seed"
  agent_status_is DB_SCHEMA_AGENT_STATUS_READY || fail "agent $AGENT_NAME is not ready; is task dev running?"
  [ -f "$CREDS" ] || fail "no agent credentials at $CREDS"
}

scenario_restore() {
  log "backup a marked file, change it, then restore the first snapshot"
  local marker="restore-$(date +%s)"
  echo "$marker" > "$SAMPLE_DIR/${SCENARIO_PREFIX}marker.txt"
  run_now_and_wait
  wait_for 60 "snapshot listed" snapshots_at_least 1
  local snap
  snap=$(latest_snapshot_id)
  echo "changed after backup" > "$SAMPLE_DIR/${SCENARIO_PREFIX}marker.txt"
  restore_and_wait "$snap"
  local restored
  restored=$(find "$RESTORE_DIR" -name "${SCENARIO_PREFIX}marker.txt" | head -1)
  [ -n "$restored" ] && grep -q "$marker" "$restored" || fail "restored marker missing or wrong in $RESTORE_DIR"
  echo "restored $restored"
}

scenario_ransomware() {
  log "change many files at once, then back up"
  local i
  for i in $(seq 1 40); do echo "file $i" > "$SAMPLE_DIR/${SCENARIO_PREFIX}$i.txt"; done
  run_now_and_wait
  wait_for 60 "backup_anomaly alert" has_open_alert BACKUP_ANOMALY
  echo "BACKUP_ANOMALY is open; check the alerts page"
}

scenario_tamper() {
  log "the agent's gateway login uploads junk dated in the past"
  local junk
  junk=$(mktemp)
  echo junk > "$junk"
  RESTIC_CACHE_DIR="$(mktemp -d)" upload_backdated_junk "$CREDS" "$junk" "$AGENT_NAME"
  rm -f "$junk"
  local snap
  snap=$(latest_snapshot_id)
  if agent_can_forget "$CREDS" "$snap"; then fail "the agent's login could delete a snapshot"; fi
  wait_for 120 "snapshot_date_mismatch alert" has_open_alert SNAPSHOT_DATE_MISMATCH
  echo "SNAPSHOT_DATE_MISMATCH is open; the repo is on hold"
}

case "${1:-}" in
  restore | ransomware | tamper) require_ready_agent; "scenario_$1" ;;
  *) echo "usage: $0 restore|ransomware|tamper" >&2; exit 2 ;;
esac
log "DONE"
