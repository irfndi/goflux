package indicators

import (
	"math/rand"
	"testing"
	"time"

	"github.com/irfndi/goflux/pkg/decimal"
	"github.com/irfndi/goflux/pkg/series"
)

// Wave-2 sequential-scan benchmarks: fresh instance scanning the shared
// 20k-bar workload series (buildWorkloadSeries(20000)) once per iteration,
// mirroring benchmarkScan in workload_benchmarks_test.go.

func BenchmarkWorkloadADXScan(b *testing.B) {
	benchmarkScan(b, func() Indicator {
		return NewADXIndicator(workloadSeries, 14)
	})
}

func BenchmarkWorkloadUltimateOscillatorScan(b *testing.B) {
	benchmarkScan(b, func() Indicator {
		return NewUltimateOscillatorIndicator(workloadSeries, 7, 14, 28)
	})
}

func BenchmarkWorkloadMFIScan(b *testing.B) {
	benchmarkScan(b, func() Indicator {
		return NewMFIIndicator(workloadSeries, 14)
	})
}

func BenchmarkWorkloadChaikinMoneyFlowScan(b *testing.B) {
	benchmarkScan(b, func() Indicator {
		return NewChaikinMoneyFlowIndicator(workloadSeries, 20)
	})
}

func BenchmarkWorkloadLinearRegressionScan(b *testing.B) {
	benchmarkScan(b, func() Indicator {
		return NewLinearRegressionIndicator(NewClosePriceIndicator(workloadSeries), 20)
	})
}

// TestWave2FlatSeriesBackwardConsistency exercises the zero-range /
// zero-volume edge cases (zero true-range sums, zero money flows, zero
// volume) under descending and shuffled access against an ascending
// reference, plus repeated queries at the warmup boundary.
func TestWave2FlatSeriesBackwardConsistency(t *testing.T) {
	ts := series.NewTimeSeries()
	for i := 0; i < 200; i++ {
		candle := series.NewCandle(series.NewTimePeriod(time.Unix(int64(i*60), 0), time.Minute))
		candle.OpenPrice = decimal.New(100)
		candle.ClosePrice = decimal.New(100)
		candle.MaxPrice = decimal.New(100)
		candle.MinPrice = decimal.New(100)
		candle.Volume = decimal.ZERO
		ts.AddCandle(candle)
	}
	n := ts.Length()
	closeInd := NewClosePriceIndicator(ts)

	cases := []struct {
		name    string
		factory func() Indicator
	}{
		{"UltimateOscillator", func() Indicator { return NewUltimateOscillatorIndicator(ts, 7, 14, 28) }},
		{"MFI", func() Indicator { return NewMFIIndicator(ts, 14) }},
		{"ChaikinMoneyFlow", func() Indicator { return NewChaikinMoneyFlowIndicator(ts, 20) }},
		{"LinearRegression", func() Indicator { return NewLinearRegressionIndicator(closeInd, 20) }},
		{"LinearRegressionStdErr", func() Indicator { return NewStandardErrorIndicator(closeInd, 20) }},
		{"ADX", func() Indicator { return NewADXIndicator(ts, 14) }},
	}

	rng := rand.New(rand.NewSource(3)) //nolint:gosec // deterministic test shuffle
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
				t.Fatalf("%s flat descending at %d: got %v want %v", tc.name, i, got, want[i])
			}
			// Repeated query at the same index must be stable.
			if got := subject.Calculate(i).Float(); !approxEqualFloat(got, want[i]) {
				t.Fatalf("%s flat repeat at %d: got %v want %v", tc.name, i, got, want[i])
			}
		}
		for _, i := range perm {
			if got := subject.Calculate(i).Float(); !approxEqualFloat(got, want[i]) {
				t.Fatalf("%s flat shuffled at %d: got %v want %v", tc.name, i, got, want[i])
			}
		}
	}
}
