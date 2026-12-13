# Formal methods for goflux: TLA+ today, Lean/Bend proposal

Status: proposal + delivered TLA+ specs (this PR). Base: `main` @ `d7ca588`.
Specs and run output: [`formal/`](../formal/README.md). This document:
(1) reports what Everystate is and whether it ran, (2) records findings
that fell out of modelling the code, (3) proposes a Lean programme with
costed phases, (4) assesses Bend honestly.

**Bottom line.** Everystate is real, current, and ran every spec here in
under a second each — the TLA+ layer is done and passing, with one
deliberate negative control proving the checker bites. The next valuable
step is not more model checking; it is closing the model↔code gap
(`everystate conform` over Go traces) and a Lean *reference-model*
programme whose theorems are wired into Go tests as exact test vectors.
Bend, despite its proof pitch, is a poor fit for this codebase's numerics
and is recommended only as a time-boxed experiment, if at all.

---

## 1. What was delivered

Four small TLA+ modules over the three highest-value state machines,
plus a pinned runner (`formal/check.sh`):

| Spec | Modelled behaviour | Headline properties |
|---|---|---|
| `TradingRecord.tla` | `TradingRecord.Operate` dispatch (`pkg/trading/tradingrecord.go:43-66`) | never double-enter; never exit/archive an unopened position; stale orders rejected, equal timestamps accepted; a *closed* current position is unreachable under `Operate`; entry/exit eventually happen under caller fairness |
| `RuleStrategy.tla` | `ShouldEnter`/`ShouldExit` (`pkg/trading/strategy.go:36-59`) | fires only if `index > UnstablePeriod` (strict), position status matches, rule satisfied, rule/record non-nil; enter⊥exit; the boundary index itself is quiet |
| `TelemetryReporter.tla` | Reporter lifecycle (`pkg/telemetry/telemetry.go`) | enable→buffer→batch→flush→close; no enqueue after close; drop-on-full; every report attempt accounted for exactly once (conservation) |
| `PositionUnguarded.tla` | raw `Position.Enter`/`Exit` setters (`pkg/trading/position.go:36-42`) | **negative control** — must fail; proves the properties above are not vacuous |

All four were actually run (commands and counts in `formal/README.md`):
35 / 480 / 2,748 distinct states for the passing specs, exact search
(`fp 0`), each finishing in ~1 s including JVM-free startup. Action
properties in the passing specs are known to be enforced because a
throwaway probe spec with a deliberately false action property was
rejected by Everystate with exit 13 during development (probe not
committed). No proof is claimed beyond these finite models — see §5 for
exactly what a pass does and does not mean.

## 2. Everystate research (fetched 2026-12-12/13)

Sources: the project README on `main` (github.com/mattzcarey/everystate),
its conformance/benchmark pages, and local runs. Version obtained and
used here: **0.4.11** via `npx -y everystate@0.4.11` (native binary on
this darwin/arm64 machine; also installable via `npm i -g`,
`brew install mattzcarey/tap/everystate`, or `cargo install --locked`).

What it is: a TLA+ model checker written in Rust, MIT-licensed, that
reads ordinary `.tla` specs and TLC `.cfg` files and prints TLC-format
output with TLC exit codes — **no Java and no `tla2tools.jar`**. It
targets the same job as Java TLC (exhaustive explicit-state checking of
finite models), faster: the authors' 2026-12-12 benchmark table reports
it ahead of TLC on most standard models (e.g. PaxosCommit 21.8 s vs
TLC's 153.9 s, 1 worker) and behind the compiling checkers (tlx,
warpspec). For goflux-sized models the distinction is moot — everything
here finishes in about a second.

Capabilities relevant to us, all exercised or directly applicable:

- Safety (invariants), action properties (`[][A]_v`), and temporal
  properties with `WF_`/`SF_` fairness — used in all three passing specs.
- TLC-compatible `.cfg` (`CONSTANT`, `INVARIANT`, `PROPERTY`,
  `CHECK_DEADLOCK`), `-coverage` action statistics, `-json` output,
  seeded `-simulate` for models too large to enumerate.
- `everystate conform`: check a JSONL trace of the *running code*
  against the spec — the bridge from model to code (§7).
- Parallel search (`-workers`), optional SQLite state store, PlusCal
  translator, and a WebAssembly build for Node/Bun/Workers.

Limits and caveats (from the project's own "Not supported" section and
conformance notes):

- **Finite models only**, as with TLC: unbounded histories/counters must
  be abstracted or bounded (we abstracted `Trades` to its last interval
  and bounded report attempts; §5).
- It follows a *development* build of TLC (2026-11-06, commit
  `d8fb231`), newer than the 2.19 release — including a precedence
  change for `SUBSET`/`UNION`/`DOMAIN`. We hit related precedence
  conflicts while writing specs; parenthesise generously (§5.3).
- TLAPS proof checking is parsed and **skipped** — Everystate checks
  models, it does not verify proofs. (We have no proofs; fine.)
- No Java module overrides; a few rare label-selector forms are errors;
  interrupted checks cannot be resumed and fingerprints stay in memory;
  liveness/simulation/conformance run single-threaded; the WASM build
  is ~2× slower and lacks file-based community operators.
- Conformance vs real TLC is author-reported (Examples 122/122,
  test-model suite 392/414 matching, a 3,000-module fuzz campaign
  agreeing on 2,996 comparable cases). We did not re-verify those
  corpora; we verified behaviour on our own specs, including one
  expected failure and one action-property probe.

Exit codes observed locally: `0` pass (via `check.sh`), `12` invariant
violation, `13` action-property violation, `150` parse error, `151`
config error — matching TLC's, as documented.

## 3. Findings from modelling the code

These came from reading the Go against the model, not from the checker
(the checker confirmed the models of the *intended* behaviour). Ordered
by consequence.

### F1 — Safety lives in `Operate`, not in `Position`; the raw setters can create an impossible status

`Position.Enter`/`Exit` assign unconditionally (`position.go:36-42`).
Calling `Exit` on a new position yields `entry=nil, exit≠nil` — a state
where `IsNew()`, `IsOpen()` and `IsClosed()` are **all false**
(`position.go:16-26`), and calling `Enter` on an open position silently
overwrites its entrance order. `PositionUnguarded.tla` demonstrates both
in two steps. Through `TradingRecord.Operate` neither is reachable —
that is exactly what `TradingRecord.tla` proves (including
`CurNeverClosed`: exit archives and replaces the position atomically).
But `NewPosition`+`Enter`/`Exit` are exported, so any direct user can
construct the invalid status and then have strategy predicates quietly
return false for both enter and exit. *Suggested follow-up (not in this
PR): guard the setters or unexport them; the spec already exists.*

### F2 — The bar backtester's correctness rides on the equal-timestamp corner

`pkg/backtest/backtester.go` calls `record.Operate` at four sites
(lines 206, 265, 291, 318) **without setting `ExecutionTime`** — every
order carries the zero `time.Time`. Acceptance then depends entirely on
`time.Before` being strict: exit-at-zero after entry-at-zero is *not*
before, so it is accepted (`tradingrecord.go:51`). The event-driven
engine does the opposite and sets `ExecutionTime = time.Unix(index, 0)`
(`event_driven.go:392,461`), i.e. strictly monotonic times where the
stale branches never fire. Neither is a bug today, but the invariant
"backtester record and backtester positions slice agree" rests on an
accident of zero values: set a real time on entries only (or vice versa)
in the bar engine and exits would be silently rejected by `Operate`
while the engine books the trade and drops the position — the record
and the `positions` slice would desync with no error. `TradingRecord.tla`
pins the equal-case explicitly because production depends on it.

### F3 — `RuleStrategy` boundaries: strict `>`, unvalidated period, rechecked nils

- The gate is `index > UnstablePeriod` for both predicates
  (`strategy.go:41,54`): at `index == UnstablePeriod` nothing fires.
  `AtUnstableBoundaryQuiet` pins this. Note the neighbouring
  `UnstableIndicator` uses the complementary convention
  (`index < period ⇒ ZERO`, `pkg/indicators/unstable.go:21`), so at
  `index == period` an indicator is already live while `RuleStrategy`
  still refuses to trade. Composing the two off-by-ones is an easy
  user-visible surprise; at minimum it deserves a doc note.
- `NewRuleStrategy` validates only nil rules (`strategy.go:25-27`);
  `UnstablePeriod` is unchecked, so `-1` (or any negative) makes the
  gate vacuous for all `index ≥ 0` — `RuleStrategyNeg.cfg` checks that
  configuration passes too, i.e. the "protection" silently disappears.
- `ShouldEnter`/`ShouldExit` recheck nil rule and nil record on every
  call (`strategy.go:37,50`), which is what makes struct-literal
  construction safe. The backtester checks enter first and returns
  (`backtester.go:226-233`), so for a generic `Strategy` that returns
  true for both, enter wins — for `RuleStrategy` both-true is impossible
  (`NeverEnterAndExit`), but the precedence is undocumented.

### F4 — Telemetry: close can strand buffered reports; `flushed ≠ delivered`

Modelling `flushLoop` faithfully surfaced the sharpest edge:

- On `closeCh`, the loop flushes only its accumulated **batch** and
  returns (`telemetry.go:217-220`). Items still sitting in the channel
  buffer are stranded unless the `select` happens to receive them
  first — Go picks randomly among ready cases, and the model keeps
  `Dequeue` enabled in `closing` for exactly this reason. The buffer
  channel is never closed anywhere (the `ok` branch at line 204 is
  dead), so there is no drain. `TelemetryReporter.tla` counts these as
  `stranded` to keep conservation exact.
- "Sent" in any such model means *handed to `post()`*: `post` errors
  are swallowed (`telemetry.go:239-243`), so a flush does not imply
  delivery. The spec's `flushed` counter is named accordingly.
- The no-send-after-close property holds at the `sendMu` linearization
  point (`send` rechecks `closed` under `RLock`, lines 166-170): a
  caller that copied the reporter pointer before `Close` either
  enqueues before `closed` is set or drops as `droppedClosed`. That
  race window is real (payload construction happens after the pointer
  copy, lines 109-133) and is modelled.
- Minor: `Enabled()` checks only the `enabled` field, never `closed`
  (lines 87-91). Externally this is unobservable — `Enable`/`Disable`
  hold `mu.Lock` across `Close`, so `Enabled()` cannot slip in during
  the closed-but-installed window — but `enabled` is also never reset,
  which is worth knowing before anyone refactors the locking.

### F5 — Indicator window preconditions are enforced inconsistently (Lean-relevant)

`NewSimpleMovingAverage` clamps `window` via `safeWindow`
(`window.go:3-8`: `≤0 → 1`), but the cumulative-gains/losses path behind
`NewAverageGainsIndicator` does not (`gains.go:52-68`), while
`averageIndicator.Calculate` divides by `min(index+1, window)`
(`average.go:32`). With `window ≤ 0` that divisor is `≤ 0` and
`decimal.Div`'s divide-by-zero-returns-zero convention
(`decimal.go:96-98`) silently yields 0. Not a crash — a wrong-answer
corner that only a stated precondition (`window ≥ 1`) makes visible.
This is precisely the class of obligation the Lean programme in §6
would force into the open.

## 4. What the specs assert, precisely

- **TradingRecord** (35 states): `TypeOK`, `CurNeverClosed`,
  `NewHasNoEntry`, `OpenHasEntry`, `LastTradeWellFormed` (archived
  entry ≤ exit), `NoLastTradeSentinels`,
  `CurrentEntryNotBeforeLastExit`, action properties `NoDoubleEnter` /
  `NoExitFromNew`, temporal `EntryEventually` / `ExitEventually` under
  `SF` fairness on fresh enter/exit actions. Coverage shows the reject
  branch fires 71 times (0 new states — it is a stutter, as in Go).
- **RuleStrategy** (480 states, all snapshots): the eight gating
  invariants of §3/F3 for both predicates and both
  `UnstablePeriod ∈ {2, -1}` configs.
- **TelemetryReporter** (2,748 states): `Conservation`
  (`attempts = flushed + stranded + droppedOff + droppedFull +
  droppedClosed + buf + batch`), buffer/batch bounds,
  empty-when-off/closed, action properties `NoEnqueueAfterClose` /
  `CountersMonotone`, temporal `BatchEventuallyFlushed` /
  `CloseEventuallyCompletes` under `WF` on tick-flush/close-exit.
  Coverage confirms drop-on-full (77 steps) and drop-on-closed
  (679 steps) paths are exercised, not just present.

## 5. Fidelity: abstractions and limits of these passes

A model-checking pass is a statement about the model. The gaps, stated
plainly:

1. **TradingRecord** keeps only the last archived trade's interval
   instead of the whole `Trades` slice. This is future-equivalent for
   `Operate` (history is consulted only via `LastTrade()` exit time),
   and the interval invariants imply the full-history ones by induction
   — but that induction is a human argument in the spec header, not a
   machine-checked theorem. Trade *count* and order amounts/prices are
   abstracted away entirely.
2. **RuleStrategy** quantifies over all snapshots (stronger than
   Operate-reachable ones) but says nothing about rule *contents* —
   `IsSatisfied` is an opaque boolean per predicate.
3. **TelemetryReporter** abstracts HTTP away (`flushed` = handed to
   `post`), timing away (ticker = nondeterministic action), and
   linearizes each report at `send()`'s closed-check. The
   `mu.RLock`-blocking behaviour of `Report*` during
   `Enable`/`Disable` is argued in the header, not modelled cycle by
   cycle. Attempts are capped (`MaxAttempts=6`, Go buffer 100→2,
   batch 10→2) purely to keep the model finite; the properties are
   parametric in those constants by inspection, not proven for all
   values.
4. **Fairness assumptions are caller obligations.** `EntryEventually`
   assumes the caller eventually submits a non-stale order
   (`SF(EnterFresh)`). `TradingRecord` alone cannot force a caller to
   exit an open position; same for `WF(TickFlush)` in telemetry (the
   ticker is real, the assumption is mild). These are documented in the
   spec headers where they belong.
5. **Model↔code conformance is by inspection.** Nothing executes the Go
   and compares. Everystate's `conform` mode exists for exactly this
   (§7) and is the recommended next step; until then, a Go change that
   diverges from a spec will not be caught by `check.sh`.
6. Practical parser notes: parenthesise mixed `\/`/`/\` blocks and
   action-property antecedents (dev-TLC precedence), write negative
   literals as `(0 - 1)` in `.tla`; cfg constants accept `-1`.

## 6. Lean proposal: prove a reference model, test the Go against it

### 6.1 Strategy — and the honest constraint

The obvious target, `pkg/decimal`, is **not** a decimal type in the
mathematical sense: it wraps `math/big.Float`
(`decimal.go:11-13`), with precision depending on the constructor
(`New(float64)` → 53-bit via `SetFloat64`, `NewFromString` → 256-bit
`ToNearestEven`), and with total-function conventions everywhere
(divide-by-zero → 0, `Sqrt(negative)` → 0, nil `*big.Float` behaves as
0 in comparisons but yields the zero `Decimal` from `Mul`).
Bit-exactly proving `big.Float` rounding semantics in Lean is a
research project, not a library improvement, and `PowFloat`
(`decimal.go:248-251`) routes through `float64`/`math.Pow` besides.

The workable programme is the standard one for numerical libraries:

1. **Reference model in Lean 4 (+ Mathlib) over `ℚ` (rationals)** —
   exact arithmetic, no rounding to prove.
2. **Prove the algebraic/analytic laws** that the Go code *intends*
   (§6.2), stated against the reference operations.
3. **Bridge by exact test vectors**: generate vectors from the Lean
   model (input series → exact rational output), and assert in Go tests
   that `Decimal.String()`/comparisons agree *exactly* on cases chosen
   to stay inside `big.Float`'s exact-representable region, and agree
   to a stated tolerance elsewhere. The repo already has the harness
   shape for this: `pkg/reftest` validates indicators against TA-Lib
   reference values with tolerances (`reference_test.go:52-60`); Lean
   vectors slot into the same pattern, with exactness where the values
   allow it and explicit error bounds where they don't.
4. Treat every divergence the vectors find as a bug report against the
   Go (F5 is the prototype), not as a modelling inconvenience.

What this buys: the *intent* of the numerics becomes machine-checked
and regression-proof; rounding behaviour of `big.Float` itself stays
`big.Float`'s problem, surfaced (not hidden) by the bridge tests.

### 6.2 Proof obligations, by component

**Decimal core** (`pkg/decimal/decimal.go`), as laws over `ℚ` with the
Go conventions made explicit:

- Field laws for `Add/Sub/Mul` (free over `ℚ` — the content is in
  stating the model faithfully, including the nil-as-zero convention of
  `Cmp`/`Sign`, lines 258-292).
- `Div`: `x / 0 = 0` convention (line 96) recorded as a *definition*,
  with the corollary that indicator code dividing by a possibly-zero
  predecessor (`percentChangeIndicator`, `gains.go:100`) gets `-1`,
  not an error — a behaviour worth pinning by theorem.
- `Floor`/`Ceil`/`Truncate`/`Frac`: the characterising laws
  (`floor x ≤ x < floor x + 1`, `x = trunc x + frac x`,
  `frac x ∈ [0,1)` for `x ≥ 0`, sign behaviour for `x < 0` — note `Frac`
  here is `x - trunc x`, **not** `x - floor x`, decimal.go:355-363, so
  for negative `x` the fractional part is ≤ 0; a classic trap a proof
  forces into the open).
- `Round`: nearest integer, ties away from zero (lines 295-312:
  `|frac| ≥ 1/2` rounds away). Obligation: `|round x - x| ≤ 1/2` and
  the tie rule, both signs.
- `Pow` (integer exponent, lines 216-245): `x^(a+b) = x^a · x^b`
  including negative exponents via the reciprocal convention;
  `PowFloat` explicitly **out of scope** (float64).
- `Abs`/`Max`/`Min`/`Sign`/`Cmp` trichotomy; `Sqrt` **out of scope**
  beyond `Sqrt(x²) = |x|` for the exact model.

**Positional arithmetic** (`pkg/trading/position.go`,
`pkg/trading/order.go`): the fallback-selection laws —
`CostBasis = quantity(entry) · price(entry)` where quantity prefers
`FilledAmount` when nonzero (`orderQuantity`, lines 66-74) and price
prefers `FilledPrice` (lines 49-51); same shape for `ExitValue`. These
are small, total, and exactly the kind of silent-precedence logic that
regresses.

**Indicator recurrences** (`pkg/indicators`): the `Calculate(i)`
interface (`indicator.go:9`) makes most indicators pure functions of a
series and an index — ideal for reference definitions by recursion on
`i`:

- SMA (`simple_moving_average.go:23-39`): warmup `i < window-1 ⇒ 0`;
  else mean of the window. Laws: window values bounded by series
  min/max over the window; constant series ⇒ constant output.
- EMA (`exponential_moving_average.go:33-49`): `ema(i) = α·x(i) +
  (1-α)·ema(i-1)` with `α = 2/(window+1)`, `window` clamped ≥ 1 by
  `safeWindow` so `α ∈ (0,1]`. Key law by induction: `ema(i)` lies in
  `[min x(0..i), max x(0..i)]` (convex-combination bound), and the
  closed form `ema(i) = Σ α(1-α)^(i-k) x(k) + (1-α)^i · seed`.
  **Precondition to pin first:** the seed convention for `i < window`
  goes through a caching helper (`returnIfCached` path) — extract its
  exact definition before stating the theorem.
- Average gains/losses (`average.go:31-33`, `gains.go:70-81`): divisor
  `min(i+1, window)`; loop `max(1, i-window+1)..i` of positive parts.
  Laws: non-negativity; `avgGain + avgLoss`-style identities against
  cumulative sums; and the F5 precondition `window ≥ 1` made explicit
  (without it the Go silently returns 0 via the div-by-zero rule).
- `UnstableIndicator` (`unstable.go:20-25`) and the `RuleStrategy`
  gate: complementary boundary conventions (F3) — formalise both in
  one place so the mismatch is a documented theorem, not folklore.

**Resampling** (`pkg/series/resample.go:9-57`): pure fold over candles
grouped by `Truncate(newDuration)`. Laws by list induction:
volume and trade-count conservation (`Σ` preserved), each output
candle's open = first input of its group, close = last, high = max,
low = min, output periods disjoint and increasing, empty input ⇒
empty output. This is the most self-contained target and a good first
Lean exercise after decimal.

Explicit **non-goals**: bit-exact `big.Float` rounding (53/256-bit),
`float64` conversions and `math.Pow`, `Sqrt` rounding, anything about
HTTP/telemetry or concurrency (TLA+ owns those), and the
generic/parallel indicator machinery whose semantics are Go-runtime
facts rather than mathematics.

### 6.3 Phases and cost estimates

Estimates are person-weeks (pw) for one engineer already fluent in
Lean 4/Mathlib, including the Go test-vector bridge for that phase;
multiply by ~1.5–2 for a Lean newcomer. They exclude any Go refactoring
the proofs might motivate (F1/F5 fixes are separate, small PRs).

| Phase | Content | Estimate |
|---|---|---:|
| 0 | Vector harness: Lean (or rational) model → generated cases → Go test table (extends `pkg/reftest` pattern); pin EMA seed convention | 1–2 pw |
| 1 | Decimal reference model + laws (floor/ceil/trunc/frac/round/div-zero/pow) | 3–6 pw |
| 2 | SMA + EMA bounds/closed form; average gains/losses incl. `window ≥ 1` precondition | 2–4 pw |
| 3 | Resample conservation + OHLC laws | 2–3 pw |
| 4 | `CostBasis`/`ExitValue`/`orderQuantity` fallback laws | 1–2 pw |

Total ≈ **9–17 pw** for phases 0–4, with the useful regression value
arriving from phase 0 onward (vectors alone catch F5-class bugs).
Risks, in order: (a) vectors reveal intended-vs-actual divergences
that need product decisions, not proofs (budgeted in phase 0, but
could grow); (b) `big.Float` precision is context-dependent enough
that "exact" vector agreement needs careful case selection per
constructor; (c) Mathlib `ℚ` API friction is real but routine.
Decision gate after phase 1: if the decimal laws prove cheap, the rest
is downhill; if they fight, stop at the harness — it pays for itself.

## 7. Bend assessment: impressive, wrong shape for this codebase

"Bend" now means **Bend 2** (bendlang/bend, announced September 2026;
the original Bend 1/HVM line is superseded and does not carry over).
It is an affine dependent-type programming language that compiles to
fast native (and GPU) code and ships proof obligations as first-class
citizens: `LAWS.bend` declares properties, `PROOF.bend` must discharge
them, and the compiler rejects code that breaks a law. Parallelism is
automatic divide-and-conquer over balanced calls. That is a genuinely
interesting tool. For goflux's numerics it is the wrong shape, for
reasons that are mostly in Bend 2's own limitations list:

- **Numbers.** Bend has `Nat`, `U32`, `F32` only — no `I64`/`F64`, no
  rationals, no arbitrary precision. Compiled `Nat` arithmetic *halts*
  past 2⁴⁸−1, and `F32` is explicitly axiomatic ("nothing about
  floating point can be proven"). Goflux money math is
  arbitrary-precision binary floating point (`big.Float`); the nearest
  Bend encoding is scaled-integer fixed point (e.g. coefficient at
  10⁸ scale, range-checked under 2⁴⁸) — a *different semantics* from
  `pkg/decimal`, whose equivalence to the Go would itself need the
  Lean-style bridge of §6, now with two reference models.
- **Recurrences vs divide-and-conquer.** Bend parallelises balanced
  call trees. Goflux's indicators split into two classes: (i)
  *window-recomputed-per-index* functions (SMA sums its window at every
  `Calculate(i)`, `simple_moving_average.go:32-34`; cumulative
  gains/losses likewise) — these are embarrassingly parallel across
  `i` and are the only plausible Bend kernels; and (ii) *sequential
  recurrences* (EMA recurses on `i−1`, `exponential_moving_average.go:44`;
  Wilder-style smoothings and stateful/streaming variants likewise).
  EMA is a linear recurrence with a closed-form weighted sum, so a
  parallel scan is *possible* in principle — but Bend has no scan
  primitive, values are affine (arrays/closures cannot be shared), and
  expressing a prefix scan as balanced divide-and-conquer over affine
  arrays is a research-flavoured detour to recompute what Go does in
  O(n) with a cache.
- **Proof ergonomics.** Bend proofs are term-mode rewrites with no
  tactics or proof search, everything annotated, no type classes. For
  induction-heavy laws (EMA bounds, resample conservation) Lean/Mathlib
  is simply the more productive environment today; Bend's own kernel
  (`--verdict`) is proven in Lean, and its README is candid that the
  parser/translation into that kernel and the 99%-AI-written compiler
  are not yet fully audited. Laws are proven about Bend semantics;
  backends can still differ (their F32-NaN caveat).
- **Ecosystem.** One C file per program, no separate compilation, no
  HTTP/JSON/regex libraries (foreigns only), JS target single-core.
  Even as an experiment, getting series data in/out of a Bend binary
  is bespoke marshalling work.

**Recommendation.** Do not put Bend on the production path. If curiosity
(and GPU offload for very long series) justifies it, time-box **2–4 pw**
for one experiment with a hard decision gate: scaled-integer SMA and
window min/max kernels over fixed-point input, `LAWS.bend` stating the
window laws, differential-tested against Go on the same fixed-point
inputs — continue only if it is both provably law-abiding *and*
measurably faster than the Go window recomputation. The state machines
(TradingRecord, RuleStrategy, telemetry) are not Bend candidates at
all: goroutines, channels and HTTP are TLA+'s home ground, and §1
already covers them.

## 8. Recommended sequence

1. **Now (this PR):** land `formal/` + this document; add
   `formal/check.sh` to CI (pinned Everystate, `timeout 300`) so spec
   and code changes review together. Fix F1 (guard/unexport the raw
   setters) and the F5 clamp as separate small Go PRs — the specs
   already written will catch regressions in intent.
2. **Next, highest value per effort:** `everystate conform` traces.
   Instrument Go tests to log `Operate` calls / telemetry send-decisions
   as JSONL and check them against `TradingRecord.tla` /
   `TelemetryReporter.tla`. This converts model↔code conformance from
   inspection (§5.5) into a mechanical check.
3. **Then Lean phases 0–1** (§6.3): vector harness + decimal reference
   laws. Reassess at the phase-1 gate before indicators/resample.
4. **Bend:** only as the gated experiment of §7. Default answer: no.

---

*Sources: Everystate README/CONFORMANCE/BENCHMARK on `main` (fetched
2026-12-12); Bend 2 README on `main` (bendlang/bend, fetched
2026-12-13); all Go line references read at `d7ca588`. Everystate
0.4.11 run outputs are reproduced in `formal/README.md` summary form;
rerun `formal/check.sh` for the full logs.*
