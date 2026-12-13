package indicators_test

import (
	"math"
	mrand "math/rand"
	"testing"
	"time"

	"github.com/irfndi/goflux/pkg/decimal"
	"github.com/irfndi/goflux/pkg/indicators"
	"github.com/irfndi/goflux/pkg/series"
)

// Differential tests: each library indicator is compared against a naive,
// independent reference implementation below, computed from scratch over
// the same seeded pseudo-random closes with plain float64 loops (no
// caching, recursion, or library helpers). The series is generated inside
// the test from a fixed seed, and both sides consume the same generated
// values, so the comparison holds regardless of math/rand stream details.

// Bug caught by TestDifferentialSMAAgainstNaiveReference: SMA window
// off-by-one and warmup (index < window-1 must be 0) errors, on seeded
// random data across several windows rather than one fixed fixture.
func TestDifferentialSMAAgainstNaiveReference(t *testing.T) {
	for _, seed := range []int64{1, 42, 2024} {
		closes := differentialRandomWalk(seed, 200)
		closeInd := indicators.NewClosePriceIndicator(differentialSeries(closes))
		for _, window := range []int{1, 2, 3, 5, 14} {
			sma := indicators.NewSimpleMovingAverage(closeInd, window)
			for i := range closes {
				differentialAssertClose(t, "SMA", window, i, sma.Calculate(i), differentialRefSMA(closes, window, i))
			}
		}
	}
}

// Bug caught by TestDifferentialEMAAgainstNaiveReference: EMA result-cache
// returning a stale or wrongly seeded value. Indices are queried in
// reverse, then forward, then shuffled order on the same instance, which
// exercises the cache paths that sequential-only tests miss; the seed at
// index window-1 must equal the SMA of the first window.
func TestDifferentialEMAAgainstNaiveReference(t *testing.T) {
	for _, seed := range []int64{1, 42, 2024} {
		closes := differentialRandomWalk(seed, 200)
		closeInd := indicators.NewClosePriceIndicator(differentialSeries(closes))
		for _, window := range []int{1, 2, 3, 5, 14} {
			ema := indicators.NewEMAIndicator(closeInd, window)
			for _, i := range differentialShuffledIndices(seed+int64(window), len(closes)) {
				differentialAssertClose(t, "EMA", window, i, ema.Calculate(i), differentialRefEMA(closes, window, i))
			}
			// Second pass in forward order reads back cached entries.
			for i := range closes {
				differentialAssertClose(t, "EMA cached", window, i, ema.Calculate(i), differentialRefEMA(closes, window, i))
			}
		}
	}
}

// Bug caught by TestDifferentialRSIAgainstNaiveReference: RSI/MMA cache or
// seeding bugs (MMA seed at window-1 is the SMA of gains/losses including
// the zero gain at index 0) and gain/loss inversion. Queried shuffled on
// one shared instance, like the EMA test.
func TestDifferentialRSIAgainstNaiveReference(t *testing.T) {
	for _, seed := range []int64{1, 42, 2024} {
		closes := differentialRandomWalk(seed, 200)
		closeInd := indicators.NewClosePriceIndicator(differentialSeries(closes))
		for _, window := range []int{1, 2, 3, 5, 14} {
			rsi := indicators.NewRelativeStrengthIndexIndicator(closeInd, window)
			for _, i := range differentialShuffledIndices(seed+99+int64(window), len(closes)) {
				differentialAssertClose(t, "RSI", window, i, rsi.Calculate(i), differentialRefRSI(closes, window, i))
			}
			for i := range closes {
				differentialAssertClose(t, "RSI cached", window, i, rsi.Calculate(i), differentialRefRSI(closes, window, i))
			}
		}
	}
}

// Bug caught by TestDifferentialRSIEdgeCases: division-by-zero handling in
// RS when there are no losses (RS must be treated as +Inf so RSI=100), no
// gains (RSI=0), or no movement at all (library convention RS=1, RSI=50).
// Decimal.Div by zero silently returns 0, so a regression here shows up as
// RSI 0/NaN-like values on monotonic series.
func TestDifferentialRSIEdgeCases(t *testing.T) {
	cases := []struct {
		name   string
		closes []float64
		last   float64
	}{
		{"strictly increasing", []float64{1, 2, 3, 4, 5, 6, 7, 8}, 100},
		{"strictly decreasing", []float64{8, 7, 6, 5, 4, 3, 2, 1}, 0},
		{"flat", []float64{5, 5, 5, 5, 5, 5, 5, 5}, 50},
	}
	for _, tc := range cases {
		ts := differentialSeries(tc.closes)
		closeInd := indicators.NewClosePriceIndicator(ts)
		for _, window := range []int{1, 2, 3, 5} {
			rsi := indicators.NewRelativeStrengthIndexIndicator(closeInd, window)
			last := len(tc.closes) - 1
			differentialAssertClose(t, "RSI edge "+tc.name, window, last, rsi.Calculate(last), tc.last)
			differentialAssertClose(t, "RSI edge ref "+tc.name, window, last, rsi.Calculate(last), differentialRefRSI(tc.closes, window, last))
			// Index 0: warmup 0 for window > 1; for window 1 the RS seed
			// averages are both 0, so RS=1 and RSI=50 by library convention.
			differentialAssertClose(t, "RSI edge index0 "+tc.name, window, 0, rsi.Calculate(0), differentialRefRSI(tc.closes, window, 0))
		}
	}
}

// Bug caught by TestDifferentialNegativeIndex: negative indices panicking
// (recursive Calculate(index-1) on EMA/MMA) or returning non-zero warmup
// values instead of 0.
func TestDifferentialNegativeIndex(t *testing.T) {
	closes := differentialRandomWalk(7, 20)
	closeInd := indicators.NewClosePriceIndicator(differentialSeries(closes))
	for _, window := range []int{1, 3, 14} {
		for _, ind := range []struct {
			name string
			ind  indicators.Indicator
		}{
			{"SMA", indicators.NewSimpleMovingAverage(closeInd, window)},
			{"EMA", indicators.NewEMAIndicator(closeInd, window)},
			{"RS", indicators.NewRelativeStrengthIndicator(closeInd, window)},
			{"RSI index", indicators.NewRelativeStrengthIndexIndicator(closeInd, window)},
		} {
			for _, idx := range []int{-1, -100} {
				if got := ind.ind.Calculate(idx); !got.IsZero() {
					t.Errorf("%s window %d Calculate(%d) = %v, want 0", ind.name, window, idx, got)
				}
			}
		}
	}
}

func differentialRandomWalk(seed int64, n int) []float64 {
	rng := mrand.New(mrand.NewSource(seed)) //nolint:gosec // deterministic test data
	closes := make([]float64, n)
	price := 100.0
	for i := range closes {
		price += (rng.Float64()*2 - 1) * 3
		if price < 1 {
			price = 1 + rng.Float64()
		}
		closes[i] = price
	}
	return closes
}

func differentialSeries(closes []float64) *series.TimeSeries {
	ts := series.NewTimeSeries()
	for i, c := range closes {
		candle := series.NewCandle(series.NewTimePeriod(time.Unix(int64(i), 0), time.Second))
		candle.OpenPrice = decimal.New(c)
		candle.ClosePrice = decimal.New(c)
		candle.MaxPrice = decimal.New(c)
		candle.MinPrice = decimal.New(c)
		candle.Volume = decimal.New(1000)
		ts.AddCandle(candle)
	}
	return ts
}

func differentialShuffledIndices(seed int64, n int) []int {
	rng := mrand.New(mrand.NewSource(seed)) //nolint:gosec // deterministic test data
	idx := make([]int, n)
	for i := range idx {
		idx[i] = i
	}
	rng.Shuffle(n, func(a, b int) { idx[a], idx[b] = idx[b], idx[a] })
	return idx
}

func differentialAssertClose(t *testing.T, name string, window, index int, got decimal.Decimal, want float64) {
	t.Helper()
	gotFloat := got.Float()
	if math.IsInf(want, 0) || math.IsNaN(want) {
		if gotFloat != want {
			t.Errorf("%s window=%d index=%d: got %v, want %v", name, window, index, gotFloat, want)
		}
		return
	}
	tol := 1e-9 * math.Max(1, math.Abs(want))
	if math.Abs(gotFloat-want) > tol {
		t.Errorf("%s window=%d index=%d: got %v, want %v (tol %g)", name, window, index, gotFloat, want, tol)
	}
}

func differentialRefSMA(closes []float64, window, index int) float64 {
	if window <= 0 {
		window = 1
	}
	if index < window-1 {
		return 0
	}
	sum := 0.0
	for j := index - window + 1; j <= index; j++ {
		sum += closes[j]
	}
	return sum / float64(window)
}

func differentialRefEMA(closes []float64, window, index int) float64 {
	if window <= 0 {
		window = 1
	}
	if index < window-1 {
		return 0
	}
	alpha := 2.0 / float64(window+1)
	value := differentialRefSMA(closes, window, window-1)
	for j := window; j <= index; j++ {
		value = alpha*closes[j] + (1-alpha)*value
	}
	return value
}

func differentialRefMMA(values []float64, window, index int) float64 {
	if window <= 0 {
		window = 1
	}
	if index < window-1 {
		return 0
	}
	sum := 0.0
	for j := 0; j < window; j++ {
		sum += values[j]
	}
	value := sum / float64(window)
	for j := window; j <= index; j++ {
		value += (1.0 / float64(window)) * (values[j] - value)
	}
	return value
}

func differentialRefRSI(closes []float64, window, index int) float64 {
	if window <= 0 {
		window = 1
	}
	if index < window-1 {
		return 0
	}
	gains := make([]float64, len(closes))
	losses := make([]float64, len(closes))
	for j := 1; j < len(closes); j++ {
		delta := closes[j] - closes[j-1]
		if delta > 0 {
			gains[j] = delta
		} else if delta < 0 {
			losses[j] = -delta
		}
	}
	avgGain := differentialRefMMA(gains, window, index)
	avgLoss := differentialRefMMA(losses, window, index)
	var rs float64
	switch {
	case avgLoss == 0 && avgGain == 0:
		rs = 1
	case avgLoss == 0:
		rs = math.Inf(1)
	default:
		rs = avgGain / avgLoss
	}
	return 100 - 100/(1+rs)
}
