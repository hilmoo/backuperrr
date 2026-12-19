#!/usr/bin/env bash
# Usage: release.sh <patch|minor|major|X.Y.Z[-pre]> [--dry-run] [--push] [--yes]
# Bumps from the latest stable v* tag, syncs the version everywhere (sync-version.sh, plus the docs
# for stable releases only), commits and creates an annotated tag. --push pushes the branch and the tag together.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

BRANCH=main
REMOTE=origin
DOC_FILES=(docs/deploy/*.md docs/drivers/*.md docs/reference.md)

usage() { echo "usage: $0 <patch|minor|major|X.Y.Z[-pre]> [--dry-run] [--push] [--yes]" >&2; exit 2; }
die() { echo "error: $*" >&2; exit 1; }

BUMP=""
DRY_RUN=0
PUSH=0
ASSUME_YES=0
for arg in "$@"; do
  case "$arg" in
    --dry-run) DRY_RUN=1 ;;
    --push) PUSH=1 ;;
    --yes) ASSUME_YES=1 ;;
    -*) usage ;;
    *) [ -z "$BUMP" ] || usage; BUMP="$arg" ;;
  esac
done
[ -n "$BUMP" ] || usage

SEMVER_RE='^([0-9]+)\.([0-9]+)\.([0-9]+)(-[0-9A-Za-z.-]+)?$'

latest_stable_version() {
  local tag
  tag=$(git tag --list 'v[0-9]*' --sort=-v:refname | grep -E '^v[0-9]+\.[0-9]+\.[0-9]+$' | head -1 || true)
  echo "${tag#v}"
}

next_version() {
  local current="$1" major minor patch
  [[ "${current:-0.0.0}" =~ $SEMVER_RE ]]
  major=${BASH_REMATCH[1]} minor=${BASH_REMATCH[2]} patch=${BASH_REMATCH[3]}
  case "$BUMP" in
    patch) echo "$major.$minor.$((patch + 1))" ;;
    minor) echo "$major.$((minor + 1)).0" ;;
    major) echo "$((major + 1)).0.0" ;;
    *) [[ "$BUMP" =~ $SEMVER_RE ]] || die "not a version: $BUMP"; echo "$BUMP" ;;
  esac
}

check_tree() {
  [ "$(git rev-parse --abbrev-ref HEAD)" = "$BRANCH" ] || die "not on $BRANCH"
  [ -z "$(git status --porcelain)" ] || die "working tree is not clean"
  git fetch --quiet --tags "$REMOTE" "$BRANCH"
  [ "$(git rev-parse HEAD)" = "$(git rev-parse "$REMOTE/$BRANCH")" ] \
    || die "$BRANCH differs from $REMOTE/$BRANCH; pull or push first"
}

update_docs() {
  local version="$1"
  sed -i -E \
    -e "s#(ghcr\.io/hilmoo/backuperrr-[a-z-]+:)[0-9]+\.[0-9]+\.[0-9]+#\1${version}#g" \
    -e "s#^((BACKUPERRR_)?VERSION=)[0-9]+\.[0-9]+\.[0-9]+\$#\1${version}#" \
    "${DOC_FILES[@]}"
}

confirm() {
  [ "$ASSUME_YES" -eq 1 ] && return
  read -r -p "$1 [y/N] " answer
  [ "$answer" = "y" ] || [ "$answer" = "Y" ] || die "aborted"
}

CURRENT=$(latest_stable_version)
VERSION=$(next_version "$CURRENT")
TAG="v$VERSION"
PRERELEASE=0
[[ "$VERSION" == *-* ]] && PRERELEASE=1

echo "latest stable: ${CURRENT:-none}"
echo "next:          $TAG$([ "$PRERELEASE" -eq 1 ] && echo " (pre-release)")"
[ "$DRY_RUN" -eq 1 ] && exit 0

check_tree
git rev-parse -q --verify "refs/tags/$TAG" >/dev/null && die "tag $TAG already exists"
goreleaser check

./scripts/sync-version.sh "$VERSION"
[ "$PRERELEASE" -eq 0 ] && update_docs "$VERSION"
if [ -n "$(git status --porcelain)" ]; then
  git add -A
  git commit --quiet -m "chore(release): $TAG"
  echo "committed version $VERSION"
fi
git tag -a "$TAG" -m "$TAG"
echo "tagged $TAG at $(git rev-parse --short HEAD)"

if [ "$PUSH" -eq 0 ]; then
  echo
  echo "Push to release:  git push --atomic $REMOTE $BRANCH $TAG"
  echo "Or undo:          git tag -d $TAG$([ "$PRERELEASE" -eq 0 ] && echo " && git reset --hard $REMOTE/$BRANCH")"
  exit 0
fi

confirm "Push $BRANCH and $TAG to $REMOTE? This publishes the release."
git push --atomic "$REMOTE" "$BRANCH" "$TAG"
echo "pushed; follow it with: gh run watch \$(gh run list --workflow release.yml --limit 1 --json databaseId -q '.[0].databaseId')"
