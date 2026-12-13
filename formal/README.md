# formal/ — TLA+ models of goflux state machines

Small exhaustive models of the highest-value state machines in goflux,
checked with [Everystate](https://github.com/mattzcarey/everystate)
(a Rust TLA+ model checker; no Java, no `tla2tools.jar`). Research,
findings, and the Lean/Bend proposal live in
[docs/FORMAL.md](../docs/FORMAL.md). Nothing here is in the Go build;
these files are documentation-grade executable specifications.

## Run

```sh
timeout 300 ./formal/check.sh        # all checks incl. negative control
npx -y everystate@0.4.11 formal/TradingRecord.tla   # one spec
```

`check.sh` pins Everystate 0.4.11 via `npx` (prebuilt native binary;
equivalents: `npm i -g everystate`, `brew install mattzcarey/tap/everystate`,
`cargo install --locked everystate`).

## Specs

| File | Go source modelled | Properties |
|---|---|---|
| `TradingRecord.tla` | `pkg/trading/tradingrecord.go` `Operate`, `pkg/trading/position.go` status | never double-enter, never exit an unopened position, stale-order rejection, equal timestamps accepted, closed-current unreachable, entry/exit liveness under caller fairness |
| `RuleStrategy.tla` (+`RuleStrategyNeg.cfg`) | `pkg/trading/strategy.go` `ShouldEnter`/`ShouldExit` | gating on strict `index > UnstablePeriod`, position status, rule satisfaction, nil rule/record; enter/exit mutually exclusive; boundary index quiet. Neg config: `UnstablePeriod = -1` (gate vacuous — Go never validates it) |
| `TelemetryReporter.tla` | `pkg/telemetry/telemetry.go` `Enable`/`Report*`/`send`/`flushLoop`/`Close` | enable→buffer→flush→close lifecycle, no enqueue after close, drop-on-full, exact report conservation (`attempts = flushed+stranded+dropped…+buf+batch`), batch-flush and close-completion liveness |
| `PositionUnguarded.tla` | `pkg/trading/position.go` raw `Enter`/`Exit` setters | **negative control, must FAIL** (exit 12): raw setters create a status that is neither new, open, nor closed |

## Results (Everystate 0.4.11, 2026-12-13, `fp 0` exact search)

| Spec | States generated | Distinct | Depth | Verdict |
|---|---:|---:|---:|---|
| TradingRecord (MaxTime=3) | 145 | 35 | 4 | pass (invariants + 2 action + 2 temporal) |
| RuleStrategy (UP=2) | 230,880 | 480 | 1 | pass (all 480 snapshots) |
| RuleStrategyNeg (UP=-1) | 230,880 | 480 | 1 | pass |
| TelemetryReporter (Cap=2, Batch=2, Attempts≤6) | 6,211 | 2,748 | 19 | pass |
| PositionUnguarded | 3 | 3 | 2 | **fail as designed**, exit 12 |

Coverage (`-coverage 1`) confirms every action fires, including the
stale-reject branch (71 generated steps in TradingRecord) and the
drop-on-full / drop-on-closed paths in TelemetryReporter.

## Reading the specs

Each `.tla` header records the Go→model mapping and every abstraction
(e.g. TradingRecord keeps only the last archived trade's interval,
because `Operate` depends on history only through
`LastTrade().ExitOrder().ExecutionTime`). A pass is a statement about
the *model*; the model-to-code gap is closed by inspection today and
could be closed mechanically with `everystate conform` over Go test
traces (see docs/FORMAL.md §7).

Parser notes learned the hard way (Everystate follows current dev TLC
precedence): parenthesise mixed `\/`/`/\` blocks and action-property
antecedents, and write negative literals as `(0 - 1)` in `.tla`
(cfg constants accept `-1`).
