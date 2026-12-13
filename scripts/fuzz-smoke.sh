#!/bin/sh
# Short fuzz smoke run over every FuzzXxx target found in *_test.go.
#
# Usage: scripts/fuzz-smoke.sh
# Environment:
#   FUZZTIME   -fuzztime value per target (default: 10s)
#
# Behaviour:
#   - Discovers targets by scanning *_test.go (portable find+awk, no
#     GNU-only grep flags) and runs each with
#     `go test -run='^$' -fuzz='^<Name>$' -fuzztime=$FUZZTIME`.
#   - If no fuzz targets exist yet, prints an explicit notice and exits
#     0. This keeps the gate green before the first target lands and
#     picks new targets up automatically once a sibling adds one.
#     Seed-corpus inputs still run as ordinary tests under ./...
#     (a FuzzXxx's seed corpus runs as a unit test in normal runs).
#   - A failing input is written by `go test` under
#     <pkg>/testdata/fuzz/<Name>/; CI uploads that tree on failure.
#   - Exit status is non-zero if any target fails; all targets run
#     regardless so one failure does not hide another.
set -u

FUZZTIME="${FUZZTIME:-10s}"

if ! command -v go >/dev/null 2>&1; then
  echo "fuzz-smoke: go not found in PATH" >&2
  exit 127
fi

workdir="$(mktemp -d "${TMPDIR:-/tmp}/goflux-fuzz-smoke.XXXXXX")" || exit 1
trap 'rm -rf "$workdir"' EXIT INT TERM

files="$workdir/test-files.txt"
targets="$workdir/targets.txt"
find . \( -path './.git' -o -path './telemetry' \) -prune -o -type f \
  -name '*_test.go' -print >"$files" 2>/dev/null || true

: >"$targets"
while IFS= read -r file; do
  [ -n "$file" ] || continue
  dir="$(dirname "$file")"
  awk '
    /^func Fuzz[A-Za-z0-9_]+\(/ {
      name = $2
      sub(/\(.*$/, "", name)
      if (name ~ /^Fuzz[A-Za-z0-9_]+$/) print name
    }
  ' "$file" | while IFS= read -r name; do
    printf '%s\t%s\n' "$dir" "$name" >>"$targets"
  done
done <"$files"

if [ ! -s "$targets" ]; then
  echo "fuzz-smoke: no FuzzXxx targets found in *_test.go; skipping (add a FuzzXxx in a _test.go file to enable). Seed corpora run under the normal test suite."
  exit 0
fi

echo "fuzz-smoke: FUZZTIME=${FUZZTIME}"
status=0
while IFS="$(printf '\t')" read -r dir name; do
  [ -n "$name" ] || continue
  echo "fuzz-smoke: $dir $name (-fuzztime=${FUZZTIME})"
  if ! (cd "$dir" && go test -run='^$' -fuzz="^${name}$" -fuzztime="$FUZZTIME" .); then
    echo "fuzz-smoke: FAILED: $dir $name (failing input under $dir/testdata/fuzz/${name}/)" >&2
    status=1
  fi
done <"$targets"

exit "$status"
