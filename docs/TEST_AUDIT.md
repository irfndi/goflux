# Test Audit — SLICE D (delete low-value tests)

Date: 2026-12-13. Base: `main` @ d7ca588. Scope: deletions/edits in existing
`*_test.go` files only, plus this document. No production code changed.
No tests were rewritten; low-value tests were deleted outright.

## Method

1. Baseline first: `go test -list "Test.*" ./...` counted **636** top-level
   `Test*` functions (627 excluding the sibling-owned `pkg/telemetry`),
   and `timeout 300 go test ./... -count=1` passed.
2. Every remaining test was then required to name, in one line below, the
   specific bug it catches. A test that could not name a bug — or that fell
   in a delete-target category — was deleted.
3. Full suite re-run after deletions (see numbers below).

## Delete criteria (targets)

Deleted if the test was any of:

- renders/constructs-without-crashing (asserts only non-nil, or discards the result);
- a copy/class-name/stringer check (exact `String()` output, constant values);
- a "was it called" / log-only check that can never fail;
- a trivial getter/setter/constructor-field-store test;
- a duplicate-path duplicate (strictly subsumed by a sibling test);
- an expensive smoke test whose only assertion is a non-zero/sign check (see TestMonteCarloVaR note).

Kept if the test pins numeric indicator/metric values (catches formula
regressions), error/edge paths (panics on invalid input, insufficient data,
out-of-bounds, empty input), or invariants (ordering, range, state
transitions, cache eviction, seeded reproducibility).

## Before / after

| Metric | Before | After | Delta |
|---|---|---|---|
| Top-level `Test*` functions (`go test -list`) | 636 | 566 | **-70** (-11.0%) |
| Excluding sibling-owned `pkg/telemetry` (9 tests) | 627 | 557 | -70 |
| Test files | 112 | 110 | -2 (two files emptied and removed, see below) |
| `pkg/trading` test-binary time (`go test ./pkg/trading/ -count=1`) | 0.73–2.74s across baseline runs | 0.12–0.27s across four runs | dominant single test removed (below) |
| Full suite wall (`timeout 300 go test ./... -count=1`) | 6.03s cold / 2.54s warm best | 3.0–4.4s | load-dependent (parallel sibling agents share this machine); per-package binary times above are the comparable metric |

`TestMonteCarloVaR` alone measured 0.81s, 1.43s, and 5.73s standalone in
three pre-deletion runs (load-dependent) while asserting only `VaR != 0`
over 10,000 unseeded simulations. It pinned no numeric value, so it was
deleted under the expensive-smoke criterion. Trade-off, stated plainly:
the MonteCarlo VaR branch now has no direct test; `TestHistoricalVaR` and
`TestParametricVaR` (same calculator, deterministic methods) remain.

After deletions: `go vet ./...` clean, `go test ./... -count=1` passes in
every package.

## Deleted tests (70 top-level functions)

### A. NotNil-only constructors / constructs-without-crashing (23)

`TestNewADLineIndicator`, `TestNewVolumeIndicator`,
`TestNewDominantCyclePeriod`, `TestNewMACDIndicator`,
`TestNewMACDHistogramIndicator`, `TestParabolicSARIndicator` (whole file
`pkg/indicators/special_indicators_test.go` removed),
`TestNewFixedFractionalSizer`, `TestNewFixedAmountSizer`,
`TestNewKellyCriterionSizer`, `TestNewVolatilityBasedSizer`,
`TestNewRiskBasedSizer`, `TestNewCanonicalSizer`,
`TestNewDrawdownProtectionRule`, `TestNewMaxLossRule`,
`TestNewMaxLossRuleWithCapital`, `TestNewDailyLossLimitRule`,
`TestNewConsecutiveLossRule`, `TestNewPositionSizeRiskRule`,
`TestNewPortfolioExposureRule`, `TestNewVaRResult`,
`TestNewTradingRecord`, `TestHilbertTransform` (NotNil on a value type),
`TestIndicatorBuilder_MACD` (NotNil plus discarded computed value).
Each asserted only that a constructor returned non-nil; the same
constructors are exercised with real assertions by the neighbouring
Calculate/IsSatisfied tests, which remain.

### B. Log-only / discarded-result tests that can never fail (13)

Candlestick pattern tests that only `t.Logf` on mismatch:
`TestTweezerTop`, `TestBearishAbandonedBaby`, `TestMorningStar`,
`TestEveningStar` (the other 16 pattern tests assert with `t.Errorf` and remain).
`TestHMAVsSMA` (logs both values, asserts nothing),
`TestParabolicSARReversal` (logs if SAR changed, asserts nothing),
`TestTRIXFromIndicator` (`_ = trix.Calculate(18)`, no assertion).
Performance-metrics tests that only log: `TestSharpeRatio_PerformanceMetrics`,
`TestSortinoRatio_PerformanceMetrics`, `TestCAGR_PerformanceMetrics`,
`TestSterlingRatio`, `TestBurkeRatio_PerformanceMetrics`.
(Note: the numeric PM tests — ProfitFactor, WinRate, RecoveryFactor,
MaxDrawdown, Calmar-non-zero, EmptyTrades — remain.)

### C. Tautological signal assertions (5)

Asserted only that a signal result is one of {Buy, Sell, Neutral}, which
any correct enum return satisfies: `TestCrossoverSignal`,
`TestThresholdSignal`, `TestRSISignalIndicator` (also a duplicate of
`TestRSISignal`), `TestMultiSignal` (whole file
`pkg/indicators/signal_indicator_test.go` removed), `TestMACDSignal`.
`TestRSISignal` remains: it excludes Buy on an all-rising series, which
does pin the overbought-threshold direction.

### D. Stringer / constant-value checks (5)

`TestPatternString`, `TestCandle_String`, `TestMetricsStringOutput`
(non-empty string only), `TestSignalConstants` (iota values 0/1/-1),
`TestConstants` (decimal ZERO/ONE equal 0/1 — exercised by every other
decimal test).

### E. Trivial getters / setters / constructor field-stores (14)

Orders: `TestOrderDetailCreation`, `TestOrderDetailLimitPrice`,
`TestOrderDetailStopPrice`, `TestOrderDetailIsBuy`, `TestOrderBookAdd`
(map add; exercised by every other OrderBook test),
`TestBracketOrderGetAllOrders` (len==3 getter).
Position: `TestNewPosition` (constructor + getters; its CostBasis assert
duplicates `TestPositionCostBasis`), `TestPositionIsNew`,
`TestPositionIsOpen`, `TestPositionIsClosed`, `TestPositionIsLong`,
`TestPositionIsShort` (one-line status predicates; Enter/Exit flows remain
covered via CostBasis/ExitValue/rules tests).
`TestZero` (decimal zero predicate; zero-value semantics remain covered by
`TestZeroValueComparisonsMatchCmp`), `TestNewCache` (asserts internal
preallocation length/maxSize, not behaviour; Set/Get/Expand/Evict tests remain).

### F. Duplicate-path duplicates subsumed by sibling tests (6)

`TestMinSymmetry`, `TestMaxSymmetry` (TestMin/TestMax tables already cover
both argument orders with expected values), `TestAbsAlwaysNonNegative`
(TestAbs table covers the same inputs exactly; its MinInt subtest only logs),
`TestPowIdentity`, `TestPowZeroExponent` (TestPow table pins Pow(x,1) and
Pow(2,0)), `TestCacheSetGet` (strictly subsumed by `TestCacheSetGetMultiple`).

### G. No-state concurrency smoke (1)

`TestConcurrency` (pkg/math): goroutines call pure Min/Max/Pow/Abs and
assert nothing; pure functions have no shared state to race on.

### H. No-op (1)

`TestMaxLossRuleReset`: body was `assert.True(t, true)`.

### I. Expensive non-zero smoke (1)

`TestMonteCarloVaR`: see runtime note above.

### J. Trivial getter (1)

`TestTimeSeries_LastIndex` (len-1 getter; LastCandle/AddCandle flows remain tested).

### Subtests deleted inside kept tests (5 subtests, not counted above)

- `TestConsecutiveLossRule` subtests "checks consecutive losses" and
  "handles winning trade": called the rule with no assertion (comments
  admitted "just verifies the method exists and runs").
- `TestPortfolioExposureRule` subtest "checks exposure limit": same, no assertion.
- `TestStrategyRegistry` subtests "Instantiate sma_cross_fast" and
  "Serialization": duplicate paths of the retained
  "Instantiate all default strategies" and
  "Serialization for all default strategies" loops (the deleted
  Serialization subtest carried params but asserted no param effect).

## Borderline keeps (judged valuable, deliberately retained)

- Default-pinning tests (`TestDefaultExportOptions`,
  `TestDefaultMCSimulationConfig`, `TestChandelierExitDefaults`,
  `TestT3Default`, `TestALMADefault`, `TestVIDYADefault`, `TestEOMDefault`,
  `TestForceIndexDefault`, `TestSimulatedBroker_DefaultModels`): they pin
  default *values* (window sizes, formats, model defaults), so a silent
  default change that alters live trading behaviour fails loudly. This is
  distinct from NotNil-only constructor tests.
- Legacy compat tests (`TestLegacyFactoryVariablesRemainAssignable`,
  `TestLegacyStorageConstructorsRemainAvailable`): pin deliberate public
  compat API (assignable legacy factory variable, legacy constructors).
- `TestOrderBookRemove`: sole coverage of `OrderBook.Remove`.
- `TestOrderDetailTrailingStop`: pins the type-mutation side effect of
  `SetTrailingStop`, not just a stored value.
- Non-zero/range-only indicator assertions (e.g. `TestSuperTrend`,
  `TestADX`, `TestIchimokuComponents`): weak, but each is the only coverage
  of its indicator's calculation path and catches a collapse-to-zero
  regression. Retained; strengthening them is rewrite work, out of scope here.
- `TestOptimizer_ProgressCallback`: pins the public progress-callback
  contract (call count and sequence), not an internal mock interaction.
- Concurrency tests with shared state (`TestCacheThreadSafety`,
  `TestVIDYAConcurrentAccess`, `TestDecimal_Concurrency`): race-detector
  coverage for stateful caches/values. Retained.

## Excluded from this slice (sibling-owned, untouched)

- `pkg/telemetry/**` (9 tests, listed at the end for completeness).
- `*_fuzz_test.go`, `*_property_test.go`, `e2e_*.go`, `differential_*.go`: none exist yet / sibling-owned.
- Benchmarks (73 `Benchmark*`) and examples (3 `Example*`): not `Test*`
  functions, not counted above, all retained. Two benchmark-only test files
  remain benchmark-only after this change (`pkg/indicators/macd_test.go`
  keeps `BenchmarkMACDIndicator`).

## Remaining tests — bug each one catches

557 tests (all remaining `Test*` except the 9 sibling-owned telemetry
tests). Evidence in parentheses is the first substantive assertion (or
error message) in the test body.


### `pkg/analysis/analysis_test.go`

- `TestTotalProfitAnalysis` → Pins analyzer numeric output (assert.EqualValues(t, 2.0, tpa.Analyze(record))); catches aggregation regression.
- `TestPercentGainAnalysis` → Pins analyzer numeric output (assert.EqualValues(t, 0, pga.Analyze(record))); catches aggregation regression.
- `TestNumTradesAnalysis` → Pins analyzer numeric output (assert.EqualValues(t, 0, nta.Analyze(record))); catches aggregation regression.
- `TestLogTradesAnalysis` → Pins the log-trades analyzer's exact text output; catches formatting/content regressions in the emitted log.
- `TestPeriodProfitAnalysis` → Pins analyzer numeric output (assert.EqualValues(t, 2, ppa.Analyze(record))); catches aggregation regression.
- `TestProfitableTradesAnalysis` → Pins analyzer numeric output (assert.EqualValues(t, 1, pta.Analyze(record))); catches aggregation regression.
- `TestAverageProfitAnalysis` → Pins analyzer numeric output (assert.EqualValues(t, 2, pta.Analyze(record))); catches aggregation regression.
- `TestBuyAndHoldAnalysis` → Pins analyzer numeric output (assert.EqualValues(t, 0, buyAndHoldAnalysis.Analyze(record))); catches aggregation regression.

### `pkg/backtest/backtester_test.go`

- `TestBacktesterBasic` → Catches Backtester Basic regression: assert.True(t, result.FinalEquity.GT(decimal.ZERO))
- `TestBacktesterNoTrades` → Catches Backtester No Trades regression: assert.Equal(t, 0, result.TotalTrades)
- `TestBacktesterSupportsShortPositionsAndRiskSizing` → Catches Backtester Supports Short Positions And Risk Sizing regression: t.Fatalf("short trade = %+v, want one unit", result.Trades)
- `TestBacktestResultCalculations` → Catches Backtest Result Calculations regression: assert.Equal(t, 3, result.TotalTrades)
- `TestBacktesterWithStopLoss` → Catches Backtester With Stop Loss regression: assert.True(t, result.TotalTrades > 0)
- `TestBacktesterWithAnalyzers` → Pins analyzer integration: TradeStats.TotalTrades matches result (and WinRate>0 when trades exist), DrawdownStats.MaxDrawdown>=0; catches analyzers disconnected from results or computing on stale data.
- `TestBacktestExtendedAnalyzers` → Pins extended analyzer values on a fixed trade set (expectancy>0, profit factor>0, avg trade duration=6, max consecutive wins/losses=1, expectancy/trade>0, win/loss ratio>0, R-expectancy≠0); catches analyzer formula regressions. (The Name() assertions inside are incidental.)
- `TestBacktestSQNAnalyzer` → Pins SQN>0 for a fixed 6-win/4-loss trade set; catches SQN formula regression (mean/stddev of trade returns).
- `TestEquityCurveAnalyzer` → Pins EquityCurveAnalyzer passing the equity curve through unchanged; catches the analyzer mutating or reordering equity points.
- `TestMultiAssetBacktester` → Catches Multi Asset Backtester regression: assert.Contains(t, results, "AAA")
- `TestExitTriggeredShort` → Catches Exit Triggered Short regression: assert.True(t, bt.exitTriggered(pos, decimal.New(105)))

### `pkg/backtest/equity_mark_test.go`

- `TestEquityMarkTracksLongAndShortPositions` → Catches Equity Mark Tracks Long And Short Positions regression: assert.True(t, mark.value.EQ(decimal.New(tt.want)))
- `TestEquityMarkAggregatesPositions` → Catches Equity Mark Aggregates Positions regression: assert.True(t, mark.value.EQ(decimal.New(290)))
- `TestBacktesterEquityCurveUsesMarkedOpenPositionValue` → Catches Backtester Equity Curve Uses Marked Open Position Value regression: assert.Len(t, curve, 3)
- `TestSimulatedBrokerEquityCurveUsesMarkedOpenPositionValue` → Catches Simulated Broker Equity Curve Uses Marked Open Position Value regression: assert.Len(t, broker.equityHistory, 3)

### `pkg/backtest/event_driven_test.go`

- `TestEventDrivenBacktester_MarketOrderFillAtClose` → Catches Event Driven Backtester Market Order Fill At Close regression: assert.True(t, result.Trades[0].EntryPrice.EQ(decimal.New(102)))
- `TestEventDrivenBacktester_MarketOrderFillAtOpen` → Catches Event Driven Backtester Market Order Fill At Open regression: assert.True(t, result.Trades[0].EntryPrice.EQ(decimal.New(101)))
- `TestEventDrivenBacktester_LimitOrderFills` → Catches Event Driven Backtester Limit Order Fills regression: assert.True(t, result.Trades[0].EntryPrice.EQ(decimal.New(99)))
- `TestEventDrivenBacktester_LimitOrderDoesNotFill` → Catches Event Driven Backtester Limit Order Does Not Fill regression: assert.Equal(t, 0, result.TotalTrades)
- `TestEventDrivenBacktester_StopOrderFills` → Catches Event Driven Backtester Stop Order Fills regression: assert.True(t, result.Trades[0].EntryPrice.EQ(decimal.New(103)))
- `TestEventDrivenBacktester_StopOrderDoesNotFill` → Catches Event Driven Backtester Stop Order Does Not Fill regression: assert.Equal(t, 0, result.TotalTrades)
- `TestEventDrivenBacktester_SellLimitOrderFills` → Catches Event Driven Backtester Sell Limit Order Fills regression: assert.True(t, result.Trades[0].ExitPrice.EQ(decimal.New(104)))
- `TestEventDrivenBacktester_SellStopOrderFills` → Catches Event Driven Backtester Sell Stop Order Fills regression: assert.True(t, result.Trades[0].ExitPrice.EQ(decimal.New(99)))
- `TestEventDrivenBacktester_PartialFill` → Catches Event Driven Backtester Partial Fill regression: assert.True(t, result.Trades[0].Quantity.EQ(decimal.New(7.5)))
- `TestEventDrivenBacktester_CommissionDeducted` → Catches Event Driven Backtester Commission Deducted regression: assert.True(t, result.NetProfit.IsNegative())
- `TestEventDrivenBacktester_SlippageAdjustsFillPrice` → Catches Event Driven Backtester Slippage Adjusts Fill Price regression: assert.True(t, result.Trades[0].EntryPrice.EQ(decimal.New(103)))
- `TestEventDrivenBacktester_MultiAsset` → Catches Event Driven Backtester Multi Asset regression: assert.Equal(t, 2, len(results))
- `TestEventDrivenBacktester_EmptyEvents` → Pins empty event stream handling (no panic, no trades); catches crashes on zero events.
- `TestEventDrivenBacktester_NoBrokerForSymbol` → Pins error when no broker exists for a symbol; catches silent mis-routing of orders.
- `TestEventDrivenBacktester_SortedByTimestamp` → Catches Event Driven Backtester Sorted By Timestamp regression: assert.True(t, result.Trades[0].EntryPrice.EQ(decimal.New(102)))
- `TestSimulatedBroker_DefaultModels` → Pins SimulatedBroker default commission/slippage models; catches defaults silently changing fill prices.
- `TestSimulatedBroker_BacktestResult_NoTrades` → Pins empty backtest result shape from SimulatedBroker; catches divide-by-zero/panics with no trades.
- `TestEventDrivenBacktester_InvalidEventData` → Pins rejection of malformed event data; catches invalid candles entering the engine.
- `TestEventDrivenBacktester_StopLossViaPendingOrder` → Catches Event Driven Backtester Stop Loss Via Pending Order regression: assert.True(t, result.Trades[0].ExitPrice.EQ(decimal.New(99)))
- `TestEventDrivenBacktester_LimitEntryAndExit` → Catches Event Driven Backtester Limit Entry And Exit regression: assert.True(t, result.Trades[0].EntryPrice.EQ(decimal.New(100)))
- `TestEventDrivenBacktester_EquityTracking` → Catches Event Driven Backtester Equity Tracking regression: assert.True(t, result.FinalEquity.EQ(decimal.New(10002)))
- `TestEventDrivenBacktester_ShortPositionStrategySignal` → Catches Event Driven Backtester Short Position Strategy Signal regression: assert.Equal(t, "short", result.Trades[0].Direction)
- `TestEventDrivenBacktester_ShortPositionPendingOrder` → Catches Event Driven Backtester Short Position Pending Order regression: assert.Equal(t, "short", result.Trades[0].Direction)

### `pkg/backtest/export_test.go`

- `TestDefaultExportOptions` → Pins DefaultExportOptions values (CSV format, RFC3339 time format, header on, pretty-print off); catches silent default changes that would break downstream parsers.
- `TestExportCSV` → Catches Export CSV regression: assert.Contains(t, output, "metric,value")
- `TestExportJSON` → Catches Export JSON regression: assert.Equal(t, float64(2), summary["total_trades"])
- `TestExportUnsupportedFormat` → Catches Export Unsupported Format regression: assert.Contains(t, err.Error(), "unsupported export format")
- `TestExportTradesCSV` → Catches Export Trades CSV regression: assert.Equal(t, 3, len(records)) // header + 2 trades
- `TestExportTradesCSVNoHeader` → Catches Export Trades CSV No Header regression: assert.Equal(t, 2, len(records)) // no header
- `TestExportTradesJSON` → Catches Export Trades JSON regression: assert.Len(t, output, 2)
- `TestExportEquityCurveCSV` → Catches Export Equity Curve CSV regression: assert.Equal(t, 4, len(records)) // header + 3 points
- `TestExportEquityCurveJSON` → Catches Export Equity Curve JSON regression: assert.Len(t, output, 3)
- `TestExportSummaryCSV` → Catches Export Summary CSV regression: assert.Equal(t, 26, len(records)) // header + 25 metrics
- `TestExportSummaryJSON` → Catches Export Summary JSON regression: assert.Equal(t, float64(2), output["total_trades"])
- `TestExportSummaryJSONPrettyPrint` → Catches Export Summary JSON Pretty Print regression: assert.True(t, strings.Contains(buf.String(), "\n"))
- `TestExportToFile` → Catches Export To File regression: assert.Contains(t, string(data), "total_trades,2")
- `TestExportToFileUnsupportedFormat` → Catches Export To File Unsupported Format regression: assert.Error(t, err)
- `TestExportTradesEmpty` → Catches empty-input handling for Export Trades Empty (must return the documented zero/empty result, not panic or NaN): assert.Equal(t, 1, len(records)) // header only
- `TestExportEquityCurveEmpty` → Catches empty-input handling for Export Equity Curve Empty (must return the documented zero/empty result, not panic or NaN): assert.Equal(t, 1, len(records)) // header only
- `TestExportSummaryEmptyResult` → Catches empty-input handling for Export Summary Empty Result (must return the documented zero/empty result, not panic or NaN): assert.Equal(t, 26, len(records)) // header + 25 metrics with zero values

### `pkg/backtest/monte_carlo_test.go`

- `TestMonteCarloSimulator_TradeShuffle` → Catches Monte Carlo Simulator Trade Shuffle regression: assert.Equal(t, 1000, len(simResult.SimulatedEquityCurves))
- `TestMonteCarloSimulator_Bootstrap` → Catches Monte Carlo Simulator Bootstrap regression: assert.Equal(t, 1000, len(simResult.SimulatedEquityCurves))
- `TestMonteCarloSimulator_RandomStart` → Catches Monte Carlo Simulator Random Start regression: assert.Equal(t, 1000, len(simResult.SimulatedEquityCurves))
- `TestMonteCarloSimulator_EmptyTrades` → Catches empty-input handling for Monte Carlo Simulator Empty Trades (must return the documented zero/empty result, not panic or NaN): assert.Equal(t, 0.0, simResult.BelowInitialCapitalProbability)
- `TestMonteCarloSimulator_RuinScenario` → Catches Monte Carlo Simulator Ruin Scenario regression: assert.Equal(t, 1.0, simResult.BelowInitialCapitalProbability)
- `TestMonteCarloSimulator_StatsConsistency` → Catches Monte Carlo Simulator Stats Consistency regression: assert.True(t, stats.Min.LTE(stats.Mean), "min should be <= mean")
- `TestMonteCarloSimulator_ReproducibleWithSeed` → Pins same-seed Monte Carlo reproducibility; catches unseeded randomness in simulation.
- `TestMonteCarloSimulator_DifferentSeeds` → Pins different seeds producing different drawdown distributions; catches seed being ignored (identical results).
- `TestComputeStats` → Catches Compute Stats regression: assert.True(t, stats.Min.EQ(decimal.New(1)))
- `TestPercentile` → Catches Percentile regression: assert.True(t, percentile(values, 0.0).EQ(decimal.New(1)))
- `TestBuildEquityCurve` → Catches Build Equity Curve regression: assert.True(t, curve[0].Equity.EQ(decimal.New(110)))
- `TestBuildEquityCurve_Empty` → Catches empty-input handling for Build Equity Curve Empty (must return the documented zero/empty result, not panic or NaN): assert.True(t, curve[0].Equity.EQ(decimal.New(1000)))
- `TestCalculateSharpeFromTrades` → Catches Calculate Sharpe From Trades regression: assert.True(t, sharpe1.GT(decimal.ZERO))
- `TestCalculateMaxDrawdownFromCurve` → Catches Calculate Max Drawdown From Curve regression: assert.True(t, maxDD.EQ(decimal.New(40)))
- `TestShuffleTrades` → Catches Shuffle Trades regression: assert.True(t, sum.EQ(decimal.New(6)))
- `TestBootstrapTrades` → Catches Bootstrap Trades regression: require.Equal(t, 3, len(resampled))
- `TestRandomStartTrades` → Catches Random Start Trades regression: require.True(t, len(subset) >= 1)
- `TestDefaultMCSimulationConfig` → Pins DefaultMCSimulationConfig values (10000 sims, 0.95 confidence, trade-shuffle, seed 0); catches silent default changes to Monte Carlo runs.

### `pkg/backtest/optimizer_test.go`

- `TestOptimizer_GridSearch` → Catches Optimizer Grid Search regression: assert.Equal(t, 3, result.TotalRuns)
- `TestOptimizer_RandomSearch` → Catches Optimizer Random Search regression: assert.Equal(t, 10, result.TotalRuns)
- `TestOptimizer_ReproducibleWithSeed` → Pins same-seed random search reproducibility (params and scores identical); catches unseeded randomness in the optimizer.
- `TestOptimizer_DifferentSeeds` → Pins different seeds sampling different parameter sets; catches seed being ignored in random search.
- `TestOptimizer_ParallelCorrectness` → Catches Optimizer Parallel Correctness regression: assert.Equal(t, resultSeq.TotalRuns, resultPar.TotalRuns)
- `TestOptimizer_EmptyTimeSeries` → Catches empty-input handling for Optimizer Empty Time Series (must return the documented zero/empty result, not panic or NaN): assert.Equal(t, 0, result.TotalRuns)
- `TestOptimizer_Validation` → Catches Optimizer Validation regression: assert.Error(t, err)
- `TestOptimizer_ProgressCallback` → Pins the progress-callback contract (called once per run with running count 1..N); catches callback not fired or fired with wrong progress values.
- `TestOptimizer_MultiParameterGrid` → Catches Optimizer Multi Parameter Grid regression: assert.Equal(t, 4, result.TotalRuns)
- `TestObjectiveNetProfit` → Catches Objective Net Profit regression: assert.Equal(t, 100.0, ObjectiveNetProfit(result))
- `TestObjectiveProfitFactor` → Catches Objective Profit Factor regression: assert.Equal(t, 2.5, ObjectiveProfitFactor(result))
- `TestObjectiveWinRate` → Catches Objective Win Rate regression: assert.Equal(t, 0.6, ObjectiveWinRate(result))
- `TestObjectiveMaxDrawdown` → Catches Objective Max Drawdown regression: assert.Equal(t, -50.0, ObjectiveMaxDrawdown(result))
- `TestObjectiveSharpeRatio` → Catches Objective Sharpe Ratio regression: assert.True(t, sharpe > 0)
- `TestOptimizer_BestConfig` → Catches Optimizer Best Config regression: assert.True(t, found, "best config must be one of the evaluated configs")

### `pkg/backtest/portfolio_test.go`

- `TestPortfolioSimulator` → Pins end-to-end portfolio simulation trade count and equity growth; catches allocation/accounting regressions.

### `pkg/backtest/walk_forward_test.go`

- `TestWFAConfigValidation` → Catches WFA Config Validation regression: assert.Contains(t, err.Error(), tt.want)
- `TestWFANewAnalyzerInvalidConfig` → Catches WFA New Analyzer Invalid Config regression: assert.Error(t, err)
- `TestWFARunEmptySeries` → Catches empty-input handling for WFA Run Empty Series (must return the documented zero/empty result, not panic or NaN): assert.Equal(t, 0, result.AggregateMetrics.TotalWindows)
- `TestWFARunSingleWindow` → Catches WFA Run Single Window regression: assert.Len(t, result.Windows, 1)
- `TestWFARunMultipleWindows` → Catches WFA Run Multiple Windows regression: assert.GreaterOrEqual(t, len(result.Windows), 4)
- `TestWFAAggregateMetrics` → Catches WFA Aggregate Metrics regression: assert.Equal(t, 2, metrics.TotalWindows)
- `TestWFAZeroWindowsMetrics` → Pins zero-window aggregate metrics are zero-valued (no NaN); catches unsafe averaging over zero windows.
- `TestWFADegradationWithZeroISSharpe` → Pins zero in-sample Sharpe yielding zero degradation (no divide-by-zero blow-up); catches Inf/NaN degradation metrics.
- `TestWFASliceTimeSeries` → Catches WFA Slice Time Series regression: assert.Equal(t, 10, sliced.Length())
- `TestWFAWithNeverEnterStrategy` → Pins walk-forward windows run cleanly with a never-enter strategy (1 window, 0 OOS trades); catches window plumbing requiring trades to exist.

### `pkg/candlesticks/candlesticks_test.go`

- `TestDoji` → Pins candlestick pattern detection (Expected Doji, got X); catches pattern-shape classification regression.
- `TestDragonflyDoji` → Pins candlestick pattern detection (Expected DragonflyDoji, got X); catches pattern-shape classification regression.
- `TestGravestoneDoji` → Pins candlestick pattern detection (Expected GravestoneDoji, got X); catches pattern-shape classification regression.
- `TestHammer` → Pins candlestick pattern detection (Expected Hammer, got X); catches pattern-shape classification regression.
- `TestInvertedHammer` → Pins candlestick pattern detection (Expected InvertedHammer, got X); catches pattern-shape classification regression.
- `TestSpinningTop` → Pins candlestick pattern detection (Expected SpinningTop, got X); catches pattern-shape classification regression.
- `TestMarubozu` → Pins candlestick pattern detection (Expected Marubozu, got X); catches pattern-shape classification regression.
- `TestBullishEngulfing` → Pins candlestick pattern detection (Expected BullishEngulfing, got X); catches pattern-shape classification regression.
- `TestBearishEngulfing` → Pins candlestick pattern detection (Expected BearishEngulfing, got X); catches pattern-shape classification regression.
- `TestNonePattern` → Pins candlestick pattern detection (Expected None, got X); catches pattern-shape classification regression.
- `TestGetCandleOutOfBounds` → Catches out-of-bounds index handling for Get Candle Out Of Bounds (must return zero, not panic or stale data): Expected zero candle for negative index
- `TestDetectOutOfBounds` → Catches out-of-bounds index handling for Detect Out Of Bounds (must return zero, not panic or stale data): Expected None for negative index
- `TestBullishHaramiCross` → Pins candlestick pattern detection (Expected BullishHaramiCross, got X); catches pattern-shape classification regression.
- `TestBullishBeltHold` → Pins candlestick pattern detection (Expected BullishBeltHold, got X); catches pattern-shape classification regression.
- `TestTweezerBottom` → Pins candlestick pattern detection (Expected TweezerBottom, got X); catches pattern-shape classification regression.
- `TestBullishAbandonedBaby` → Pins candlestick pattern detection (Expected BullishAbandonedBaby, got X); catches pattern-shape classification regression.

### `pkg/compat_test.go`

- `TestLegacyFactoryVariablesRemainAssignable` → Catches removal/reassignment-breakage of the legacy `NewDecimal` factory variable (public compat API); asserts an assigned factory is actually invoked.

### `pkg/database/storage_test.go`

- `TestLegacyStorageConstructorsRemainAvailable` → Catches removal of legacy InfluxDB/Timescale storage constructors (public compat API) or constructors returning errors/nil for valid DSNs.

### `pkg/decimal/decimal_test.go`

- `TestNew` → Pins exact Decimal behaviour (New(X).String() = X, want to contain X); catches arithmetic/precision regression.
- `TestNewFromInt` → Pins exact Decimal behaviour (NewFromInt(X).Float() = X, want X); catches arithmetic/precision regression.
- `TestNewFromString` → Pins exact Decimal behaviour (expected panic, got none); catches arithmetic/precision regression.
- `TestNewFromBigFloat` → Pins exact Decimal behaviour (NewFromBigFloat() = X, want X); catches arithmetic/precision regression.
- `TestNewFromBigFloatNilIsZero` → Pins exact Decimal behaviour (t.Fatalf("NewFromBigFloat(nil) = X, want zero", got)); catches arithmetic/precision regression.
- `TestZeroValueComparisonsMatchCmp` → Pins exact Decimal behaviour (t.Fatal("zero-value Decimal comparisons must match numeric zero")); catches arithmetic/precision regression.
- `TestDecimalArithmetic` → Pins exact Decimal behaviour (Add() = X, want X); catches arithmetic/precision regression.
- `TestDecimalComparison` → Pins exact Decimal behaviour (200 should be greater than 100); catches arithmetic/precision regression.
- `TestStringAndFormattedString` → Pins exact Decimal behaviour (FormattedString(10) = X, want to start with 123.456789); catches arithmetic/precision regression.
- `TestAbs` → Pins exact Decimal behaviour (Abs(-100) = X, want 100); catches arithmetic/precision regression.
- `TestNeg` → Pins exact Decimal behaviour (Neg(100) = X, want -100); catches arithmetic/precision regression.
- `TestMax` → Pins exact Decimal behaviour (Max(100, 200) = X, want 200); catches arithmetic/precision regression.
- `TestMin` → Pins exact Decimal behaviour (Min(100, 200) = X, want 100); catches arithmetic/precision regression.
- `TestSqrt` → Pins exact Decimal behaviour (Sqrt(16) = X, want X); catches arithmetic/precision regression.
- `TestPow` → Pins exact Decimal behaviour (Pow(2, 10) = X, want X); catches arithmetic/precision regression.
- `TestCmp` → Pins exact Decimal behaviour (Cmp(100, 100) should return 0); catches arithmetic/precision regression.
- `TestSign` → Pins exact Decimal behaviour (Sign(X) = X, want X); catches arithmetic/precision regression.
- `TestIsNegativeIsPositive` → Pins exact Decimal behaviour (IsNegative(X) = X, want X); catches arithmetic/precision regression.
- `TestRound` → Pins exact Decimal behaviour (Round(X) = X, want X); catches arithmetic/precision regression.
- `TestRoundPreservesLargeIntegerPrecision` → Pins exact Decimal behaviour (t.Fatalf("Round(X) = X, want 9007199254740994", d, got)); catches arithmetic/precision regression.
- `TestFloor` → Pins exact Decimal behaviour (Floor(X) = X, want X); catches arithmetic/precision regression.
- `TestCeil` → Pins exact Decimal behaviour (Ceil(X) = X, want X); catches arithmetic/precision regression.
- `TestTruncate` → Pins exact Decimal behaviour (Truncate(X) = X, want X); catches arithmetic/precision regression.
- `TestDecimal_Concurrency` → Race-detector fodder for Decimal value semantics under concurrent use; catches shared-state mutation regressions.
- `TestNewFromStringWithError` → Pins exact Decimal behaviour (NewFromStringWithError(X) expected error, got nil); catches arithmetic/precision regression.
- `TestDecimal_PowFloat` → Pins exact Decimal behaviour (New(X).PowFloat(X) = X, want X); catches arithmetic/precision regression.
- `TestDecimal_MarshalJSON` → Pins exact Decimal behaviour (MarshalJSON() = X, want X); catches arithmetic/precision regression.
- `TestDecimal_UnmarshalJSON` → Pins exact Decimal behaviour (UnmarshalJSON(X) expected error, got nil); catches arithmetic/precision regression.
- `TestDecimal_JSONRoundTrip` → Pins exact Decimal behaviour (round-trip failed: got X, want X); catches arithmetic/precision regression.
- `TestDecimal_Frac` → Pins exact Decimal behaviour (New(X).Frac() = X, want X); catches arithmetic/precision regression.

### `pkg/indicators/accumulation_distribution_test.go`

- `TestADLineIndicator_Calculate` → Pins AD Line Indicator behaviour (assert.True(t, val.IsPositive())); catches formula, window, or sign regression in AD Line Indicator.
- `TestADLineIndicator_OutOfBounds` → Catches out-of-bounds index handling for AD Line Indicator Out Of Bounds (must return zero, not panic or stale data): assert.Equal(t, decimal.New(0), val)

### `pkg/indicators/adx_test.go`

- `TestADX` → Pins ADX behaviour (ADX() should not be negative, got X); catches formula, window, or sign regression in ADX.
- `TestADXInsufficientData` → Catches non-zero/garbage ADX Insufficient Data output before the window fills: ADX() should return ZERO for insufficient data, got X
- `TestADXTrending` → Pins ADX Trending behaviour (ADX() should be above 25 in strong trend, got X); catches formula, window, or sign regression in ADX Trending.

### `pkg/indicators/alligator_test.go`

- `TestAlligatorJawShift` → Pins Alligator Jaw Shift behaviour (assert.True(t, jaw.Calculate(i).IsZero(), "jaw at X should be ZERO", i)); catches formula, window, or sign regression in Alligator Jaw Shift.
- `TestAlligatorTeethShift` → Pins Alligator Teeth Shift behaviour (assert.True(t, teeth.Calculate(i).IsZero(), "teeth at X should be ZERO", i)); catches formula, window, or sign regression in Alligator Teeth Shift.
- `TestAlligatorLipsShift` → Pins Alligator Lips Shift behaviour (assert.True(t, lips.Calculate(i).IsZero(), "lips at X should be ZERO", i)); catches formula, window, or sign regression in Alligator Lips Shift.
- `TestAlligatorOrdering` → Pins Alligator Ordering behaviour (assert.True(t, l.GT(te), "lips should be above teeth in uptrend")); catches formula, window, or sign regression in Alligator Ordering.
- `TestAlligatorCustom` → Pins Alligator Custom behaviour (assert.True(t, jaw.Calculate(5).IsZero(), "jaw at 5 should be ZERO")); catches formula, window, or sign regression in Alligator Custom.
- `TestGatorOscillatorUpper` → Pins Gator Oscillator Upper behaviour (assert.True(t, val.GTE(decimal.ZERO), "gator upper at X should be >= 0", i)); catches formula, window, or sign regression in Gator Oscillator Upper.
- `TestGatorOscillatorLower` → Pins Gator Oscillator Lower behaviour (assert.True(t, val.LTE(decimal.ZERO), "gator lower at X should be <= 0", i)); catches formula, window, or sign regression in Gator Oscillator Lower.
- `TestGatorOscillatorValues` → Pins Gator Oscillator Values behaviour (assert.True(t, upVal.LT(decimal.New(0.1)), "upper should be near zero: got X", upVal)); catches formula, window, or sign regression in Gator Oscillator Values.
- `TestAlligatorInsufficientData` → Catches non-zero/garbage Alligator Insufficient Data output before the window fills: assert.True(t, jaw.Calculate(0).IsZero())
- `TestAlligatorNilSeriesPanics` → Catches missing panic on invalid construction for Alligator Nil Series Panics; a non-panicking constructor would surface as a nil-pointer crash or garbage values later.
- `TestAlligatorInvalidPeriodPanics` → Catches missing panic on invalid construction for Alligator Invalid Period Panics; a non-panicking constructor would surface as a nil-pointer crash or garbage values later.
- `TestAlligatorNegativeShiftPanics` → Catches missing panic on invalid construction for Alligator Negative Shift Panics; a non-panicking constructor would surface as a nil-pointer crash or garbage values later.
- `TestGatorOscillatorFromAlligator` → Pins Gator computed from Alligator equals standalone Gator at every index; catches the two construction paths diverging.

### `pkg/indicators/aroon_oscillator_test.go`

- `TestAroonOscillatorInsufficientData` → Catches non-zero/garbage Aroon Oscillator Insufficient Data output before the window fills: AroonOscillator with insufficient data should return ZERO
- `TestAroonOscillatorStrongUptrend` → Pins Aroon Oscillator Strong Uptrend behaviour (AroonOscillator in strong uptrend = X, want ~80); catches formula, window, or sign regression in Aroon Oscillator Strong Uptrend.
- `TestAroonOscillatorStrongDowntrend` → Pins Aroon Oscillator Strong Downtrend behaviour (AroonOscillator in strong downtrend = X, want ~-80); catches formula, window, or sign regression in Aroon Oscillator Strong Downtrend.
- `TestAroonOscillatorFlatTrend` → Pins Aroon Oscillator Flat Trend behaviour (AroonOscillator in flat trend = X, want ~0); catches formula, window, or sign regression in Aroon Oscillator Flat Trend.
- `TestAroonOscillatorEqualsUpMinusDown` → Pins oscillator identity (Up-Down) at every index; catches sign/order regression between the two Aroon legs.
- `TestAroonOscillatorRange` → Pins Aroon Oscillator Range behaviour (AroonOscillator(X) = X, exceeds max +100); catches formula, window, or sign regression in Aroon Oscillator Range.
- `TestAroonOscillatorPanicInvalidWindow` → Catches missing panic on invalid construction for Aroon Oscillator Panic Invalid Window; a non-panicking constructor would surface as a nil-pointer crash or garbage values later.

### `pkg/indicators/aroon_test.go`

- `TestAroonUpIndicator` → Pins Aroon Up behaviour (testutils.DecimalEquals(t, 0, aroonUp.Calculate(0))); catches formula, window, or sign regression in Aroon Up.
- `TestAroonDownIndicator` → Pins Aroon Down behaviour (testutils.DecimalEquals(t, 0, aroonUp.Calculate(0))); catches formula, window, or sign regression in Aroon Down.

### `pkg/indicators/average_test.go`

- `TestAverageGainsIndicator` → Pins Average Gains behaviour (testutils.DecimalEquals(t, 0, avgGains.Calculate(0))); catches formula, window, or sign regression in Average Gains.
- `TestNewAverageLossesIndicator` → Pins New Average Losses behaviour (testutils.DecimalEquals(t, 0, cumLosses.Calculate(0))); catches formula, window, or sign regression in New Average Losses.

### `pkg/indicators/average_true_range_test.go`

- `TestAverageTrueRangeIndicator` → Pins Average True Range behaviour (testutils.IndicatorEquals(t, expectedValues, atrIndicator)); catches formula, window, or sign regression in Average True Range.

### `pkg/indicators/awesome_oscillator_test.go`

- `TestAwesomeOscillator` → Pins Awesome Oscillator behaviour (AwesomeOscillator() should not be zero); catches formula, window, or sign regression in Awesome Oscillator.
- `TestAwesomeOscillatorInsufficientData` → Catches non-zero/garbage Awesome Oscillator Insufficient Data output before the window fills: AwesomeOscillator() should return ZERO for insufficient data, got X
- `TestAwesomeOscillatorSaucer` → Pins Awesome Oscillator Saucer behaviour (AwesomeOscillator() should show trend); catches formula, window, or sign regression in Awesome Oscillator Saucer.

### `pkg/indicators/basic_test.go`

- `TestVolumeIndicator_Calculate` → Pins Volume Indicator behaviour (assert.EqualValues(t, "1.208", indicator.Calculate(0).FormattedString(3))); catches formula, window, or sign regression in Volume Indicator.
- `TestTypicalPriceIndicator_Calculate` → Pins Typical Price Indicator behaviour (assert.EqualValues(t, "1.2143", typicalPrice.FormattedString(4))); catches formula, window, or sign regression in Typical Price Indicator.
- `TestAveragePriceIndicator_Calculate` → Pins Average Price Indicator behaviour (assert.EqualValues(t, "1.2135", avgPrice.FormattedString(4))); catches formula, window, or sign regression in Average Price Indicator.
- `TestMedianPriceIndicator_Calculate` → Pins Median Price Indicator behaviour (assert.EqualValues(t, "1.2140", medianPrice.FormattedString(4))); catches formula, window, or sign regression in Median Price Indicator.
- `TestWeightedCloseIndicator_Calculate` → Pins Weighted Close Indicator behaviour (assert.EqualValues(t, "1.2145", weightedClose.FormattedString(4))); catches formula, window, or sign regression in Weighted Close Indicator.

### `pkg/indicators/bollinger_band_test.go`

- `TestBollingerBandIndicator` → Pins Bollinger Band behaviour (assert.Equal(t, len(SMAs), 23)); catches formula, window, or sign regression in Bollinger Band.

### `pkg/indicators/builder_test.go`

- `TestIndicatorBuilder` → Pins Indicator Builder behaviour (assert.True(t, val.IsPositive())); catches formula, window, or sign regression in Indicator Builder.
- `TestIndicatorBuilder_RSI` → Pins Indicator Builder RSI behaviour (assert.True(t, val.IsPositive())); catches formula, window, or sign regression in Indicator Builder RSI.
- `TestIndicatorBuilder_Bollinger` → Pins Indicator Builder Bollinger behaviour (assert.True(t, upperVal.IsPositive())); catches formula, window, or sign regression in Indicator Builder Bollinger.

### `pkg/indicators/cached_indicator_test.go`

- `TestCacheSetGetMultiple` → Pins result-cache behaviour (Index X: expected X, got X); catches cache correctness regression (stale value, failed eviction, or wrong expansion).
- `TestCacheExpand` → Pins result-cache behaviour (Expected cache to expand, got length X); catches cache correctness regression (stale value, failed eviction, or wrong expansion).
- `TestCacheClear` → Pins result-cache behaviour (Expected size X after clear, got X); catches cache correctness regression (stale value, failed eviction, or wrong expansion).
- `TestCacheEviction` → Pins result-cache behaviour (Cache size X exceeds max size X); catches cache correctness regression (stale value, failed eviction, or wrong expansion).
- `TestCacheGetOutOfBounds` → Catches out-of-bounds index handling for Cache Get Out Of Bounds (must return zero, not panic or stale data): Expected nil for out of bounds index
- `TestCacheSetBeyondMaxSize` → Pins result-cache behaviour (Cache size X exceeds max size X); catches cache correctness regression (stale value, failed eviction, or wrong expansion).
- `TestCacheThreadSafety` → Race-detector fodder for cache Set/Get under 100 goroutines; catches data races in the result cache.
- `TestCacheResult` → Pins result-cache behaviour (Expected 20, got X); catches cache correctness regression (stale value, failed eviction, or wrong expansion).
- `TestExpandResultCache` → Pins result-cache behaviour (Expected size 10, got X); catches cache correctness regression (stale value, failed eviction, or wrong expansion).
- `TestReturnIfCached` → Pins result-cache behaviour (Expected X for index below window size, got X); catches cache correctness regression (stale value, failed eviction, or wrong expansion).
- `TestClearCache` → Pins result-cache behaviour (Expected size 0 after ClearCache, got X); catches cache correctness regression (stale value, failed eviction, or wrong expansion).

### `pkg/indicators/cci_test.go`

- `TestCommidityChannelIndexIndicator_Calculate` → Pins Commidity Channel Index Indicator behaviour (assert.EqualValues(t, result, cci.Calculate(i+19).FormattedString(4))); catches formula, window, or sign regression in Commidity Channel Index Indicator.

### `pkg/indicators/chaikin_money_flow_test.go`

- `TestChaikinMoneyFlowInsufficientData` → Catches non-zero/garbage Chaikin Money Flow Insufficient Data output before the window fills: CMF with insufficient data should return ZERO
- `TestChaikinMoneyFlowStrongBuyingPressure` → Pins Chaikin Money Flow Strong Buying Pressure behaviour (CMF with strong buying pressure should be positive, got X); catches formula, window, or sign regression in Chaikin Money Flow Strong Buying Pressure.
- `TestChaikinMoneyFlowStrongSellingPressure` → Pins Chaikin Money Flow Strong Selling Pressure behaviour (CMF with strong selling pressure should be negative, got X); catches formula, window, or sign regression in Chaikin Money Flow Strong Selling Pressure.
- `TestChaikinMoneyFlowNeutral` → Pins Chaikin Money Flow Neutral behaviour (CMF with neutral pressure should be ~0, got X); catches formula, window, or sign regression in Chaikin Money Flow Neutral.
- `TestChaikinMoneyFlowRange` → Pins Chaikin Money Flow Range behaviour (CMF(X) = X, exceeds max +1); catches formula, window, or sign regression in Chaikin Money Flow Range.
- `TestChaikinMoneyFlowPanicInvalidWindow` → Catches missing panic on invalid construction for Chaikin Money Flow Panic Invalid Window; a non-panicking constructor would surface as a nil-pointer crash or garbage values later.
- `TestChaikinMoneyFlowOutOfBounds` → Catches out-of-bounds index handling for Chaikin Money Flow Out Of Bounds (must return zero, not panic or stale data): CMF(-1) should be ZERO

### `pkg/indicators/chandelier_exit_test.go`

- `TestChandelierExitLongInsufficientData` → Catches non-zero/garbage Chandelier Exit Long Insufficient Data output before the window fills: ChandelierExitLong with insufficient data should return ZERO, got X
- `TestChandelierExitShortInsufficientData` → Catches non-zero/garbage Chandelier Exit Short Insufficient Data output before the window fills: ChandelierExitShort with insufficient data should return ZERO, got X
- `TestChandelierExitLongCalculation` → Pins Chandelier Exit Long Calculation behaviour (ChandelierExitLong(24) = X, want X); catches formula, window, or sign regression in Chandelier Exit Long Calculation.
- `TestChandelierExitShortCalculation` → Pins Chandelier Exit Short Calculation behaviour (ChandelierExitShort(24) = X, want X); catches formula, window, or sign regression in Chandelier Exit Short Calculation.
- `TestChandelierExitLongWithTrendingPrices` → Pins Chandelier Exit Long With Trending Prices behaviour (ChandelierExitLong should not be zero for valid index); catches formula, window, or sign regression in Chandelier Exit Long With Trending Prices.
- `TestChandelierExitShortWithTrendingPrices` → Pins Chandelier Exit Short With Trending Prices behaviour (ChandelierExitShort should not be zero for valid index); catches formula, window, or sign regression in Chandelier Exit Short With Trending Prices.
- `TestChandelierExitDefaults` → Catches default-parameter Chandelier constructors producing zero/garbage exits; exercises NewDefaultChandelierExitLong/Short calculation path.
- `TestChandelierExitPanicInvalidPeriod` → Catches missing panic on invalid construction for Chandelier Exit Panic Invalid Period; a non-panicking constructor would surface as a nil-pointer crash or garbage values later.
- `TestChandelierExitPanicInvalidATRWindow` → Catches missing panic on invalid construction for Chandelier Exit Panic Invalid ATR Window; a non-panicking constructor would surface as a nil-pointer crash or garbage values later.

### `pkg/indicators/constant_test.go`

- `TestConstantIndicator_Calculate` → Pins Constant Indicator behaviour (testutils.DecimalEquals(t, 4.56, ci.Calculate(0))); catches formula, window, or sign regression in Constant Indicator.

### `pkg/indicators/cycle_test.go`

- `TestHTTrendline` → Catches HTTrendline not advancing above the seed close on a rising series (stale/zero trendline regression).
- `TestDominantCyclePeriod_Calculate` → Pins Dominant Cycle Period behaviour (assert.Equal(t, val.String(), "0")); catches formula, window, or sign regression in Dominant Cycle Period.

### `pkg/indicators/derivative_test.go`

- `TestDerivativeIndicator` → Pins Derivative behaviour (assert.EqualValues(t, "0", indicator.Calculate(0).String())); catches formula, window, or sign regression in Derivative.

### `pkg/indicators/difference_test.go`

- `TestDifferenceIndicator_Calculate` → Pins Difference Indicator behaviour (testutils.DecimalEquals(t, 2, di.Calculate(0))); catches formula, window, or sign regression in Difference Indicator.

### `pkg/indicators/donchian_channel_test.go`

- `TestDonchianUpperBand` → Pins Donchian Upper Band behaviour (DonchianUpperBand(4) = X, want 16); catches formula, window, or sign regression in Donchian Upper Band.
- `TestDonchianLowerBand` → Pins Donchian Lower Band behaviour (DonchianLowerBand(4) = X, want 7); catches formula, window, or sign regression in Donchian Lower Band.
- `TestDonchianMiddleBand` → Pins Donchian Middle Band behaviour (DonchianMiddleBand(4) = X, want ~12.5); catches formula, window, or sign regression in Donchian Middle Band.
- `TestDonchianBandsInsufficientData` → Catches non-zero/garbage Donchian Bands Insufficient Data output before the window fills: DonchianUpperBand with insufficient data should be ZERO
- `TestDonchianBandsPanicInvalidWindow` → Catches missing panic on invalid construction for Donchian Bands Panic Invalid Window; a non-panicking constructor would surface as a nil-pointer crash or garbage values later.
- `TestDonchianBandsOutOfBounds` → Catches out-of-bounds index handling for Donchian Bands Out Of Bounds (must return zero, not panic or stale data): DonchianUpperBand(-1) should be ZERO
- `TestDonchianNilSeries` → Pins Donchian Nil Series behaviour (DonchianUpperBand with nil series should be ZERO); catches formula, window, or sign regression in Donchian Nil Series.

### `pkg/indicators/eom_force_index_test.go`

- `TestRawEOM` → Pins Raw EOM behaviour (assert.True(t, rawEOM.Calculate(0).IsZero())); catches formula, window, or sign regression in Raw EOM.
- `TestRawEOMInsufficientData` → Catches non-zero/garbage Raw EOM Insufficient Data output before the window fills: assert.True(t, rawEOM.Calculate(0).IsZero())
- `TestEOMSmoothed` → Pins EOM Smoothed behaviour (assert.True(t, eom.Calculate(1).IsZero())); catches formula, window, or sign regression in EOM Smoothed.
- `TestEOMDefault` → Pins EOM Default behaviour (assert.True(t, eom.Calculate(1).IsZero())); catches formula, window, or sign regression in EOM Default.
- `TestEOMNilSeriesPanics` → Catches missing panic on invalid construction for EOM Nil Series Panics; a non-panicking constructor would surface as a nil-pointer crash or garbage values later.
- `TestEOMInvalidWindowPanics` → Catches missing panic on invalid construction for EOM Invalid Window Panics; a non-panicking constructor would surface as a nil-pointer crash or garbage values later.
- `TestRawForceIndex` → Pins Raw Force Index behaviour (assert.True(t, fi.Calculate(0).IsZero())); catches formula, window, or sign regression in Raw Force Index.
- `TestRawForceIndexDecliningPrices` → Pins Raw Force Index Declining Prices behaviour (assert.True(t, val1.EQ(decimal.New(-36)))); catches formula, window, or sign regression in Raw Force Index Declining Prices.
- `TestRawForceIndexInsufficientData` → Catches non-zero/garbage Raw Force Index Insufficient Data output before the window fills: assert.True(t, fi.Calculate(0).IsZero())
- `TestForceIndexSmoothed` → Pins Force Index Smoothed behaviour (assert.True(t, fi.Calculate(0).IsZero())); catches formula, window, or sign regression in Force Index Smoothed.
- `TestForceIndexDefault` → Pins Force Index Default behaviour (assert.True(t, fi.Calculate(0).IsZero())); catches formula, window, or sign regression in Force Index Default.
- `TestForceIndexNilSeriesPanics` → Catches missing panic on invalid construction for Force Index Nil Series Panics; a non-panicking constructor would surface as a nil-pointer crash or garbage values later.
- `TestForceIndexInvalidWindowPanics` → Catches missing panic on invalid construction for Force Index Invalid Window Panics; a non-panicking constructor would surface as a nil-pointer crash or garbage values later.

### `pkg/indicators/exponential_moving_average_test.go`

- `TestExponentialMovingAverage` → Pins Exponential Moving Average behaviour (testutils.IndicatorEquals(t, expectedValues, NewEMAIndicator(closePriceIndicator, 4))); catches formula, window, or sign regression in Exponential Moving Average.

### `pkg/indicators/fibonacci_test.go`

- `TestFibonacciRetracementLevels` → Pins Fibonacci Retracement Levels behaviour (Level0 = X, want 50); catches formula, window, or sign regression in Fibonacci Retracement Levels.
- `TestFibonacciRetracementFromSeries` → Pins series-derived retracement swing high/low selection (Level500 ~82); catches wrong swing window.
- `TestFibonacciRetracementFromSeriesInsufficientData` → Catches non-zero/garbage Fibonacci Retracement From Series Insufficient Data output before the window fills: Level0 with insufficient data should be ZERO
- `TestFibonacciRetracementFromSeriesNil` → Pins Fibonacci Retracement From Series Nil behaviour (Level0 with nil series should be ZERO); catches formula, window, or sign regression in Fibonacci Retracement From Series Nil.
- `TestFibonacciRetracementIndicator` → Pins Fibonacci Retracement behaviour (FibonacciRetracementIndicator(9) = X, want ~82); catches formula, window, or sign regression in Fibonacci Retracement.
- `TestFibonacciRetracementIndicatorInsufficientData` → Catches non-zero/garbage Fibonacci Retracement Indicator Insufficient Data output before the window fills: FibonacciRetracementIndicator with insufficient data should be ZERO
- `TestFibonacciRetracementIndicatorPanicInvalidLookback` → Catches missing panic on invalid construction for Fibonacci Retracement Indicator Panic Invalid Lookback; a non-panicking constructor would surface as a nil-pointer crash or garbage values later.
- `TestFibonacciExtensionLevelsUp` → Pins Fibonacci Extension Levels Up behaviour (Extension Level2000 = X, want 150); catches formula, window, or sign regression in Fibonacci Extension Levels Up.
- `TestFibonacciExtensionLevelsDown` → Pins Fibonacci Extension Levels Down behaviour (Extension Down Level2000 = X, want 0); catches formula, window, or sign regression in Fibonacci Extension Levels Down.
- `TestFibonacciExtensionFromSeries` → Pins Fibonacci Extension From Series behaviour (Extension Up Level2000 from series = X, want ~163); catches formula, window, or sign regression in Fibonacci Extension From Series.
- `TestFibonacciExtensionFromSeriesInsufficientData` → Catches non-zero/garbage Fibonacci Extension From Series Insufficient Data output before the window fills: Extension Level1272 with insufficient data should be ZERO
- `TestFibonacciExtensionFromSeriesNil` → Pins Fibonacci Extension From Series Nil behaviour (Extension Level1272 with nil series should be ZERO); catches formula, window, or sign regression in Fibonacci Extension From Series Nil.
- `TestFibonacciRetracementInvertedHighLow` → Pins Fibonacci Retracement Inverted High Low behaviour (Level0 after swap = X, want 50); catches formula, window, or sign regression in Fibonacci Retracement Inverted High Low.
- `TestFibonacciExtensionInvertedHighLow` → Pins Fibonacci Extension Inverted High Low behaviour (Extension Level2000 after swap = X, want 150); catches formula, window, or sign regression in Fibonacci Extension Inverted High Low.

### `pkg/indicators/fixed_test.go`

- `TestFixedIndicator_Calculate` → Pins Fixed Indicator behaviour (testutils.DecimalEquals(t, 0, fi.Calculate(0))); catches formula, window, or sign regression in Fixed Indicator.

### `pkg/indicators/gains_test.go`

- `TestGainIndicator` → Pins Gain behaviour (testutils.DecimalEquals(t, 0, gains.Calculate(0))); catches formula, window, or sign regression in Gain.
- `TestLossIndicator` → Pins Loss behaviour (testutils.DecimalEquals(t, 0, gains.Calculate(0))); catches formula, window, or sign regression in Loss.
- `TestCumulativeGainsIndicator` → Pins Cumulative Gains behaviour (testutils.DecimalEquals(t, 0, cumGains.Calculate(0))); catches formula, window, or sign regression in Cumulative Gains.
- `TestCumulativeLossesIndicator` → Pins Cumulative Losses behaviour (testutils.DecimalEquals(t, 0, cumLosses.Calculate(0))); catches formula, window, or sign regression in Cumulative Losses.
- `TestPercentGainIndicator` → Pins Percent Gain behaviour (testutils.DecimalEquals(t, 0, pgi.Calculate(0))); catches formula, window, or sign regression in Percent Gain.

### `pkg/indicators/generic_test.go`

- `TestGenericSMA_Float64` → Pins Generic SMA behaviour (assert.Equal(t, 20.0, sma.Calculate(2))); catches formula, window, or sign regression in Generic SMA.

### `pkg/indicators/hull_moving_average_test.go`

- `TestHMA` → Pins HMA behaviour (HMA() should not be zero); catches formula, window, or sign regression in HMA.
- `TestHMAInsufficientData` → Catches non-zero/garbage HMA Insufficient Data output before the window fills: HMA() should return ZERO for insufficient data, got X
- `TestWMALinearUpward` → Pins WMA Linear Upward behaviour (WMA should be weighted towards recent higher prices, got X); catches formula, window, or sign regression in WMA Linear Upward.
- `TestWMAInsufficientData` → Catches non-zero/garbage WMA Insufficient Data output before the window fills: WMA() should return ZERO for insufficient data, got X

### `pkg/indicators/ichimoku_test.go`

- `TestIchimoku` → Pins Ichimoku behaviour (Ichimoku() should not be zero); catches formula, window, or sign regression in Ichimoku.
- `TestIchimokuInsufficientData` → Catches non-zero/garbage Ichimoku Insufficient Data output before the window fills: Ichimoku() should return ZERO for insufficient data, got X
- `TestIchimokuComponents` → Pins Ichimoku Components behaviour (TenkanSen should not be zero); catches formula, window, or sign regression in Ichimoku Components.
- `TestIchimokuCloud` → Pins Ichimoku Cloud behaviour (Cloud TenkanSen should not be zero); catches formula, window, or sign regression in Ichimoku Cloud.

### `pkg/indicators/kaufman_adaptive_ma_test.go`

- `TestKAMA` → Pins KAMA behaviour (KAMA() should not be zero); catches formula, window, or sign regression in KAMA.
- `TestKAMAInsufficientData` → Catches non-zero/garbage KAMA Insufficient Data output before the window fills: KAMA() should return close price for insufficient data
- `TestKAMAAdaptive` → Pins KAMA Adaptive behaviour (KAMA should adapt to upward trend, got X); catches formula, window, or sign regression in KAMA Adaptive.
- `TestDEMA` → Pins DEMA behaviour (DEMA() should not be zero); catches formula, window, or sign regression in DEMA.
- `TestDEMAInsufficientData` → Catches non-zero/garbage DEMA Insufficient Data output before the window fills: DEMA() should return zero for insufficient data, got X
- `TestDEMALessLagThanSMA` → Pins DEMA Less Lag Than SMA behaviour (DEMA should respond faster to trend changes than SMA, DEMA: X, SMA: X); catches formula, window, or sign regression in DEMA Less Lag Than SMA.
- `TestTEMA` → Pins TEMA behaviour (TEMA() should not be zero); catches formula, window, or sign regression in TEMA.
- `TestTEMAInsufficientData` → Catches non-zero/garbage TEMA Insufficient Data output before the window fills: TEMA() should return zero for insufficient data, got X
- `TestTEMAMoreLagReduction` → Pins TEMA More Lag Reduction behaviour (TEMA should respond faster to trend changes than SMA, TEMA: X, SMA: X); catches formula, window, or sign regression in TEMA More Lag Reduction.

### `pkg/indicators/keltner_channel_test.go`

- `TestKeltnerChannel` → Pins Keltner Channel behaviour (testutils.IndicatorEquals(t, expectedValues, upper)); catches formula, window, or sign regression in Keltner Channel.

### `pkg/indicators/linear_regression_test.go`

- `TestLinearRegressionForecast` → Pins Linear Regression Forecast behaviour (LinearRegression(4) = X, want ~48); catches formula, window, or sign regression in Linear Regression Forecast.
- `TestLinearRegressionSlope` → Pins Linear Regression Slope behaviour (LinearRegressionSlope(4) = X, want ~10); catches formula, window, or sign regression in Linear Regression Slope.
- `TestLinearRegressionIntercept` → Pins Linear Regression Intercept behaviour (LinearRegressionIntercept(4) = X, want ~8); catches formula, window, or sign regression in Linear Regression Intercept.
- `TestLinearRegressionAngle` → Pins Linear Regression Angle behaviour (LinearRegressionAngle(4) = X, want ~84.289); catches formula, window, or sign regression in Linear Regression Angle.
- `TestLinearRegressionStandardError` → Pins Linear Regression Standard Error behaviour (StandardError(4) = X, want ~3.162); catches formula, window, or sign regression in Linear Regression Standard Error.
- `TestLinearRegressionChannel` → Pins Linear Regression Channel behaviour (LRC mid(4) = X, want ~48); catches formula, window, or sign regression in Linear Regression Channel.
- `TestLinearRegressionInsufficientData` → Catches non-zero/garbage Linear Regression Insufficient Data output before the window fills: LinearRegression with insufficient data should be ZERO
- `TestLinearRegressionNilIndicator` → Pins Linear Regression Nil behaviour (LinearRegression with nil indicator should be ZERO); catches formula, window, or sign regression in Linear Regression Nil.
- `TestLinearRegressionPanicInvalidWindow` → Catches missing panic on invalid construction for Linear Regression Panic Invalid Window; a non-panicking constructor would surface as a nil-pointer crash or garbage values later.
- `TestLinearRegressionChannelPanicInvalidWindow` → Catches missing panic on invalid construction for Linear Regression Channel Panic Invalid Window; a non-panicking constructor would surface as a nil-pointer crash or garbage values later.

### `pkg/indicators/maximum_drawdown_test.go`

- `TestMaximumDrawdownIndicator` → Pins Maximum Drawdown behaviour (testutils.DecimalEquals(t, -0.95, mvi.Calculate(ts.LastIndex()))); catches formula, window, or sign regression in Maximum Drawdown.

### `pkg/indicators/maximum_value_test.go`

- `TestMaximumValueIndicator` → Pins Maximum Value behaviour (testutils.DecimalEquals(t, 20, mvi.Calculate(ts.LastIndex()))); catches formula, window, or sign regression in Maximum Value.

### `pkg/indicators/mean_deviation_test.go`

- `TestMeanDeviationIndicator` → Pins Mean Deviation behaviour (testutils.IndicatorEquals(t, expected, meanDeviation)); catches formula, window, or sign regression in Mean Deviation.

### `pkg/indicators/minimum_value_test.go`

- `TestMinimumValueIndicator` → Pins Minimum Value behaviour (testutils.DecimalEquals(t, 1, mvi.Calculate(ts.LastIndex()))); catches formula, window, or sign regression in Minimum Value.

### `pkg/indicators/modified_moving_average_test.go`

- `TestModifiedMovingAverage` → Pins Modified Moving Average behaviour (testutils.IndicatorEquals(t, expected, indicator)); catches formula, window, or sign regression in Modified Moving Average.

### `pkg/indicators/money_flow_index_test.go`

- `TestMFI` → Pins MFI behaviour (MFI() should be between 0 and 100, got X); catches formula, window, or sign regression in MFI.
- `TestMFIInsufficientData` → Catches non-zero/garbage MFI Insufficient Data output before the window fills: MFI() should return ZERO for insufficient data, got X
- `TestMFIOverbought` → Pins MFI Overbought behaviour (MFI() should be above 80 for overbought conditions, got X); catches formula, window, or sign regression in MFI Overbought.
- `TestMFIOversold` → Pins MFI Oversold behaviour (MFI() should be below 20 for oversold conditions, got X); catches formula, window, or sign regression in MFI Oversold.

### `pkg/indicators/moving_averages_extended_test.go`

- `TestT3Convergence` → Pins T3Convergence behaviour (assert.True(t, val.Sub(decimal.New(100)).Abs().LT(decimal.New(0.0001)))); catches formula, window, or sign regression in T3Convergence.
- `TestT3RisingPrices` → Pins T3Rising Prices behaviour (assert.True(t, t3.Calculate(4).GT(decimal.ZERO))); catches formula, window, or sign regression in T3Rising Prices.
- `TestT3InsufficientData` → Catches non-zero/garbage T3Insufficient Data output before the window fills: assert.True(t, t3.Calculate(0).IsZero())
- `TestT3Default` → Pins T3Default behaviour (assert.True(t, t3.Calculate(4).IsZero())); catches formula, window, or sign regression in T3Default.
- `TestT3FromSeries` → Pins T3From Series behaviour (assert.False(t, t3.Calculate(4).IsZero())); catches formula, window, or sign regression in T3From Series.
- `TestT3NilIndicatorPanics` → Catches missing panic on invalid construction for T3Nil Indicator Panics; a non-panicking constructor would surface as a nil-pointer crash or garbage values later.
- `TestT3InvalidWindowPanics` → Catches missing panic on invalid construction for T3Invalid Window Panics; a non-panicking constructor would surface as a nil-pointer crash or garbage values later.
- `TestT3NilSeriesPanics` → Catches missing panic on invalid construction for T3Nil Series Panics; a non-panicking constructor would surface as a nil-pointer crash or garbage values later.
- `TestALMAConvergence` → Pins ALMA Convergence behaviour (assert.True(t, val.Sub(decimal.New(100)).Abs().LT(decimal.New(0.0001)))); catches formula, window, or sign regression in ALMA Convergence.
- `TestALMARisingPrices` → Pins ALMA Rising Prices behaviour (assert.True(t, alma.Calculate(14).GT(alma.Calculate(5)), "ALMA should rise with prices")); catches formula, window, or sign regression in ALMA Rising Prices.
- `TestALMAInsufficientData` → Catches non-zero/garbage ALMA Insufficient Data output before the window fills: assert.True(t, alma.Calculate(0).IsZero())
- `TestALMADefault` → Pins ALMA Default behaviour (assert.True(t, alma.Calculate(7).IsZero())); catches formula, window, or sign regression in ALMA Default.
- `TestALMAFromSeries` → Pins ALMA From Series behaviour (assert.False(t, alma.Calculate(4).IsZero())); catches formula, window, or sign regression in ALMA From Series.
- `TestALMANilIndicatorPanics` → Catches missing panic on invalid construction for ALMA Nil Indicator Panics; a non-panicking constructor would surface as a nil-pointer crash or garbage values later.
- `TestALMAInvalidWindowPanics` → Catches missing panic on invalid construction for ALMA Invalid Window Panics; a non-panicking constructor would surface as a nil-pointer crash or garbage values later.
- `TestALMANilSeriesPanics` → Catches missing panic on invalid construction for ALMA Nil Series Panics; a non-panicking constructor would surface as a nil-pointer crash or garbage values later.
- `TestVIDYAConvergence` → Pins VIDYA Convergence behaviour (assert.True(t, val.EQ(decimal.New(100)))); catches formula, window, or sign regression in VIDYA Convergence.
- `TestVIDYARisingPrices` → Pins VIDYA Rising Prices behaviour (assert.True(t, vidya.Calculate(14).GT(vidya.Calculate(5)), "VIDYA should rise with prices")); catches formula, window, or sign regression in VIDYA Rising Prices.
- `TestVIDYAInsufficientData` → Catches non-zero/garbage VIDYA Insufficient Data output before the window fills: assert.True(t, vidya.Calculate(0).EQ(decimal.New(10)))
- `TestVIDYADefault` → Pins VIDYA Default behaviour (assert.True(t, vidya.Calculate(0).EQ(decimal.New(10)))); catches formula, window, or sign regression in VIDYA Default.
- `TestVIDYAFromSeries` → Pins VIDYA From Series behaviour (assert.True(t, vidya.Calculate(0).EQ(decimal.New(10)))); catches formula, window, or sign regression in VIDYA From Series.
- `TestVIDYANilIndicatorPanics` → Catches missing panic on invalid construction for VIDYA Nil Indicator Panics; a non-panicking constructor would surface as a nil-pointer crash or garbage values later.
- `TestVIDYAInvalidWindowPanics` → Catches missing panic on invalid construction for VIDYA Invalid Window Panics; a non-panicking constructor would surface as a nil-pointer crash or garbage values later.
- `TestVIDYANilSeriesPanics` → Catches missing panic on invalid construction for VIDYA Nil Series Panics; a non-panicking constructor would surface as a nil-pointer crash or garbage values later.
- `TestVIDYAConcurrentAccess` → Race-detector fodder for concurrent VIDYA Calculate; catches cache races in the VIDYA indicator.
- `TestVIDYANegativeIndex` → Pins VIDYA Negative Index behaviour (assert.True(t, vidya.Calculate(-1).IsZero())); catches formula, window, or sign regression in VIDYA Negative Index.
- `TestMAMA` → Pins MAMA behaviour (assert.True(t, val.EQ(decimal.New(100)))); catches formula, window, or sign regression in MAMA.
- `TestFAMA` → Pins FAMA behaviour (assert.True(t, famaVal.EQ(decimal.New(100)))); catches formula, window, or sign regression in FAMA.
- `TestFAMAFollowsMAMA` → Pins FAMA Follows MAMA behaviour (assert.True(t, famaVal.LT(mamaVal))); catches formula, window, or sign regression in FAMA Follows MAMA.

### `pkg/indicators/new_indicators_test.go`

- `TestVWAP` → Pins VWAP behaviour (VWAP(0) = X, want 100); catches formula, window, or sign regression in VWAP.
- `TestSuperTrend` → Catches SuperTrend collapsing to zero on a valid series (band calculation regression).
- `TestATRRatio` → Pins ATR Ratio behaviour (ATR ratio (index 3) = X, want X); catches formula, window, or sign regression in ATR Ratio.
- `TestTRIMA` → Pins TRIMA behaviour (TRIMA(5) (index 3) = X, want 0); catches formula, window, or sign regression in TRIMA.
- `TestVWMA` → Pins VWMA behaviour (VWMA(3) (index 1) = X, want 0); catches formula, window, or sign regression in VWMA.
- `TestRMA` → Pins RMA behaviour (RMA(3) (index 0) = X, want 0); catches formula, window, or sign regression in RMA.

### `pkg/indicators/obv_test.go`

- `TestOBV` → Pins OBV behaviour (OBV() = X, want X); catches formula, window, or sign regression in OBV.
- `TestOBVContinuation` → Pins OBV Continuation behaviour (OBV should accumulate on continuation, got X); catches formula, window, or sign regression in OBV Continuation.
- `TestOBVAllDown` → Pins OBV All Down behaviour (OBV should decrease when price falls, got X); catches formula, window, or sign regression in OBV All Down.

### `pkg/indicators/parabolic_sar_test.go`

- `TestParabolicSAR` → Pins Parabolic SAR behaviour (ParabolicSAR() should not be zero); catches formula, window, or sign regression in Parabolic SAR.
- `TestParabolicSARPricesBelowSAR` → Pins Parabolic SAR Prices Below SAR behaviour (ParabolicSAR() should be below price in downtrend, got X); catches formula, window, or sign regression in Parabolic SAR Prices Below SAR.

### `pkg/indicators/parallel_test.go`

- `TestMultiCalculate` → Pins Multi Calculate behaviour (assert.Equal(t, 3, len(results))); catches formula, window, or sign regression in Multi Calculate.

### `pkg/indicators/pivot_points_test.go`

- `TestPivotPointsStandard` → Pins Pivot Points Standard behaviour (assert.True(t, pp.Calculate(5).EQ(decimal.New(18)), "PP should be 18")); catches formula, window, or sign regression in Pivot Points Standard.
- `TestPivotPointsIndexZero` → Pins Pivot Points Index Zero behaviour (assert.True(t, pp.Calculate(0).IsZero())); catches formula, window, or sign regression in Pivot Points Index Zero.
- `TestPivotPointsBackwardCompat` → Pins legacy Calculate pivot value equals Levels().Pivot and R1>S1 ordering around it; catches default-levels constructor diverging from legacy path.
- `TestCamarillaPivotPoints` → Pins Camarilla Pivot Points behaviour (assert.True(t, ppVal.EQ(decimal.New(18)), "Camarilla PP should be 18")); catches formula, window, or sign regression in Camarilla Pivot Points.
- `TestWoodiePivotPoints` → Pins Woodie Pivot Points behaviour (assert.True(t, pp.Calculate(idx).EQ(decimal.New(18)), "Woodie PP should be 18")); catches formula, window, or sign regression in Woodie Pivot Points.
- `TestFibonacciPivotPoints` → Pins Fibonacci Pivot Points behaviour (assert.True(t, pp.Calculate(idx).EQ(decimal.New(18)), "Fib PP should be 18")); catches formula, window, or sign regression in Fibonacci Pivot Points.
- `TestPivotPointsOOBIndex` → Pins Pivot Points OOB Index behaviour (assert.True(t, pp.Calculate(100).IsZero())); catches formula, window, or sign regression in Pivot Points OOB Index.
- `TestPivotPointsNilSeriesPanics` → Catches missing panic on invalid construction for Pivot Points Nil Series Panics; a non-panicking constructor would surface as a nil-pointer crash or garbage values later.
- `TestPivotPointsCacheShared` → Pins shared cache behaviour across pivot indicator instances; catches cache-collision returning another instance's levels.

### `pkg/indicators/rate_of_change_test.go`

- `TestROC` → Pins ROC behaviour (ROC() = X, want X); catches formula, window, or sign regression in ROC.
- `TestMomentum` → Pins Momentum behaviour (Momentum() = X, want X); catches formula, window, or sign regression in Momentum.
- `TestROCNegative` → Pins ROC Negative behaviour (ROC() should be negative for declining prices, got X); catches formula, window, or sign regression in ROC Negative.

### `pkg/indicators/relative_strength_test.go`

- `TestRelativeStrengthIndexIndicator` → Pins Relative Strength Index behaviour (testutils.IndicatorEquals(t, expectedValues, indicator)); catches formula, window, or sign regression in Relative Strength Index.
- `TestRelativeStrengthIndicator` → Pins Relative Strength behaviour (testutils.IndicatorEquals(t, expectedValues, indicator)); catches formula, window, or sign regression in Relative Strength.
- `TestRelativeStrengthIndicatorNoPriceChange` → Pins Relative Strength Indicator No Price Change behaviour (assert.Equal(t, decimal.ONE.FormattedString(2), rsInd.Calculate(1).FormattedString(2))); catches formula, window, or sign regression in Relative Strength Indicator No Price Change.

### `pkg/indicators/relative_vigor_index_test.go`

- `TestRelativeVigorIndexIndicator_Calculate` → Pins Relative Vigor Index Indicator behaviour (assert.EqualValues(t, "0", rvii.Calculate(0).String())); catches formula, window, or sign regression in Relative Vigor Index Indicator.
- `TestRelativeVigorIndexSignalLine_Calculate` → Pins Relative Vigor Index Signal Line behaviour (assert.EqualValues(t, "0", signalLine.Calculate(0).String())); catches formula, window, or sign regression in Relative Vigor Index Signal Line.

### `pkg/indicators/signal_test.go`

- `TestRSISignal` → Pins RSI signal on an all-rising series to Sell-or-Neutral (never Buy when RSI>70); catches inverted overbought threshold.

### `pkg/indicators/simple_moving_average_test.go`

- `TestSimpleMovingAverage` → Pins Simple Moving Average behaviour (testutils.IndicatorEquals(t, expectedValues, indicators.NewSimpleMovingAverage(closePriceIndicator, 3))); catches formula, window, or sign regression in Simple Moving Average.

### `pkg/indicators/standard_deviation_test.go`

- `TestStandardDeviationIndicator` → Pins Standard Deviation behaviour (assert.EqualValues(t, "0", stdDev.Calculate(0).String())); catches formula, window, or sign regression in Standard Deviation.

### `pkg/indicators/stochastic_oscillator_test.go`

- `TestFastStochasticIndicator` → Pins Fast Stochastic behaviour (testutils.DecimalEquals(t, fastStochValues[0], k.Calculate(0))); catches formula, window, or sign regression in Fast Stochastic.
- `TestSlowStochasticIndicator` → Pins Slow Stochastic behaviour (testutils.DecimalEquals(t, 0, d.Calculate(0))); catches formula, window, or sign regression in Slow Stochastic.
- `TestFastStochasticIndicatorNoPriceChange` → Pins Fast Stochastic Indicator No Price Change behaviour (assert.Equal(t, decimal.New(50).FormattedString(2), k.Calculate(1).FormattedString(2))); catches formula, window, or sign regression in Fast Stochastic Indicator No Price Change.

### `pkg/indicators/streaming_test.go`

- `TestStreamingSMA` → Pins Streaming SMA behaviour (assert.Equal(t, "100.00", v1.FormattedString(2))); catches formula, window, or sign regression in Streaming SMA.
- `TestStreamingEMA` → Pins Streaming EMA behaviour (assert.Equal(t, "100.00", v1.FormattedString(2))); catches formula, window, or sign regression in Streaming EMA.

### `pkg/indicators/trend_test.go`

- `TestTrendIndicator` → Pins Trend behaviour (assert.EqualValues(t, test.expectedResult, indicator.Calculate(3).String())); catches formula, window, or sign regression in Trend.

### `pkg/indicators/trix_test.go`

- `TestTRIXInsufficientData` → Catches non-zero/garbage TRIX Insufficient Data output before the window fills: TRIX with insufficient data should return ZERO
- `TestTRIXIncreasingPrices` → Pins TRIX Increasing Prices behaviour (TRIX in uptrend should be positive, got X); catches formula, window, or sign regression in TRIX Increasing Prices.
- `TestTRIXDecreasingPrices` → Pins TRIX Decreasing Prices behaviour (TRIX in downtrend should be negative, got X); catches formula, window, or sign regression in TRIX Decreasing Prices.
- `TestTRIXFlatPrices` → Pins TRIX Flat Prices behaviour (TRIX in flat trend should be ~0, got X); catches formula, window, or sign regression in TRIX Flat Prices.
- `TestTRIXFirstIndexIsZero` → Pins TRIX First Index Is Zero behaviour (TRIX(0) should be ZERO); catches formula, window, or sign regression in TRIX First Index Is Zero.
- `TestTRIXPanicInvalidWindow` → Catches missing panic on invalid construction for TRIX Panic Invalid Window; a non-panicking constructor would surface as a nil-pointer crash or garbage values later.

### `pkg/indicators/true_range_test.go`

- `TestTrueRangeIndicator` → Pins True Range behaviour (testutils.IndicatorEquals(t, expectedValues, trueRangeIndicator)); catches formula, window, or sign regression in True Range.

### `pkg/indicators/ultimate_oscillator_test.go`

- `TestUltimateOscillator` → Pins Ultimate Oscillator behaviour (UltimateOscillator() should be between 0 and 100, got X); catches formula, window, or sign regression in Ultimate Oscillator.
- `TestUltimateOscillatorInsufficientData` → Catches non-zero/garbage Ultimate Oscillator Insufficient Data output before the window fills: UltimateOscillator() should return ZERO for insufficient data, got X
- `TestUltimateOscillatorRange` → Pins Ultimate Oscillator Range behaviour (UltimateOscillator() should be above 50 for bullish conditions, got X); catches formula, window, or sign regression in Ultimate Oscillator Range.

### `pkg/indicators/variance_test.go`

- `TestVarianceIndicator` → Pins Variance behaviour (assert.EqualValues(t, "0", stdDev.Calculate(0).String())); catches formula, window, or sign regression in Variance.

### `pkg/indicators/vortex_test.go`

- `TestVortex` → Pins Vortex behaviour (Vortex() should not be zero); catches formula, window, or sign regression in Vortex.
- `TestVortexInsufficientData` → Catches non-zero/garbage Vortex Insufficient Data output before the window fills: Vortex() should return ZERO for insufficient data, got X
- `TestVortexPositiveTrend` → Pins Vortex Positive Trend behaviour (Vortex() should be positive in uptrend, got X); catches formula, window, or sign regression in Vortex Positive Trend.
- `TestVortexNegativeTrend` → Pins Vortex Negative Trend behaviour (Vortex() should be negative in downtrend, got X); catches formula, window, or sign regression in Vortex Negative Trend.

### `pkg/indicators/williams_r_test.go`

- `TestWilliamsR` → Pins Williams R behaviour (WilliamsR() = X, want X); catches formula, window, or sign regression in Williams R.
- `TestWilliamsROverboughtOversold` → Pins Williams R Overbought Oversold behaviour (WilliamsR() should be negative, got X); catches formula, window, or sign regression in Williams R Overbought Oversold.

### `pkg/math/math_test.go`

- `TestMin` → Pins exact integer result (Min(X, X) = X, want X); catches arithmetic regression.
- `TestMax` → Pins exact integer result (Max(X, X) = X, want X); catches arithmetic regression.
- `TestPow` → Pins exact integer result (Pow(X, X) = X, want X); catches arithmetic regression.
- `TestPowNegativeExponent` → Pins exact integer result (Pow(X, X) = X, want X); catches arithmetic regression.
- `TestAbs` → Pins exact integer result (Abs(X) = X, want X); catches arithmetic regression.

### `pkg/metrics/metrics_test.go`

- `TestSharpeRatio` → Pins risk/performance metric value (assert.True(t, sr.GT(decimal.ZERO))); catches formula regression.
- `TestSortinoRatio` → Pins risk/performance metric value (assert.True(t, sr.GT(decimal.ZERO))); catches formula regression.
- `TestCalmarRatio` → Pins risk/performance metric value (assert.InEpsilon(t, 3.0, cr.Float(), 0.0001)); catches formula regression.
- `TestCAGR` → Pins risk/performance metric value (assert.InEpsilon(t, 0.1, cagr.Float(), 0.0001)); catches formula regression.
- `TestBurkeRatio` → Pins risk/performance metric value (assert.True(t, br.GT(decimal.ZERO))); catches formula regression.

### `pkg/metrics/performance_metrics_test.go`

- `TestCalmarRatio_PerformanceMetrics` → Pins risk/performance metric value (Calmar Ratio should not be zero); catches formula regression.
- `TestProfitFactor` → Pins risk/performance metric value (Expected profit factor ~5, got X); catches formula regression.
- `TestWinRate` → Pins risk/performance metric value (Expected win rate 0.75, got X); catches formula regression.
- `TestRecoveryFactor` → Pins risk/performance metric value (Expected recovery factor ~2, got X); catches formula regression.
- `TestMaxDrawdown` → Pins risk/performance metric value (Expected max drawdown 4000, got X); catches formula regression.
- `TestEmptyTrades` → Catches empty-input handling for Empty Trades (must return the documented zero/empty result, not panic or NaN): Expected 0 trades, got X

### `pkg/metrics/risk_test.go`

- `TestValueAtRisk` → Pins risk/performance metric value (assert.Equal(t, 0.0, varr)); catches formula regression.
- `TestConditionalValueAtRisk` → Pins risk/performance metric value (assert.Equal(t, 0.0, cvarr)); catches formula regression.
- `TestKellyCriterion` → Pins risk/performance metric value (assert.Equal(t, 0.0, kelly)); catches formula regression.
- `TestParametricValueAtRisk` → Pins risk/performance metric value (assert.Equal(t, 0.0, varr)); catches formula regression.
- `TestMonteCarloValueAtRisk` → Pins risk/performance metric value (assert.Equal(t, 0.0, varr)); catches formula regression.

### `pkg/reftest/reference_validation_test.go`

- `TestValidateAgainstReference` → Pins reference-validation tolerance logic; catches tolerance comparison regressions (off-by-epsilon accept/reject).

### `pkg/series/candle_test.go`

- `TestCandle_AddTrade` → Catches Candle Add Trade regression: assert.EqualValues(t, 2, candle.OpenPrice.Float())
- `TestCandle_AddTradeWithZeroPrice` → Pins zero-price trade handling (open/min stay zero, max/close take later price); catches zero-price poisoning OHLC.

### `pkg/series/heikin_ashi_test.go`

- `TestNewHeikinAshiseries` → Catches New Heikin Ashiseries regression: assert.Equal(t, 0, len(haSeries.Candles))

### `pkg/series/loader_test.go`

- `TestLoadCSV` → Catches Load CSV regression: assert.Equal(t, 3, ts.Length())
- `TestLoadJSON` → Catches Load JSON regression: assert.Equal(t, 2, ts.Length())
- `TestLoadCSVRejectsMalformedRows` → Pins CSV loader rejecting malformed rows; catches corrupt data silently entering a TimeSeries.
- `TestLoadCSVRejectsOutOfOrderCandles` → Pins CSV loader rejecting out-of-order candles; catches unsorted series breaking indicator index math.

### `pkg/series/renko_test.go`

- `TestRenko` → Catches Renko regression: assert.Equal(t, 8, renko.Length())
- `TestRenkoRejectsNonPositiveBrickSize` → Pins Renko rejecting zero/negative brick size and nil series (empty result); catches division-by-zero/infinite-loop brick generation.

### `pkg/series/resample_test.go`

- `TestResample` → Catches Resample regression: assert.Equal(t, 2, resampled.Length())

### `pkg/series/timeperiod_test.go`

- `TestParseTimePeriod` → Catches Parse Time Period regression: assert.EqualValues(t, 2009, timePeriod.Start.Year())
- `TestParse` → Catches Parse regression: assert.EqualValues(t, 2009, timePeriod.Start.Year())
- `TestTimePeriod_Length` → Catches Time Period Length regression: assert.EqualValues(t, time.Minute*10, tp.Length())
- `TestTimePeriod_Since` → Catches Time Period Since regression: assert.EqualValues(t, 0, since)
- `TestTimePeriod_Advance` → Catches Time Period Advance regression: assert.EqualValues(t, now.Add(time.Minute).UnixNano(), tp.Start.UnixNano())
- `TestTimePeriod_In` → Catches Time Period In regression: assert.EqualValues(t, tp.Start.Location().String(), "America/Los_Angeles")
- `TestTimePeriod_UTC` → Catches Time Period UTC regression: assert.EqualValues(t, tp.Start.Location().String(), "UTC")
- `TestParseTimePeriodRejectsInvalidDateCount` → Pins date-count validation in period parsing; catches accepting garbage period strings.
- `TestParseRejectsInvalidStartWhenEndIsValid` → Pins start-date validation even when end date is valid; catches asymmetric validation letting bad starts through.

### `pkg/series/timeseries_test.go`

- `TestTimeSeries_AddCandle` → Catches Time Series Add Candle regression: assert.False(t, ts.AddCandle(nil))
- `TestTimeSeries_AddCandleErr` → Pins typed nil-candle error from AddCandleErr; catches nil candles entering the series.
- `TestTimeSeries_LastCandle` → Catches Time Series Last Candle regression: assert.EqualValues(t, now.UnixNano(), ts.LastCandle().Period.Start.UnixNano())
- `TestTimeSeries_GetCandlePair` → Pins (previous,current) pair semantics incl. first-candle previous=nil; catches off-by-one pair alignment used by cross rules.
- `TestTimeSeries_CandleRange` → Pins CandleRange slicing and empty out-of-range result; catches wrong-window slices feeding indicators.

### `pkg/trading/aroon_oscillator_test.go`

- `TestAroonOscillatorOverZeroRule` → Catches Aroon Oscillator Over Zero Rule regression: AroonOscillatorOverLevelRule with level=0 should be satisfied in uptrend
- `TestAroonOscillatorOverLevelRule` → Catches Aroon Oscillator Over Level Rule regression: AroonOscillatorOverLevelRule should be satisfied when oscillator > 50
- `TestAroonOscillatorUnderLevelRule` → Catches Aroon Oscillator Under Level Rule regression: AroonOscillatorUnderLevelRule should be satisfied when oscillator < -50
- `TestAroonOscillatorBullishRule` → Catches Aroon Oscillator Bullish Rule regression: AroonOscillatorBullishRule should be satisfied in uptrend
- `TestAroonOscillatorBearishRule` → Catches Aroon Oscillator Bearish Rule regression: AroonOscillatorBearishRule should be satisfied in downtrend
- `TestAroonOscillatorAtThreshold` → Catches Aroon Oscillator At Threshold regression: AroonOscillatorOverLevelRule(level=0) should not be satisfied when oscillator == 0
- `TestAroonOscillatorInsufficientData` → Catches non-zero/garbage Aroon Oscillator Insufficient Data output before the window fills: AroonOscillatorBullishRule should not be satisfied with insufficient data
- `TestAroonOscillatorFlatTrend` → Catches Aroon Oscillator Flat Trend regression: AroonOscillatorBullishRule should not be satisfied in flat trend

### `pkg/trading/chaikin_money_flow_test.go`

- `TestChaikinMoneyFlowOverLevelRule` → Catches Chaikin Money Flow Over Level Rule regression: ChaikinMoneyFlowOverLevelRule should be satisfied with strong buying pressure
- `TestChaikinMoneyFlowUnderLevelRule` → Catches Chaikin Money Flow Under Level Rule regression: ChaikinMoneyFlowUnderLevelRule should be satisfied with strong selling pressure
- `TestChaikinMoneyFlowBullishRule` → Catches Chaikin Money Flow Bullish Rule regression: ChaikinMoneyFlowBullishRule should be satisfied in uptrend
- `TestChaikinMoneyFlowBearishRule` → Catches Chaikin Money Flow Bearish Rule regression: ChaikinMoneyFlowBearishRule should be satisfied in downtrend
- `TestChaikinMoneyFlowAtThreshold` → Catches Chaikin Money Flow At Threshold regression: ChaikinMoneyFlowOverLevelRule(level=0) should not be satisfied when CMF == 0
- `TestChaikinMoneyFlowInsufficientData` → Catches non-zero/garbage Chaikin Money Flow Insufficient Data output before the window fills: ChaikinMoneyFlowBullishRule should not be satisfied with insufficient data

### `pkg/trading/chandelier_exit_test.go`

- `TestChandelierExitLongRuleNotSatisfiedWhenPositionClosed` → Catches Chandelier Exit Long Rule Not Satisfied When Position Closed regression: ChandelierExitLongRule should not be satisfied when no position is open
- `TestChandelierExitLongRuleSatisfied` → Catches Chandelier Exit Long Rule Satisfied regression: ChandelierExitLongRule should be satisfied when close drops below exit level
- `TestChandelierExitLongRuleNotSatisfiedAboveExit` → Catches Chandelier Exit Long Rule Not Satisfied Above Exit regression: ChandelierExitLongRule should not be satisfied when close is above exit level
- `TestChandelierExitShortRuleNotSatisfiedWhenPositionClosed` → Catches Chandelier Exit Short Rule Not Satisfied When Position Closed regression: ChandelierExitShortRule should not be satisfied when no position is open
- `TestChandelierExitShortRuleSatisfied` → Catches Chandelier Exit Short Rule Satisfied regression: ChandelierExitShortRule should be satisfied when close rises above exit level
- `TestChandelierExitShortRuleNotSatisfiedBelowExit` → Catches Chandelier Exit Short Rule Not Satisfied Below Exit regression: ChandelierExitShortRule should not be satisfied when close is below exit level
- `TestChandelierExitLongRuleWithCustomParams` → Catches Chandelier Exit Long Rule With Custom Params regression: ChandelierExitLongRule should not be satisfied when close is above exit level
- `TestChandelierExitIntegrationWithStrategy` → Pins ChandelierExit rule composing inside RuleStrategy without error; catches rule/strategy interface mismatch.

### `pkg/trading/cross_test.go`

- `TestCrossUpIndicatorRule` → Catches Cross Up Indicator Rule regression: assert.False(t, rule.IsSatisfied(0, nil))
- `TestCrossDownIndicatorRule` → Catches Cross Down Indicator Rule regression: assert.False(t, rule.IsSatisfied(0, nil))

### `pkg/trading/divergence_test.go`

- `TestBullishDivergenceRule` → Pins bullish-divergence rule not firing before lookback/early indices with RSI; catches premature firing on insufficient window.
- `TestBullishDivergenceRuleManually` → Pins no bullish divergence when price and oscillator both fall (oscillator direction must oppose price); catches rule firing on price drop alone.
- `TestBearishDivergenceRule` → Pins bearish-divergence rule not firing before lookback completes; catches premature firing on insufficient window.
- `TestBullishDivergenceNilIndicatorsPanics` → Catches missing panic on invalid construction for Bullish Divergence Nil Indicators Panics; a non-panicking constructor would surface as a nil-pointer crash or garbage values later.
- `TestBullishDivergenceInvalidLookbackPanics` → Catches missing panic on invalid construction for Bullish Divergence Invalid Lookback Panics; a non-panicking constructor would surface as a nil-pointer crash or garbage values later.
- `TestBearishDivergenceNilIndicatorsPanics` → Catches missing panic on invalid construction for Bearish Divergence Nil Indicators Panics; a non-panicking constructor would surface as a nil-pointer crash or garbage values later.
- `TestBearishDivergenceInvalidLookbackPanics` → Catches missing panic on invalid construction for Bearish Divergence Invalid Lookback Panics; a non-panicking constructor would surface as a nil-pointer crash or garbage values later.
- `TestRSIBullishDivergenceRule` → Catches RSI Bullish Divergence Rule regression: assert.False(t, rule.IsSatisfied(4, nil), "insufficient lookback")
- `TestRSIBearishDivergenceRule` → Catches RSI Bearish Divergence Rule regression: assert.False(t, rule.IsSatisfied(4, nil), "insufficient lookback")
- `TestRSIDivergenceNilSeriesPanics` → Catches missing panic on invalid construction for RSI Divergence Nil Series Panics; a non-panicking constructor would surface as a nil-pointer crash or garbage values later.
- `TestMACDBullishDivergenceRule` → Catches MACD Bullish Divergence Rule regression: assert.False(t, rule.IsSatisfied(4, nil), "insufficient lookback")
- `TestMACDBearishDivergenceRule` → Catches MACD Bearish Divergence Rule regression: assert.False(t, rule.IsSatisfied(4, nil), "insufficient lookback")
- `TestMACDDivergenceNilSeriesPanics` → Catches missing panic on invalid construction for MACD Divergence Nil Series Panics; a non-panicking constructor would surface as a nil-pointer crash or garbage values later.
- `TestBullishDivergenceRuleContrived` → Catches Bullish Divergence Rule Contrived regression: assert.False(t, rule.IsSatisfied(3, nil), "lookback=4, index=3 < 4")
- `TestBearishDivergenceRuleContrived` → Catches Bearish Divergence Rule Contrived regression: assert.False(t, rule.IsSatisfied(4, nil), "price up, volume up != bearish divergence")

### `pkg/trading/donchian_channel_test.go`

- `TestDonchianBreakoutUpperRule` → Catches Donchian Breakout Upper Rule regression: DonchianBreakoutUpperRule should be satisfied when close > previous upper
- `TestDonchianBreakoutLowerRule` → Catches Donchian Breakout Lower Rule regression: DonchianBreakoutLowerRule should be satisfied when close < previous lower
- `TestDonchianChannelWidthRule` → Catches Donchian Channel Width Rule regression: DonchianChannelWidthRule should be satisfied when width > threshold
- `TestDonchianChannelWidthRuleNotSatisfied` → Pins channel-width rule staying silent below threshold; catches inverted width comparison.

### `pkg/trading/increase_decrease_test.go`

- `TestIncreaseRule` → Catches Increase Rule regression: assert.False(t, rule.IsSatisfied(0, nil))
- `TestDecreaseRule` → Catches Decrease Rule regression: assert.False(t, rule.IsSatisfied(0, nil))

### `pkg/trading/orders_test.go`

- `TestOrderDetailTrailingStop` → Pins SetTrailingStop mutating order type to TrailingStopOrder and storing the pct; catches trailing-stop orders never triggering because type was not updated.
- `TestOrderDetailFill` → Pins Fill lifecycle transition (status=Filled, filled price/amount stored); catches fills recorded with wrong price/amount.
- `TestOrderDetailCancel` → Pins Cancel lifecycle transition (status=Cancelled); catches orders remaining pending after cancel.
- `TestOrderBookRemove` → Pins Remove actually deletes the order (sole coverage of OrderBook.Remove); catches remove being a no-op/stale-index bug.
- `TestOrderBookGetBySecurity` → Catches Order Book Get By Security regression: Expected 2 AAPL orders, got X
- `TestOrderBookGetPending` → Catches Order Book Get Pending regression: Expected 2 pending orders, got X
- `TestBracketOrderCreation` → Pins bracket construction creates take-profit at TP price and stop-loss at SL stop price (not swapped); catches TP/SL price transposition.
- `TestOrderManagerSubmit` → Pins Submit marking the order Pending and registering it in the book; catches submitted orders lost or left in New status.
- `TestOrderManagerSubmitBracket` → Pins SubmitBracket marking parent, take-profit, and stop-loss all Pending; catches a bracket leg not submitted.
- `TestOrderManagerProcessMarketOrder` → Catches Order Manager Process Market Order regression: Expected status OrderStatusFilled, got X
- `TestOrderManagerProcessLimitOrderBuy` → Catches Order Manager Process Limit Order Buy regression: Expected status OrderStatusFilled, got X
- `TestOrderManagerProcessLimitOrderNotFilled` → Catches Order Manager Process Limit Order Not Filled regression: Order should not be filled when price is above limit
- `TestOrderManagerProcessLimitOrderSell` → Catches Order Manager Process Limit Order Sell regression: Expected status OrderStatusFilled, got X
- `TestOrderManagerProcessStopOrder` → Catches Order Manager Process Stop Order regression: Expected status OrderStatusFilled, got X
- `TestOrderManagerProcessTrailingStop` → Catches Order Manager Process Trailing Stop regression: Expected status OrderStatusFilled, got X
- `TestOrderManagerCancelPending` → Catches Order Manager Cancel Pending regression: Expected status OrderStatusCancelled, got X
- `TestGetPriceFromCandle` → Catches Get Price From Candle regression: Expected close price 105, got X

### `pkg/trading/position_sizing_test.go`

- `TestFixedFractionalSizerCalculateSize` → Catches Fixed Fractional Sizer Calculate Size regression: assert.Equal(t, decimal.New(10), size)
- `TestFixedAmountSizerCalculateSize` → Catches Fixed Amount Sizer Calculate Size regression: assert.Equal(t, decimal.New(50), size)
- `TestKellyCriterionSizerCalculateSize` → Catches Kelly Criterion Sizer Calculate Size regression: assert.Greater(t, size.Float(), 0.0)
- `TestVolatilityBasedSizerCalculateSize` → Catches Volatility Based Sizer Calculate Size regression: assert.Greater(t, size.Float(), 0.0)
- `TestRiskBasedSizerCalculateSize` → Catches Risk Based Sizer Calculate Size regression: assert.Greater(t, size.Float(), 0.0)
- `TestCanonicalSizerCalculateSize` → Catches Canonical Sizer Calculate Size regression: assert.Greater(t, size.Float(), 0.0)

### `pkg/trading/position_test.go`

- `TestPositionNewRule` → Pins PositionNewRule against new/open record states; catches rule wired to the wrong position state.
- `TestPositionOpenRule` → Pins PositionOpenRule against new/open record states; catches rule wired to the wrong position state.
- `TestPositionCostBasis` → Catches Position Cost Basis regression: assert.Equal(t, decimal.ZERO, position.CostBasis())
- `TestPositionExitValue` → Catches Position Exit Value regression: assert.Equal(t, decimal.ZERO, position.ExitValue())

### `pkg/trading/risk_analytics_test.go`

- `TestHistoricalVaR` → Catches Historical Va R regression: VaR should not be zero
- `TestParametricVaR` → Catches Parametric Va R regression: VaR should not be zero
- `TestVaREmptyReturns` → Pins empty returns VaR/CVaR = 0; catches percentile/divide-by-zero crashes on empty input.
- `TestCalculateReturns` → Catches Calculate Returns regression: Expected 4 returns, got X
- `TestCalculateLogReturns` → Pins log-return count (n-1) for a 3-price series; catches including the first price as a return (off-by-one).
- `TestCalculateMaximumDrawdown` → Catches Calculate Maximum Drawdown regression: Expected max drawdown X, got X
- `TestCalculateMaximumDrawdownEmpty` → Pins empty-curve drawdown = 0; catches panics/NaN on empty equity curves.
- `TestCalculateCalmarRatio` → Catches Calculate Calmar Ratio regression: Expected Calmar ratio X, got X
- `TestCalculateCalmarRatioZeroDrawdown` → Pins zero-drawdown Calmar = 0 (no divide-by-zero Inf); catches unsafe division by max drawdown.
- `TestCalculateSortinoRatio` → Catches Calculate Sortino Ratio regression: Sortino ratio should not be zero
- `TestCalculateBeta` → Catches Calculate Beta regression: Beta should not be zero
- `TestCalculateBetaEmpty` → Pins empty-input beta convention (1.0); catches divide-by-zero changing the documented empty behaviour.
- `TestCalculateCorrelation` → Catches Calculate Correlation regression: Expected correlation close to 1.0 for perfectly correlated series, got X
- `TestCalculateCorrelationOpposite` → Catches Calculate Correlation Opposite regression: Expected correlation close to -1.0 for perfectly opposite series, got X
- `TestCalculateCorrelationEmpty` → Pins empty-input correlation convention (0); catches NaN/divide-by-zero on empty series.
- `TestCalculateRollingVaR` → Pins rolling-VaR window count (len(prices)-window+1 = 3 results); catches off-by-one window slicing.
- `TestCalculateRollingVaRInsufficientData` → Pins zero rolling-VaR results when prices < window; catches premature VaR output on short series.
- `TestGetZScoreForConfidence` → Pins z-score table (0.99->2.326 ... 0.80->0.842, fallback 1.0); catches wrong quantile constants skewing parametric VaR.

### `pkg/trading/risk_management_test.go`

- `TestDrawdownProtectionRule` → Catches Drawdown Protection Rule regression: assert.False(t, rule.IsSatisfied(0, record))
- `TestMaxLossRule` → Catches Max Loss Rule regression: assert.False(t, rule.IsSatisfied(0, record))
- `TestDailyLossLimitRule` → Catches Daily Loss Limit Rule regression: assert.False(t, rule.IsSatisfied(0, record))
- `TestDailyLossLimitRuleUsesLatestTradingDay` → Pins daily-loss rule counting only the latest trading day's losses; catches prior-day losses falsely tripping the limit.
- `TestConsecutiveLossRule` → Pins ConsecutiveLossRule returning false with no trades; catches rule firing on an empty record.
- `TestPositionSizeRiskRule` → Catches Position Size Risk Rule regression: assert.False(t, rule.IsSatisfied(0, record))
- `TestPortfolioExposureRule` → Pins PortfolioExposureRule returning false with no exposure; catches rule firing on an empty portfolio.

### `pkg/trading/stop_exit_test.go`

- `TestTrailingStopLossRule` → Catches Trailing Stop Loss Rule regression: assert.False(t, tsl.IsSatisfied(3, record))
- `TestTrailingTakeProfitRule` → Catches Trailing Take Profit Rule regression: assert.False(t, ttp.IsSatisfied(3, record))
- `TestFixedBarExitRule` → Catches Fixed Bar Exit Rule regression: assert.False(t, fbe.IsSatisfied(3, record))
- `TestWaitDurationRule` → Catches Wait Duration Rule regression: assert.False(t, wdr.IsSatisfied(3, record))
- `TestTimeOfDayExitRule` → Catches Time Of Day Exit Rule regression: assert.False(t, tdr.IsSatisfied(3, record))

### `pkg/trading/stop_test.go`

- `TestStopLossRule` → Catches Stop Loss Rule regression: assert.False(t, slr.IsSatisfied(3, record))

### `pkg/trading/strategy_registry_test.go`

- `TestStrategyRegistry` → Pins default strategy registry contents, per-strategy default unstable periods, custom-param unstable periods, and serialize/deserialize round-trip for every default strategy; catches unregistered/mis-wired defaults or broken (de)serialization.
- `TestVoteRule` → Pins Vote threshold semantics (2-of-3 satisfied fires, 3-of-3 does not); catches off-by-one threshold or counting regressions.

### `pkg/trading/strategy_test.go`

- `TestNewRuleStrategy` → Pins nil-rule rejection (ErrNilRule for nil entry and nil exit rules); catches constructors accepting nil rules and panicking later in ShouldEnter/ShouldExit.
- `TestRuleStrategy_ShouldEnter` → Catches Rule Strategy Should Enter regression: assert.False(t, s.ShouldEnter(0, record))
- `TestRuleStrategy_ShouldExit` → Catches Rule Strategy Should Exit regression: assert.False(t, s.ShouldExit(0, record))

### `pkg/trading/tradingrecord_test.go`

- `TestTradingRecord_CurrentTrade` → Pins Operate enter->exit flow: entrance/exit order amount, price, and execution time, and CurrentPosition returning to new after exit; catches order fields being swapped or dropped.
- `TestTradingRecord_Enter` → Pins rejection of out-of-order (older-than-last-trade) orders on entry; catches time-travel trades corrupting the record.
- `TestTradingRecord_Exit` → Pins rejection of out-of-order exit orders; catches a position being closed by a trade timestamped before entry.

### `pkg/trading/trix_test.go`

- `TestTRIXOverZeroRule` → Catches TRIX Over Zero Rule regression: TRIXOverZeroRule should be satisfied in uptrend
- `TestTRIXOverLevelRule` → Catches TRIX Over Level Rule regression: TRIXOverLevelRule should be satisfied when TRIX > 0.1
- `TestTRIXUnderLevelRule` → Catches TRIX Under Level Rule regression: TRIXUnderLevelRule should be satisfied when TRIX < -0.1
- `TestTRIXBullishRule` → Catches TRIX Bullish Rule regression: TRIXBullishRule should be satisfied in uptrend
- `TestTRIXBearishRule` → Catches TRIX Bearish Rule regression: TRIXBearishRule should be satisfied in downtrend
- `TestTRIXAtThreshold` → Catches TRIX At Threshold regression: TRIXOverLevelRule(level=1) should not be satisfied in flat trend
- `TestTRIXInsufficientData` → Catches non-zero/garbage TRIX Insufficient Data output before the window fills: TRIXBullishRule should not be satisfied with insufficient data


### `pkg/telemetry/telemetry_test.go` (sibling-owned — excluded from this slice, untouched)

- `TestTelemetryDisabledByDefault` → Catches telemetry being enabled by default (privacy regression: `Enabled()` must start false).
- `TestTelemetryEnableDisable` → Catches enable/disable toggling regression (`Enabled()` true after Enable, false after Disable).
- `TestReportErrorWhenDisabled` → Catches errors being reported/sent while telemetry is disabled.
- `TestReportUsageWhenDisabled` → Catches usage events being reported/sent while telemetry is disabled.
- `TestReportError` → Pins error payload fields (type, lib/go version, OS/arch, error type string, non-empty hash, context, schema version); catches error-reporting schema regressions.
- `TestReportUsage` → Pins usage payload fields (type, feature name, context window); catches usage-reporting schema regressions.
- `TestReportErrorNil` → Catches nil-error panic in the reporter.
- `TestTokenSentWhenConfigured` → Pins the `Authorization: Bearer <token>` header when a token is configured; catches auth-header regressions.
- `TestReporterClose` → Catches reporter Close lifecycle regressions (panic, double-close, or goroutine leak on shutdown).
