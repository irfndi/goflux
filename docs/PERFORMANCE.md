# Performance

GoFlux went through a dedicated optimization pass targeting the workloads
the library actually runs in production-like use:

- evaluating indicators over every bar of a long series (sequential scans),
- running backtests where a strategy is evaluated on every bar,
- loading market data (CSV) into a `TimeSeries`,
- constructing indicators and querying a single (usually the last) index.

All numbers below were measured on an Apple M1 (darwin/arm64) with the
same deterministic series before and after the changes. Indicator values
(checksums over full scans) are unchanged.

## Headline results (sequential full-series scans)

| Workload | Bars | Before | After | Speedup | Allocations before → after |
| --- | --- | --- | --- | --- | --- |
| SMA(200) scan | 100k | 7089 ms | 5.6 ms | **1267×** | 40.5M → 2 |
| EMA(26) scan | 20k | 26,497 ms | 0.71 ms | **37,000×** | 450M → 9 |
| RSI(14) scan | 15k | 16,103 ms | 1.9 ms | **8,600×** | 300M → 16 |
| MACD scan | 15k | 9,913 ms | 1.0 ms | **9,700×** | 225M → 16 |
| VWAP scan | 8k | 8,851 ms | 0.96 ms | **9,200×** | 128M → 34 |
| Variance (expanding) scan | 20k | 135,426 ms | 0.79 ms | **171,000×** | 2.40B → 0 |
| Bollinger(20) scan | 50k | 514 ms | 5.5 ms | 93× | 15.3M → 4 |
| Windowed StdDev(20) scan | 50k | 460 ms | 4.0 ms | 115× | 12.8M → 2 |
| Maximum(200) scan | 50k | 158 ms | 1.6 ms | 101× | 100k → 13 |
| ATR(14) scan | 50k | 122 ms | 6.2 ms | 20× | 3.0M → 2 |
| Stochastic(14) scan | 50k | 41 ms | 3.7 ms | 11× | 550k → 55 |
| Donchian(20) scan | 50k | 16 ms | 1.8 ms | 9× | 50k → 26 |
| Decimal Add/Mul/Div ×1e6 | 1e6 | 422 ms | 8.5 ms | 49× | 7.0M → 0 |
| Backtest (SMA-cross strategy) | 50k | 216 ms | 6.2 ms | 35× | 5.9M → 6,372 |
| LoadCSV | 100k rows | 174 ms | 86 ms | 2.0× | 3.62M → 200k |

Cross-rule backtest (EMA cross, 20k bars): 64 ms → 11.7 ms, and the
pre-change code path was super-linear in series length (see below), so
the gap grows with series size.

Memory per candle (200k-candle series, heap after GC):

| Construction | Before | After | Reduction |
| --- | --- | --- | --- |
| From `decimal.New(float64)` | 386 B/candle, 11 allocs/candle | 154 B/candle, 1 alloc/candle | 2.5× heap, 11× fewer allocs |
| From strings (CSV/API style) | 746 B/candle, 36 allocs/candle | 154 B/candle, 1 alloc/candle | 4.9× heap, 36× fewer allocs |

## What was wrong

1. **Every arithmetic operation allocated.** `decimal.Decimal` wrapped a
   `*big.Float`; each `Add`/`Sub`/`Mul`/`Div` allocated a new `big.Float`
   plus its mantissa words. Indicator math is nothing but arithmetic, so
   a full-series scan performed millions of allocations.
2. **Window indicators recomputed their window on every bar.** SMA summed
   `window` values per call (O(n·w) per scan), Bollinger/StdDev added a
   second O(w) pass with `Pow(2)` per element, Stochastic/Donchian
   rescanned highs/lows, ATR rebuilt a `TrueRange` indicator per element,
   and Variance recomputed the entire history — O(n²) per scan — while
   also constructing a fresh SMA per call. VWAP re-summed its prefix on
   every call (O(n²)).
3. **Recursive indicators had a 10,000-entry result cache.** EMA/MMA/RMA
   recursed to the previous index and cached results in a slice capped
   at 10,000 entries. Beyond the cap nothing was cached, so
   `Calculate(i)` recursed O(i) *per call* — O(n²) per scan, with deep
   recursion — and the cache stored one heap-allocated `*Decimal` per
   entry.
4. **Per-call reconstruction.** CCI rebuilt three sub-indicators on every
   call; Slow Stochastic rebuilt its SMA per call; Hull rebuilt two WMAs
   per call — discarding any rolling state each time.
5. **Cross rules rescanned history.** `CrossUp`/`CrossDown` walked
   backwards from the current bar to the start of the current regime on
   every evaluation, and strategy wrappers evaluate entry/exit rules on
   alternating bars, so the backward walks interacted badly with every
   other cache.
6. **Backtester built O(n) metrics views unconditionally**, even when no
   analyzer was registered (including a `Decimal` division per bar).

## What changed

- **`pkg/decimal` — hybrid float64/big decimal.** Values store a float64
  inline (zero allocation) and use float64 arithmetic, with an exact
  big.Float fallback for integer results at or beyond 2^53 and for
  inputs that genuinely need more than float64 precision (more than 15
  significant digits, or a decimal exponent outside [-15, 15] — e.g.
  `9007199254740993.5` still rounds exactly as before). String parsing,
  formatting (including tie-to-even), JSON marshaling, and comparisons
  preserve prior observable behavior. Typical prices fit the fast path:
  decimal arithmetic went from ~150 ns/op + allocations to ~1.5 ns/op,
  0 allocs.
- **Rolling window engine (`pkg/indicators/rolling.go`).**
  - `slidingWindow`: ring buffer with rolling sum and sum-of-squares,
    O(1) amortized forward *and* backward-by-one steps, direct reload on
    jumps, periodic drift correction. Powers SMA, windowed StdDev,
    MeanDeviation, ATR, windowed VWAP, Vortex, cumulative gains/losses.
  - `slidingExtremum`: monotonic deque for sliding min/max — SMA-era
    O(w) rescans for Maximum/Minimum, Stochastic %K, Donchian bands
    (and, through them, Williams %R, Ichimoku, Chandelier Exit) are now
    O(1) amortized per bar.
  - WMA maintains its weighted sum via
    `N(i+1) = N(i) − windowSum(i) + w·x(i+1)`.
- **Iterative smoothers with checkpoints.** EMA/MMA/RMA share a
  `recursiveSmoother`: an iterative forward cursor (no recursion, O(1)
  work per sequential step), sparse checkpoints every 256 indices for
  backward queries, and a 1024-entry recent-values ring so
  `Calculate(i-1)` after `Calculate(i)` and short gap replays stay O(1).
  Memory is O(n/256) checkpoints + a fixed ring, instead of a capped
  per-index pointer cache that silently turned quadratic past 10k bars.
- **VWAP stores prefix sums**, making each query O(1) after the prefix is
  built (was O(n) re-summing per call).
- **Variance is an expanding rolling sum/sum-of-squares** with a direct
  O(n) single-query path (was O(n²) with a fresh SMA per call).
- **Cross rules are incremental.** `crossRule` maintains
  "has an opposite-or-equal comparison occurred" as state and advances
  through evaluation gaps bar-by-bar, so total work over a backtest is
  O(n) per rule instead of O(regime length) per bar. Arbitrary
  (backward/random) access patterns re-anchor with one scan and return
  identical results (verified against a legacy-semantics oracle in
  tests).
- **Backtester** only materializes metrics trade/equity views when at
  least one analyzer is registered.
- **CSV loader** reuses the record slice (`ReuseRecord`) and indexes the
  still-private series directly during post-processing.

All converted indicators remain correct under ascending, descending, and
shuffled access patterns; `TestBackwardAccessMatchesSequentialReference`
and `TestRollingIndicatorsMatchNaiveReference` verify this against
sequential/naive references, and the stateful indicators are safe for
concurrent `Calculate` calls (covered by
`TestRollingIndicatorsConcurrentAccess` under `-race`).

## Regression benchmarks

- `pkg/decimal`: `BenchmarkDecimalAdd`, `...AddMulDiv`,
  `...NewFromString`, `...NewFromStringHighPrecision`, `...Cmp`
  (currently ~5 ns/op Add, 0 allocs).
- `pkg/indicators`: `BenchmarkWorkload*Scan` — fresh-indicator
  sequential scans over a 20k-bar series (deliberately above the old
  10k cache cap so super-linear regressions surface immediately).
- `pkg/backtest`: `BenchmarkBacktestSequentialScan`,
  `BenchmarkBacktestCrossRuleScan` — full 20k-bar backtests with
  per-bar strategy evaluation.

Run them with:

```sh
go test -run xxx -bench 'BenchmarkWorkload|BenchmarkBacktest|BenchmarkDecimal' -benchmem ./pkg/...
```

## Notes and remaining bottlenecks

- The pre-existing CodSpeed construction benchmarks build their series
  through `testutils.RandomTimeSeries`, which stringifies float64 values
  to ~17 significant digits. Those values take the decimal big path by
  design (they genuinely carry more precision than float64), so those
  benchmarks show smaller (still 1.6–40×) gains. Series built from
  `decimal.New` or from typical ≤15-significant-digit price strings —
  the common programmatic and CSV cases — take the full fast path
  reflected in the table above.
- `TimeSeries.GetCandle` takes a read lock per call. With arithmetic now
  nearly free, lock acquisition is a visible fraction of per-bar cost in
  profiles. It was kept for thread safety; a lock-free snapshot accessor
  would be an API-level decision.
- CSV loading is now dominated by timestamp parsing and CSV field
  handling (~0.9 µs/row), not decimal parsing.
- Memory per candle has a floor set by the data itself (five prices, a
  volume, and a time period per candle); the wins above come from
  eliminating per-value heap objects and all per-operation allocation,
  not from storing less market data.
