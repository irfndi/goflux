package backtest

import (
	"math/rand"
	"testing"
	"time"

	"github.com/irfndi/goflux/pkg/decimal"
	"github.com/irfndi/goflux/pkg/indicators"
	"github.com/irfndi/goflux/pkg/series"
	"github.com/irfndi/goflux/pkg/trading"
)

func buildBacktestWorkloadSeries(n int) *series.TimeSeries {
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

// BenchmarkBacktestSequentialScan measures a full backtest over 20k bars
// with a moving-average crossover strategy evaluated on every bar -- the
// canonical workload. It guards against super-linear behavior in the
// per-bar strategy/indicator path.
func BenchmarkBacktestSequentialScan(b *testing.B) {
	ts := buildBacktestWorkloadSeries(20000)
	config := BacktestConfig{
		InitialCapital: decimal.New(10000),
		PositionSize:   decimal.New(10),
		AllowLong:      true,
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		closeInd := indicators.NewClosePriceIndicator(ts)
		sma := indicators.NewSimpleMovingAverage(closeInd, 50)
		strategy := trading.RuleStrategy{
			UnstablePeriod: 50,
			EntryRule:      trading.NewOverIndicatorRule(closeInd, sma),
			ExitRule:       trading.NewUnderIndicatorRule(closeInd, sma),
		}
		result := NewBacktester(ts, strategy).Run(config)
		if result.TotalTrades < 0 {
			b.Fatal("unreachable")
		}
	}
}

// BenchmarkBacktestCrossRuleScan exercises the cross-rule path (CrossUp /
// CrossDown against an EMA) over a full sequential backtest.
func BenchmarkBacktestCrossRuleScan(b *testing.B) {
	ts := buildBacktestWorkloadSeries(20000)
	config := BacktestConfig{
		InitialCapital: decimal.New(10000),
		PositionSize:   decimal.New(10),
		AllowLong:      true,
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		closeInd := indicators.NewClosePriceIndicator(ts)
		signal := indicators.NewEMAIndicator(closeInd, 10)
		strategy := trading.RuleStrategy{
			UnstablePeriod: 10,
			EntryRule: trading.And(
				trading.NewCrossUpIndicatorRule(signal, closeInd),
				trading.PositionNewRule{},
			),
			ExitRule: trading.And(
				trading.NewCrossDownIndicatorRule(signal, closeInd),
				trading.PositionOpenRule{},
			),
		}
		result := NewBacktester(ts, strategy).Run(config)
		if result.TotalTrades < 0 {
			b.Fatal("unreachable")
		}
	}
}
