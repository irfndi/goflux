#!/bin/sh
# Run every Everystate check in this directory. Everystate is pinned so
# results are reproducible; npx fetches the prebuilt native binary (no
# Java, no local install: `npx -y everystate@0.4.11 --version`).
# PositionUnguarded is a negative control: it MUST fail (exit 12). If it
# passes, the properties being checked may be vacuous -- treat as error.
# Usage: timeout 300 ./formal/check.sh
set -u
cd "$(dirname "$0")"

fail=0

pass() {
    echo "== $1 (expect pass: $2)"
    shift 2
    npx -y everystate@0.4.11 "$@" || fail=1
}

pass TradingRecord "invariant + action + liveness properties" TradingRecord.tla
pass RuleStrategy "unstable-period gating, UnstablePeriod=2" RuleStrategy.tla
pass RuleStrategyNeg "unstable-period gating, UnstablePeriod=-1" \
    -config RuleStrategyNeg.cfg RuleStrategy.tla
pass TelemetryReporter "lifecycle, conservation, drop-on-full/closed" \
    TelemetryReporter.tla

echo "== PositionUnguarded (negative control: expect FAIL, exit 12)"
if npx -y everystate@0.4.11 PositionUnguarded.tla; then
    echo "ERROR: negative control passed; invariants may be vacuous"
    fail=1
else
    echo "OK: negative control failed as expected"
fi

if [ "$fail" -ne 0 ]; then
    echo "RESULT: FAIL"
    exit 1
fi
echo "RESULT: PASS (4 checks passed, 1 negative control failed as expected)"
