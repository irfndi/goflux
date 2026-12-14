package indicators

import (
	"math/rand"
	"testing"
	"time"

	"github.com/irfndi/goflux/pkg/decimal"
	"github.com/irfndi/goflux/pkg/series"
)

// workloadSeries is a deterministic 20k-bar series for sequential-scan
// benchmarks. Sizes above the historical 10k cache cap are used on purpose:
// several indicators used to degrade to O(n^2) beyond that point, and these
// benchmarks exist to catch any return to super-linear scan behavior.
var workloadSeries = buildWorkloadSeries(20000)

func buildWorkloadSeries(n int) *series.TimeSeries {
	rng := rand.New(rand.NewSource(42))
	ts := series.NewTimeSeries()
	price := 100.0
	for i := 0; i < n; i++ {
		price += (rng.Float64() - 0.5) * 2
		if price < 1 {
			price = 1 + rng.Float64()
		}
		candle := series.NewCandle(series.NewTimePeriod(time.Unix(int64(i*60), 0), time.Minute))
		candle.OpenPrice = decimal.New(price)
		candle.ClosePrice = decimal.New(price)
		candle.MaxPrice = decimal.New(price + rng.Float64())
		candle.MinPrice = decimal.New(price - rng.Float64())
		candle.Volume = decimal.New(100 + rng.Float64()*1000)
		ts.AddCandle(candle)
	}
	return ts
}

// benchmarkScan measures a fresh indicator scanning the whole series once,
// which is the backtest/analysis pattern these benchmarks guard.
func benchmarkScan(b *testing.B, factory func() Indicator) {
	b.Helper()
	n := workloadSeries.Length()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ind := factory()
		sum := decimal.ZERO
		for j := 0; j < n; j++ {
			sum = sum.Add(ind.Calculate(j))
		}
		benchmarkResult = sum
	}
}

func BenchmarkWorkloadSMA200Scan(b *testing.B) {
	benchmarkScan(b, func() Indicator {
		return NewSimpleMovingAverage(NewClosePriceIndicator(workloadSeries), 200)
	})
}

func BenchmarkWorkloadEMAScan(b *testing.B) {
	benchmarkScan(b, func() Indicator {
		return NewEMAIndicator(NewClosePriceIndicator(workloadSeries), 26)
	})
}

func BenchmarkWorkloadRSIScan(b *testing.B) {
	benchmarkScan(b, func() Indicator {
		return NewRelativeStrengthIndexIndicator(NewClosePriceIndicator(workloadSeries), 14)
	})
}

func BenchmarkWorkloadMACDScan(b *testing.B) {
	benchmarkScan(b, func() Indicator {
		return NewMACDIndicator(NewClosePriceIndicator(workloadSeries), 12, 26)
	})
}

func BenchmarkWorkloadBollingerScan(b *testing.B) {
	benchmarkScan(b, func() Indicator {
		return NewBollingerUpperBandIndicator(NewClosePriceIndicator(workloadSeries), 20, 2.0)
	})
}

func BenchmarkWorkloadATRScan(b *testing.B) {
	benchmarkScan(b, func() Indicator {
		return NewAverageTrueRangeIndicator(workloadSeries, 14)
	})
}

func BenchmarkWorkloadStochasticScan(b *testing.B) {
	benchmarkScan(b, func() Indicator {
		return NewFastStochasticIndicator(workloadSeries, 14)
	})
}

func BenchmarkWorkloadVWAPScan(b *testing.B) {
	benchmarkScan(b, func() Indicator {
		return NewVWAPIndicator(workloadSeries)
	})
}

func BenchmarkWorkloadDonchianScan(b *testing.B) {
	benchmarkScan(b, func() Indicator {
		return NewDonchianUpperBandIndicator(workloadSeries, 20)
	})
}

func BenchmarkWorkloadMaximumScan(b *testing.B) {
	benchmarkScan(b, func() Indicator {
		return NewMaximumValueIndicator(NewClosePriceIndicator(workloadSeries), 200)
	})
}

func BenchmarkWorkloadVarianceScan(b *testing.B) {
	benchmarkScan(b, func() Indicator {
		return NewVarianceIndicator(NewClosePriceIndicator(workloadSeries))
	})
}
