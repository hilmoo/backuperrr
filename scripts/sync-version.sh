#!/usr/bin/env bash
# Usage: sync-version.sh <X.Y.Z[-pre]> [--no-gen]
# Writes the version into every manifest and API spec source, then regenerates the artifacts
# derived from the specs (openapi json, proto, frontend client) so no file keeps a stale version.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

VERSION="${1:-}"
[[ "$VERSION" =~ ^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]] || {
  echo "usage: $0 <X.Y.Z[-pre]> [--no-gen]" >&2
  exit 2
}

PACKAGE_JSON_FILES=(package.json packages/migration/package.json packages/openapi/package.json packages/proto/gen/typescript/package.json)
SPEC_FILES=(packages/openapi/src/*/main.tsp)

sed -i -E "0,/\"version\": \"[^\"]*\"/s//\"version\": \"${VERSION}\"/" "${PACKAGE_JSON_FILES[@]}"
sed -i -E "s|(@info\(#\{ version: \")[^\"]*(\" \}\))|\1${VERSION}\2|" "${SPEC_FILES[@]}"

if [ "${2:-}" != "--no-gen" ]; then
  task gen:api
fi
