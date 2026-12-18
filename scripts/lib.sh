#!/usr/bin/env bash
# Sourced by e2e.sh and dev-scenario.sh. Callers set API, ADMIN_TOKEN and AGENT_ID, and may define on_fail.

log() { printf '\n== %s\n' "$*"; }

fail() {
  echo "FAIL: $*" >&2
  if declare -F on_fail >/dev/null; then on_fail; fi
  exit 1
}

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

agent_id_by_name() {
  rpc AgentService/AgentList '{}' | jq -r --arg name "$1" '.data[] | select(.name==$name) | .id'
}

agent_status_is() { [ "$(rpc AgentService/AgentGet "{\"agentId\":\"$AGENT_ID\"}" | jq -r .data.status)" = "$1" ]; }

ok_backup_count() {
  rpc RunService/RunList "{\"agentId\":\"$AGENT_ID\",\"kind\":\"DB_SCHEMA_RUN_KIND_BACKUP\",\"limit\":50}" \
    | jq '[.data[]? | select(.status=="DB_SCHEMA_RUN_STATUS_OK")] | length'
}

ok_backups_at_least() { [ "$(ok_backup_count)" -ge "$1" ]; }

run_now_and_wait() {
  local want=$(($(ok_backup_count) + 1))
  rpc AgentService/AgentRunNow "{\"agentId\":\"$AGENT_ID\"}" >/dev/null
  wait_for 120 "backup reported" ok_backups_at_least "$want"
}

snapshot_count() { rpc SnapshotService/SnapshotList "{\"agentId\":\"$AGENT_ID\",\"limit\":100}" | jq '.data | length'; }

snapshots_at_least() { [ "$(snapshot_count)" -ge "$1" ]; }

latest_snapshot_id() { rpc SnapshotService/SnapshotList "{\"agentId\":\"$AGENT_ID\",\"limit\":1}" | jq -r '.data[0].snapshotId'; }

command_status_is() { # command_status_is <commandId> <status>
  [ "$(rpc CommandService/CommandList "{\"agentId\":\"$AGENT_ID\",\"limit\":20}" | jq -r --arg id "$1" '.data[] | select(.id==$id) | .status')" = "$2" ]
}

restore_and_wait() { # restore_and_wait <snapshotId>
  local cmd
  cmd=$(rpc AgentService/AgentRestore "{\"agentId\":\"$AGENT_ID\",\"snapshotId\":\"$1\"}" | jq -r .data.commandId)
  wait_for 120 "restore command done" command_status_is "$cmd" DB_SCHEMA_COMMAND_STATUS_DONE
}

has_open_alert() { # has_open_alert <kind>
  rpc AlertService/AlertList "{\"openOnly\":true,\"agentId\":\"$AGENT_ID\"}" | jq -r '.data[]?.kind' | grep -q "$1"
}

restic_as_agent() { # restic_as_agent <credentials.json> <restic args...>
  local creds=$1; shift
  RESTIC_REPOSITORY="$(jq -r .repository "$creds")" RESTIC_PASSWORD="$(jq -r .password "$creds")" \
    RESTIC_CACHE_DIR="${RESTIC_CACHE_DIR:-/tmp/backuperrr-restic-cache}" restic "$@"
}

upload_backdated_junk() { # upload_backdated_junk <credentials.json> <junk file> <host>
  local d
  for d in 2 3 4; do
    restic_as_agent "$1" backup --quiet --host "$3" --time "$(date -d "-$d days" '+%Y-%m-%d 23:59:00')" "$2"
  done
}

agent_can_forget() { restic_as_agent "$1" forget --quiet "$2" 2>/dev/null; }
