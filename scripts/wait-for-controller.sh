#!/usr/bin/env bash
# Usage: wait-for-controller.sh <controller url>. Returns once the controller accepts connections.
set -u

URL="${1:?usage: wait-for-controller.sh <controller url>}"
POLL_SECONDS=1

until curl -s -o /dev/null "$URL"; do
  echo "waiting for the controller at $URL"
  sleep "$POLL_SECONDS"
done
