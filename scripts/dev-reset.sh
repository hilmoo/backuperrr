#!/usr/bin/env bash
# Usage: dev-reset.sh [--yes] [--keys]
# Wipes the dev state (controller db, agent, worker, gateway repos), restarts the gateway and re-seeds agent `dev`.
# --keys also deletes data/operator.* and the worker identity, which orphans every recovery kit.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

ASSUME_YES=0
WIPE_KEYS=0
for arg in "$@"; do
  case "$arg" in
    --yes) ASSUME_YES=1 ;;
    --keys) WIPE_KEYS=1 ;;
    *) echo "usage: $0 [--yes] [--keys]" >&2; exit 2 ;;
  esac
done

CONTROLLER_PORT=8080
CONTROLLER_LOG=/tmp/backuperrr-dev-reset-controller.log
CONTROLLER_WAIT_SECONDS=120

log() { printf '\n== %s\n' "$*"; }

confirm() {
  [ "$ASSUME_YES" -eq 1 ] && return
  echo "This stops the dev stack and deletes: data/controller.db*, data/agent, data/gateway/*, data/worker/state.db*, data/worker/scratch"
  [ "$WIPE_KEYS" -eq 1 ] && echo "and the operator and worker keys."
  read -r -p "Continue? [y/N] " answer
  [ "$answer" = "y" ] || exit 1
}

stop_stack() {
  log "stopping the dev stack"
  zellij delete-session dev --force 2>/dev/null || true
  "$ROOT/scripts/kill-orphans.sh" || true
}

wipe_state() {
  log "wiping dev state"
  rm -rf data/controller.db* data/agent data/worker/state.db* data/worker/scratch
  find data/gateway -mindepth 1 -delete 2>/dev/null || true
  : > data/gateway-auth/htpasswd 2>/dev/null || true
  if [ "$WIPE_KEYS" -eq 1 ]; then
    rm -f data/operator.key data/operator.pub data/worker/identity.age
  fi
  if grep -q '^AGENT_TOKEN=' .env; then
    sed -i 's|^AGENT_TOKEN=.*|AGENT_TOKEN=|' .env
  else
    echo 'AGENT_TOKEN=' >> .env
  fi
}

gateway_container() {
  command -v docker >/dev/null 2>&1 || return 0
  docker ps --filter 'label=com.docker.compose.service=gateway' --format '{{.Names}}' | head -n1
}

restart_gateway() {
  local name uid
  name=$(gateway_container)
  [ -n "$name" ] || { echo "no gateway container found; skipping"; return; }
  log "restarting $name"
  docker restart "$name" >/dev/null
  uid=$(docker exec "$name" id -u)
  if [ "$uid" != "$(id -u)" ]; then
    echo "WARNING: the gateway runs as uid $uid but you are uid $(id -u); it cannot read the repos the worker creates." >&2
    echo "Set DEV_UID and DEV_GID in .devcontainer/.env and rebuild the devcontainer." >&2
  fi
}

CONTROLLER_PGID=

stop_controller() {
  [ -n "$CONTROLLER_PGID" ] && kill -- -"$CONTROLLER_PGID" 2>/dev/null
  "$ROOT/scripts/kill-orphans.sh" >/dev/null || true
}

controller_up() { curl -s -o /dev/null "http://localhost:${CONTROLLER_PORT}/"; }

seed() {
  log "seeding agent dev"
  mkdir -p data/sample data/worker data/gateway data/gateway-auth data/agent
  task migration:push
  setsid task controller >"$CONTROLLER_LOG" 2>&1 &
  CONTROLLER_PGID=$!
  trap stop_controller EXIT

  local deadline=$((SECONDS + CONTROLLER_WAIT_SECONDS))
  until controller_up; do
    [ $SECONDS -lt $deadline ] || { echo "controller did not start; see $CONTROLLER_LOG" >&2; exit 1; }
    sleep 1
  done
  task dev:seed
}

confirm
stop_stack
wipe_state
restart_gateway
seed
log "done: run \`task dev\`"
