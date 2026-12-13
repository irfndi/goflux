#!/bin/sh
# Run the full test suite once with `go test -json` and print a compact
# count/runtime summary (test pass/fail/skip, package pass/fail/skip,
# wall time, slowest packages). The raw JSON is kept only when
# TEST_REPORT_JSON points at a file; otherwise it is discarded.
#
# Usage: scripts/test-report.sh [extra go test flags...]
#   Flags are forwarded verbatim, e.g.:
#     scripts/test-report.sh -race -shuffle=on -parallel=4 \
#       -coverprofile=coverage.txt -covermode=atomic
#     scripts/test-report.sh -short
#   `-count=1` is always added (before forwarded flags) so cached results
#   never distort the reported runtime. Packages are fixed to ./...
#
# Environment:
#   TEST_REPORT_JSON     keep raw -json output at this path
#   TEST_REPORT_SUMMARY  also write the summary to this file
#                        (defaults to $GITHUB_STEP_SUMMARY when set)
#
# Exit status is the `go test` exit status, so this is a drop-in
# replacement for a bare `go test` step in CI. Counts include subtests
# and examples; benchmarks are excluded. No jq/python dependency:
# events are summarised with awk.
set -u

if ! command -v go >/dev/null 2>&1; then
  echo "test-report: go not found in PATH" >&2
  exit 127
fi

workdir="$(mktemp -d "${TMPDIR:-/tmp}/goflux-test-report.XXXXXX")" || exit 1
trap 'rm -rf "$workdir"' EXIT INT TERM

json_out="$workdir/test.json"
stderr_out="$workdir/test.stderr"
summary_out="$workdir/summary.txt"

start="$(date +%s)"
# -count=1 first: a forwarded -count (if any) wins, these stay uncached.
go test -json -count=1 "$@" ./... >"$json_out" 2>"$stderr_out"
rc=$?
end="$(date +%s)"
wall=$((end - start))

if [ -s "$stderr_out" ]; then
  echo "--- go test stderr ---" >&2
  cat "$stderr_out" >&2
fi

# Parse the JSON stream. Event order is not relied on beyond extracting
# the Action/Package/Test/Elapsed fields from each line.
awk '
  function field(name,   s, v, i) {
    s = "\"" name "\":"
    i = index($0, s)
    if (i == 0) return ""
    v = substr($0, i + length(s))
    sub(/^[ \t]+/, "", v)
    if (substr(v, 1, 1) == "\"") {
      v = substr(v, 2)
      sub(/".*$/, "", v)
      return v
    }
    sub(/[^0-9.\-].*$/, "", v)
    return v
  }
  /"Action":/ {
    action = field("Action")
    pkg = field("Package")
    test = field("Test")
    elapsed = field("Elapsed")
    if (test == "") {
      if (action == "pass") pkg_pass++
      else if (action == "fail") { pkg_fail++; if (pkg != "") print pkg > failpkgs }
      else if (action == "skip") pkg_skip++
      if (pkg != "" && elapsed != "") pkg_elapsed[pkg] = elapsed + 0
    } else if (test !~ /^Benchmark/) {
      if (action == "pass") test_pass++
      else if (action == "fail") { test_fail++; print pkg "\t" test > failtests }
      else if (action == "skip") test_skip++
    }
  }
  END {
    printf "packages: pass=%d fail=%d skip=%d\n", pkg_pass+0, pkg_fail+0, pkg_skip+0
    printf "tests:    pass=%d fail=%d skip=%d total=%d\n", \
      test_pass+0, test_fail+0, test_skip+0, test_pass+test_fail+test_skip
    for (p in pkg_elapsed) printf "%.3f\t%s\n", pkg_elapsed[p], p > slowest
  }
' failpkgs="$workdir/failed-packages.txt" failtests="$workdir/failed-tests.txt" \
  slowest="$workdir/slowest-packages.txt" "$json_out" >"$workdir/counts.txt" \
  2>"$workdir/parse.stderr" || true

{
  echo "test-report: go test ./... $*"
  echo "test-report: wall_time=${wall}s exit_code=${rc}"
  if [ -f "$workdir/counts.txt" ]; then cat "$workdir/counts.txt"; fi
  if [ -f "$workdir/slowest-packages.txt" ]; then
    echo "slowest packages (elapsed_s):"
    sort -rn "$workdir/slowest-packages.txt" | awk 'NR <= 5 { printf "  %6ss  %s\n", $1, $2 }'
  fi
  if [ -s "$workdir/failed-tests.txt" ]; then
    echo "failed tests:"
    awk -F '\t' '{ printf "  %s %s\n", $1, $2 }' "$workdir/failed-tests.txt"
  fi
  if [ -s "$workdir/failed-packages.txt" ]; then
    echo "failed packages:"
    awk '{ printf "  %s\n", $1 }' "$workdir/failed-packages.txt"
  fi
} >"$summary_out"

cat "$summary_out"

# Markdown block for GitHub step summaries / explicit file destinations.
md_dest="${TEST_REPORT_SUMMARY:-${GITHUB_STEP_SUMMARY:-}}"
if [ -n "$md_dest" ]; then
  {
    echo "### Test report"
    echo ""
    echo '```text'
    cat "$summary_out"
    echo '```'
  } >>"$md_dest" 2>/dev/null || true
fi

if [ -n "${TEST_REPORT_JSON:-}" ]; then
  cp "$json_out" "$TEST_REPORT_JSON" || true
fi

# A parse-level failure (fail events) with a zero go-test status must
# still fail the gate.
if [ "$rc" -eq 0 ] && { [ -s "$workdir/failed-tests.txt" ] || [ -s "$workdir/failed-packages.txt" ]; }; then
  echo "test-report: failures present in JSON report but go test exited 0" >&2
  rc=1
fi

exit "$rc"
