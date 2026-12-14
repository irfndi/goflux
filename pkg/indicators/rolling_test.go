package indicators

import (
	"math"
	"math/rand"
	"sync"
	"testing"

	"github.com/irfndi/goflux/pkg/decimal"
)

func approxEqualFloat(a, b float64) bool {
	if a == b {
		return true
	}
	diff := math.Abs(a - b)
	scale := math.Max(1, math.Max(math.Abs(a), math.Abs(b)))
	return diff/scale < 1e-9
}

// TestRollingIndicatorsMatchNaiveReference verifies the O(1) rolling
// implementations produce the same values as naive per-index recomputation,
// under sequential, descending, and shuffled access patterns.
func TestRollingIndicatorsMatchNaiveReference(t *testing.T) {
	ts := buildWorkloadSeries(2000)
	n := ts.Length()
	closeInd := NewClosePriceIndicator(ts)

	naiveWindow := func(index, window int) []float64 {
		vals := make([]float64, 0, window)
		for i := index - window + 1; i <= index; i++ {
			vals = append(vals, closeInd.Calculate(i).Float())
		}
		return vals
	}

	check := func(name string, ind Indicator, reference func(index int) float64, window int) {
		t.Helper()
		// Sequential ascending.
		for i := 0; i < n; i++ {
			got := ind.Calculate(i).Float()
			want := reference(i)
			if i >= window-1 && !approxEqualFloat(got, want) {
				t.Fatalf("%s ascending at %d: got %v want %v", name, i, got, want)
			}
		}
		// Descending from the end.
		for i := n - 1; i >= 0; i-- {
			got := ind.Calculate(i).Float()
			want := reference(i)
			if i >= window-1 && !approxEqualFloat(got, want) {
				t.Fatalf("%s descending at %d: got %v want %v", name, i, got, want)
			}
		}
		// Shuffled random access.
		rng := rand.New(rand.NewSource(7)) //nolint:gosec // deterministic test shuffle
		for _, i := range rng.Perm(n) {
			got := ind.Calculate(i).Float()
			want := reference(i)
			if i >= window-1 && !approxEqualFloat(got, want) {
				t.Fatalf("%s shuffled at %d: got %v want %v", name, i, got, want)
			}
		}
	}

	check("SMA", NewSimpleMovingAverage(closeInd, 20), func(index int) float64 {
		vals := naiveWindow(index, 20)
		sum := 0.0
		for _, v := range vals {
			sum += v
		}
		return sum / 20
	}, 20)

	check("Max", NewMaximumValueIndicator(closeInd, 50), func(index int) float64 {
		best := math.Inf(-1)
		for _, v := range naiveWindow(index, 50) {
			if v > best {
				best = v
			}
		}
		return best
	}, 50)

	check("Min", NewMinimumValueIndicator(closeInd, 50), func(index int) float64 {
		best := math.Inf(1)
		for _, v := range naiveWindow(index, 50) {
			if v < best {
				best = v
			}
		}
		return best
	}, 50)

	check("WindowedStdDev", NewWindowedStandardDeviationIndicator(closeInd, 20), func(index int) float64 {
		start := index - 19
		if start < 0 {
			start = 0
		}
		count := index - start + 1
		mean := 0.0
		if index >= 19 {
			mean = 0
			for _, v := range naiveWindow(index, 20) {
				mean += v
			}
			mean /= 20
		}
		variance := 0.0
		for i := start; i <= index; i++ {
			d := closeInd.Calculate(i).Float() - mean
			variance += d * d
		}
		return math.Sqrt(variance / float64(count))
	}, 20)
}

func TestVarianceMatchesNaiveTwoPass(t *testing.T) {
	ts := buildWorkloadSeries(500)
	ind := NewVarianceIndicator(NewClosePriceIndicator(ts))
	for i := 1; i < ts.Length(); i++ {
		got := ind.Calculate(i).Float()
		mean := 0.0
		for j := 0; j <= i; j++ {
			mean += ts.Candles[j].ClosePrice.Float()
		}
		mean /= float64(i + 1)
		variance := 0.0
		for j := 0; j <= i; j++ {
			d := ts.Candles[j].ClosePrice.Float() - mean
			variance += d * d
		}
		variance /= float64(i + 1)
		if !approxEqualFloat(got, variance) {
			t.Fatalf("variance at %d: got %v want %v", i, got, variance)
		}
	}
	// Backward access must remain correct.
	for i := ts.Length() - 1; i >= 1; i-- {
		_ = ind.Calculate(i)
	}
}

func TestSmootherBackwardConsistency(t *testing.T) {
	ts := buildWorkloadSeries(5000)
	ema := NewEMAIndicator(NewClosePriceIndicator(ts), 20)
	vals := make([]decimal.Decimal, ts.Length())
	for i := range vals {
		vals[i] = ema.Calculate(i)
	}
	// Every backward/repeat query must reproduce the sequential value.
	for i := ts.Length() - 1; i >= 0; i-- {
		if got := ema.Calculate(i); !got.EQ(vals[i]) {
			t.Fatalf("EMA backward at %d: got %v want %v", i, got, vals[i])
		}
	}
	for _, i := range []int{4999, 0, 2500, 19, 20, 4999, 100} {
		if got := ema.Calculate(i); !got.EQ(vals[i]) {
			t.Fatalf("EMA random at %d: got %v want %v", i, got, vals[i])
		}
	}
}

// TestBackwardAccessMatchesSequentialReference exercises descending and
// shuffled access on a second instance of each indicator and compares
// against values from a fresh instance queried strictly ascending. This
// guards the backward-step (pushFront) paths that ascending-only tests
// never reach.
func TestBackwardAccessMatchesSequentialReference(t *testing.T) {
	ts := buildWorkloadSeries(2000)
	n := ts.Length()
	closeInd := NewClosePriceIndicator(ts)

	cases := []struct {
		name    string
		factory func() Indicator
	}{
		{"SMA", func() Indicator { return NewSimpleMovingAverage(closeInd, 20) }},
		{"EMA", func() Indicator { return NewEMAIndicator(closeInd, 20) }},
		{"MMA", func() Indicator { return NewMMAIndicator(closeInd, 20) }},
		{"RMA", func() Indicator { return NewRMAIndicator(closeInd, 20) }},
		{"RSI", func() Indicator { return NewRelativeStrengthIndexIndicator(closeInd, 14) }},
		{"MACD", func() Indicator { return NewMACDIndicator(closeInd, 12, 26) }},
		{"Bollinger", func() Indicator { return NewBollingerUpperBandIndicator(closeInd, 20, 2.0) }},
		{"WindowedStdDev", func() Indicator { return NewWindowedStandardDeviationIndicator(closeInd, 20) }},
		{"MeanDeviation", func() Indicator { return NewMeanDeviationIndicator(closeInd, 20) }},
		{"Variance", func() Indicator { return NewVarianceIndicator(closeInd) }},
		{"Maximum", func() Indicator { return NewMaximumValueIndicator(closeInd, 50) }},
		{"Minimum", func() Indicator { return NewMinimumValueIndicator(closeInd, 50) }},
		{"ATR", func() Indicator { return NewAverageTrueRangeIndicator(ts, 14) }},
		{"VWAP", func() Indicator { return NewVWAPIndicator(ts) }},
		{"WindowedVWAP", func() Indicator { return NewWindowedVWAPIndicator(ts, 20) }},
		{"Vortex", func() Indicator { return NewVortexIndicator(ts, 14) }},
		{"WilliamsR", func() Indicator { return NewWilliamsRIndicator(ts, 14) }},
		{"DonchianUpper", func() Indicator { return NewDonchianUpperBandIndicator(ts, 20) }},
		{"DonchianLower", func() Indicator { return NewDonchianLowerBandIndicator(ts, 20) }},
		{"Stochastic", func() Indicator { return NewFastStochasticIndicator(ts, 14) }},
		{"CCI", func() Indicator { return NewCCIIndicator(ts, 20) }},
		{"WMA", func() Indicator { return NewWMAIndicator(closeInd, 20) }},
		{"HullMA", func() Indicator { return NewHMAIndicator(closeInd, 16) }},
		{"CMO", func() Indicator { return NewChandeMomentumOscillatorIndicator(closeInd, 14) }},
		{"VIDYA", func() Indicator { return NewVIDYAIndicator(closeInd, 14) }},
		{"CumulativeGains", func() Indicator { return NewCumulativeGainsIndicator(closeInd, 14) }},
		{"CumulativeLosses", func() Indicator { return NewCumulativeLossesIndicator(closeInd, 14) }},
		{"ChandelierLong", func() Indicator { return NewChandelierExitLong(ts, 22, 22, 3.0) }},
		{"Ichimoku", func() Indicator { return NewIchimokuIndicator(ts) }},
		{"ADX", func() Indicator { return NewADXIndicator(ts, 14) }},
		{"UltimateOscillator", func() Indicator { return NewUltimateOscillatorIndicator(ts, 7, 14, 28) }},
		{"MFI", func() Indicator { return NewMFIIndicator(ts, 14) }},
		{"ChaikinMoneyFlow", func() Indicator { return NewChaikinMoneyFlowIndicator(ts, 20) }},
		{"LinearRegression", func() Indicator { return NewLinearRegressionIndicator(closeInd, 20) }},
		{"LinearRegressionSlope", func() Indicator { return NewLinearRegressionSlopeIndicator(closeInd, 20) }},
		{"LinearRegressionStdErr", func() Indicator { return NewStandardErrorIndicator(closeInd, 20) }},
		{"KeltnerUpper", func() Indicator { return NewKeltnerChannelUpperIndicator(ts, 20) }},
		{"KeltnerLower", func() Indicator { return NewKeltnerChannelLowerIndicator(ts, 20) }},
		{"SuperTrend", func() Indicator { return NewSuperTrendIndicator(ts, 10, 3.0) }},
		{"ParabolicSAR", func() Indicator { return NewParabolicSARIndicator(ts) }},
	}

	rng := rand.New(rand.NewSource(11)) //nolint:gosec // deterministic test shuffle
	perm := rng.Perm(n)

	for _, tc := range cases {
		reference := tc.factory()
		want := make([]float64, n)
		for i := 0; i < n; i++ {
			want[i] = reference.Calculate(i).Float()
		}

		subject := tc.factory()
		for i := n - 1; i >= 0; i-- {
			if got := subject.Calculate(i).Float(); !approxEqualFloat(got, want[i]) {
				t.Fatalf("%s descending at %d: got %v want %v", tc.name, i, got, want[i])
			}
		}
		for _, i := range perm {
			if got := subject.Calculate(i).Float(); !approxEqualFloat(got, want[i]) {
				t.Fatalf("%s shuffled at %d: got %v want %v", tc.name, i, got, want[i])
			}
		}
	}
}

func TestRollingIndicatorsConcurrentAccess(t *testing.T) {
	ts := buildWorkloadSeries(1000)
	closeInd := NewClosePriceIndicator(ts)
	inds := []Indicator{
		closeInd,
		NewSimpleMovingAverage(closeInd, 20),
		NewEMAIndicator(closeInd, 20),
		NewRelativeStrengthIndexIndicator(closeInd, 14),
		NewMaximumValueIndicator(closeInd, 30),
		NewWindowedStandardDeviationIndicator(closeInd, 20),
		NewVarianceIndicator(closeInd),
		NewVWAPIndicator(ts),
		NewAverageTrueRangeIndicator(ts, 14),
		NewFastStochasticIndicator(ts, 14),
	}

	var wg sync.WaitGroup
	for _, ind := range inds {
		ind := ind
		for g := 0; g < 4; g++ {
			wg.Add(1)
			go func(g int) {
				defer wg.Done()
				for i := 0; i < ts.Length(); i++ {
					idx := i
					if g%2 == 1 {
						idx = ts.Length() - 1 - i
					}
					_ = ind.Calculate(idx)
				}
			}(g)
		}
	}
	wg.Wait()
}
