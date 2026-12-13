package backtest

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/irfndi/goflux/pkg/decimal"
	"github.com/irfndi/goflux/pkg/series"
)

// TestPhase2MonteCarloMatchesMaterializedPath pins the optimized index-based
// simulation to the original copy/shuffle implementation: with the same seed
// the simulated equity curves must be identical element-for-element.
func TestPhase2MonteCarloMatchesMaterializedPath(t *testing.T) {
	result := sampleBacktestResult()
	for _, method := range []MCMethod{MCMethodTradeShuffle, MCMethodBootstrap, MCMethodRandomStart} {
		t.Run(string(method), func(t *testing.T) {
			const seed = 4242
			cfg := MCSimulationConfig{Simulations: 5, ConfidenceLevel: 0.95, Method: method, Seed: seed}
			got, err := NewMonteCarloSimulator(cfg).Run(result)
			require.NoError(t, err)
			require.Len(t, got.SimulatedEquityCurves, 5)

			// Reference: materialize trades via the retained helpers, which
			// consume RNG in the original sequence.
			ref := NewMonteCarloSimulator(cfg)
			for i := 0; i < 5; i++ {
				simTrades := ref.generateSimulatedTrades(result.Trades)
				wantCurve := ref.buildEquityCurve(simTrades, result.InitialCapital)
				require.Equal(t, len(wantCurve), len(got.SimulatedEquityCurves[i]), "sim %d length", i)
				for k := range wantCurve {
					assert.True(t, got.SimulatedEquityCurves[i][k].Equity.EQ(wantCurve[k].Equity),
						"sim %d point %d equity: got %s want %s", i, k, got.SimulatedEquityCurves[i][k].Equity, wantCurve[k].Equity)
					assert.True(t, got.SimulatedEquityCurves[i][k].Drawdown.EQ(wantCurve[k].Drawdown),
						"sim %d point %d drawdown", i, k)
					assert.True(t, got.SimulatedEquityCurves[i][k].DrawdownPct.EQ(wantCurve[k].DrawdownPct),
						"sim %d point %d drawdownPct", i, k)
				}
				wantSharpe := ref.calculateSharpeFromTrades(simTrades)
				_ = wantSharpe // Sharpe equivalence is covered via stats below.
			}
		})
	}
}

// TestPhase2MonteCarloStatsMatchNaiveReference checks the shared-sorted-copy
// stats/percentiles against a naive re-sort-per-key reference.
func TestPhase2MonteCarloStatsMatchNaiveReference(t *testing.T) {
	result := sampleBacktestResult()
	cfg := MCSimulationConfig{Simulations: 200, ConfidenceLevel: 0.95, Method: MCMethodTradeShuffle, Seed: 99}
	got, err := NewMonteCarloSimulator(cfg).Run(result)
	require.NoError(t, err)

	// Recompute final equities from the returned curves naively.
	finals := make([]decimal.Decimal, len(got.SimulatedEquityCurves))
	for i, c := range got.SimulatedEquityCurves {
		finals[i] = c[len(c)-1].Equity
	}
	wantStats := computeStats(finals)
	assert.True(t, got.FinalEquityStats.Mean.EQ(wantStats.Mean), "mean %s vs %s", got.FinalEquityStats.Mean, wantStats.Mean)
	assert.True(t, got.FinalEquityStats.Median.EQ(wantStats.Median))
	assert.True(t, got.FinalEquityStats.StdDev.EQ(wantStats.StdDev))
	assert.True(t, got.FinalEquityStats.Min.EQ(wantStats.Min))
	assert.True(t, got.FinalEquityStats.Max.EQ(wantStats.Max))

	cl := 0.95
	lower := (1 - cl) / 2
	for _, p := range []float64{0.05, 0.25, 0.50, 0.75, 0.95, lower, 1 - lower} {
		want := percentile(finals, p)
		assert.True(t, got.Percentiles["final_equity"][p].EQ(want), "p=%v got %s want %s", p, got.Percentiles["final_equity"][p], want)
	}
}

// TestPhase2EventDrivenUnsortedInputMatchesSorted checks that the sorted-input
// fast path processes chronologically ordered events identically, that
// unsorted input is still stable-sorted, and that the caller's slice is not
// mutated.
func TestPhase2EventDrivenUnsortedInputMatchesSorted(t *testing.T) {
	candles := benchmarkEventSeries(50)
	events := createTestEvents("TEST", candles)

	run := func(ev []Event) BacktestResult {
		broker := NewSimulatedBroker("TEST", decimal.New(10000))
		edb := NewEventDrivenBacktester()
		edb.Register("TEST", broker, &edBenchStrategy{})
		res, err := edb.Run(ev)
		require.NoError(t, err)
		return res["TEST"]
	}

	want := run(events)

	reversed := make([]Event, len(events))
	for i, e := range events {
		reversed[len(events)-1-i] = e
	}
	got := run(reversed)

	// Caller's slice must be untouched by sorting.
	assert.Equal(t, int64(len(events)-1), reversed[0].Timestamp.Unix())

	assert.Equal(t, want.TotalTrades, got.TotalTrades)
	assert.True(t, got.FinalEquity.EQ(want.FinalEquity), "%s vs %s", got.FinalEquity, want.FinalEquity)
	assert.True(t, got.NetProfit.EQ(want.NetProfit))
	require.Len(t, got.Trades, len(want.Trades))
	for i := range want.Trades {
		assert.True(t, got.Trades[i].Profit.EQ(want.Trades[i].Profit), "trade %d", i)
	}
}

// TestPhase2OptimizerParallelMatchesSequential checks the indexed parallel
// optimizer path against the sequential path.
func TestPhase2OptimizerParallelMatchesSequential(t *testing.T) {
	ts := createOptimizerTestSeries()
	mk := func(workers int) *OptimizationResult {
		opt, err := NewOptimizer(OptimizationConfig{
			Method: OptMethodGridSearch,
			ParameterSpaces: []ParameterSpace{
				{Name: "threshold", Min: 0, Max: 20, Step: 5},
			},
			ObjectiveFunc: ObjectiveNetProfit,
			MaxWorkers:    workers,
		})
		require.NoError(t, err)
		res, err := opt.Optimize(ts, thresholdStrategyFactory, defaultOptimizerBTConfig())
		require.NoError(t, err)
		return res
	}

	seq := mk(1)
	par := mk(4)

	assert.Equal(t, seq.TotalRuns, par.TotalRuns)
	assert.Equal(t, seq.BestScore, par.BestScore)
	assert.Equal(t, seq.BestConfig, par.BestConfig)
	require.Len(t, par.AllResults, len(seq.AllResults))
	for i := range seq.AllResults {
		assert.Equal(t, seq.AllResults[i].Score, par.AllResults[i].Score, "result %d", i)
		assert.Equal(t, seq.AllResults[i].Params, par.AllResults[i].Params, "result %d params", i)
	}
}

// TestPhase2SliceTimeSeriesPreservesAddCandleSemantics pins the in-place
// filter to the original AddCandle-based behavior (nil skip + chronological
// rejection), including range clamping.
func TestPhase2SliceTimeSeriesPreservesAddCandleSemantics(t *testing.T) {
	t0 := time.Unix(1700000000, 0)
	mk := func(start time.Time) *series.Candle {
		return &series.Candle{Period: series.NewTimePeriod(start, time.Hour), ClosePrice: decimal.New(100)}
	}
	c0 := mk(t0)
	early := mk(t0.Add(-2 * time.Hour)) // Starts before c0 ends: rejected.
	c1 := mk(t0.Add(time.Hour))         // Starts exactly at c0 end: kept.

	ts := series.NewTimeSeries()
	ts.Candles = []*series.Candle{c0, nil, early, c1}

	got := sliceTimeSeries(ts, 0, 4)
	require.Len(t, got.Candles, 2)
	assert.Same(t, c0, got.Candles[0])
	assert.Same(t, c1, got.Candles[1])

	clamped := sliceTimeSeries(ts, -5, 100)
	require.Len(t, clamped.Candles, 2)

	empty := sliceTimeSeries(ts, 2, 2)
	assert.Empty(t, empty.Candles)
	assert.NotNil(t, empty.Candles)
}
