package trading_test

import (
	"math"
	"math/rand"
	"testing"
	"time"

	"github.com/irfndi/goflux/pkg/decimal"
	"github.com/irfndi/goflux/pkg/indicators"
	"github.com/irfndi/goflux/pkg/series"
	"github.com/irfndi/goflux/pkg/trading"
)

var phase2SinkBool bool
var phase2SinkDecimal decimal.Decimal

func phase2MakeSeries(n int, seed int64) *series.TimeSeries {
	rng := rand.New(rand.NewSource(seed))
	ts := series.NewTimeSeries()
	price := 100.0
	for i := 0; i < n; i++ {
		price += (rng.Float64() - 0.48) * 2
		if price < 1 {
			price = 1
		}
		closePx := math.Round(price*100) / 100
		candle := series.NewCandle(series.NewTimePeriod(time.Unix(int64(i), 0), time.Second))
		candle.OpenPrice = decimal.New(closePx)
		candle.ClosePrice = decimal.New(closePx)
		candle.MaxPrice = decimal.New(closePx + 0.5)
		candle.MinPrice = decimal.New(closePx - 0.5)
		candle.Volume = decimal.New(1000)
		ts.AddCandle(candle)
	}
	return ts
}

func phase2MakeRecordWithTrades(pairs int) *trading.TradingRecord {
	record := trading.NewTradingRecord()
	for i := 0; i < pairs; i++ {
		record.Operate(trading.Order{Side: trading.BUY, Amount: decimal.New(10), Price: decimal.New(100)})
		exit := 99.0
		if i%3 == 0 {
			exit = 101
		}
		record.Operate(trading.Order{Side: trading.SELL, Amount: decimal.New(10), Price: decimal.New(exit)})
	}
	return record
}

func phase2MakeOpenRecord(entryTime time.Time) *trading.TradingRecord {
	record := trading.NewTradingRecord()
	record.Operate(trading.Order{
		Side:          trading.BUY,
		Amount:        decimal.New(10),
		Price:         decimal.New(100),
		ExecutionTime: entryTime,
	})
	return record
}

func BenchmarkPhase2BullishDivergenceSequential(b *testing.B) {
	ts := phase2MakeSeries(20000, 1)
	rule := trading.NewRSIBullishDivergenceRule(ts, 14)
	b.ResetTimer()
	for n := 0; n < b.N; n++ {
		count := 0
		for i := 14; i < 20000; i++ {
			if rule.IsSatisfied(i, nil) {
				count++
			}
		}
		if count > 0 {
			phase2SinkBool = true
		}
	}
}

func BenchmarkPhase2MACDDivergenceSequential(b *testing.B) {
	ts := phase2MakeSeries(20000, 2)
	rule := trading.NewMACDBearishDivergenceRule(ts, 20)
	b.ResetTimer()
	for n := 0; n < b.N; n++ {
		count := 0
		for i := 20; i < 20000; i++ {
			if rule.IsSatisfied(i, nil) {
				count++
			}
		}
		if count > 0 {
			phase2SinkBool = true
		}
	}
}

func BenchmarkPhase2TrailingStopSequential(b *testing.B) {
	ts := phase2MakeSeries(4000, 3)
	record := phase2MakeOpenRecord(time.Unix(1, 0))
	rule := trading.NewTrailingStopLossRule(ts, -0.05)
	b.ResetTimer()
	for n := 0; n < b.N; n++ {
		for i := 0; i < 4000; i++ {
			phase2SinkBool = rule.IsSatisfied(i, record)
		}
	}
}

func BenchmarkPhase2TrailingTakeProfitSequential(b *testing.B) {
	ts := phase2MakeSeries(4000, 4)
	record := phase2MakeOpenRecord(time.Unix(1, 0))
	rule := trading.NewTrailingTakeProfitRule(ts, 0.10, 0.05)
	b.ResetTimer()
	for n := 0; n < b.N; n++ {
		for i := 0; i < 4000; i++ {
			phase2SinkBool = rule.IsSatisfied(i, record)
		}
	}
}

func BenchmarkPhase2DrawdownProtection(b *testing.B) {
	record := phase2MakeRecordWithTrades(2000)
	rule := trading.NewDrawdownProtectionRule(0.5)
	_ = rule.IsSatisfied(0, record) // warm incremental state
	b.ResetTimer()
	for n := 0; n < b.N; n++ {
		phase2SinkBool = rule.IsSatisfied(0, record)
	}
}

func BenchmarkPhase2MaxLoss(b *testing.B) {
	record := phase2MakeRecordWithTrades(2000)
	rule := trading.NewMaxLossRule(0.5)
	_ = rule.IsSatisfied(0, record) // warm incremental state
	b.ResetTimer()
	for n := 0; n < b.N; n++ {
		phase2SinkBool = rule.IsSatisfied(0, record)
	}
}

func BenchmarkPhase2DailyLossLimit(b *testing.B) {
	record := phase2MakeRecordWithTrades(2000)
	rule := trading.NewDailyLossLimitRule(500)
	b.ResetTimer()
	for n := 0; n < b.N; n++ {
		phase2SinkBool = rule.IsSatisfied(0, record)
	}
}

func BenchmarkPhase2IncreaseRuleClose(b *testing.B) {
	ts := phase2MakeSeries(20000, 5)
	rule := trading.IncreaseRule{Indicator: indicators.NewClosePriceIndicator(ts)}
	b.ResetTimer()
	for n := 0; n < b.N; n++ {
		count := 0
		for i := 1; i < 20000; i++ {
			if rule.IsSatisfied(i, nil) {
				count++
			}
		}
		if count > 0 {
			phase2SinkBool = true
		}
	}
}

func BenchmarkPhase2CanonicalSizer(b *testing.B) {
	sizer := trading.NewCanonicalSizer()
	config := trading.PositionSizingConfig{
		Capital:      decimal.New(10000),
		CurrentPrice: decimal.New(100),
		StopLoss:     decimal.New(95),
		RiskPerTrade: decimal.New(0.02),
		ATR:          decimal.New(2),
		Volatility:   decimal.New(0.02),
	}
	b.ResetTimer()
	for n := 0; n < b.N; n++ {
		phase2SinkDecimal = sizer.CalculateSize(config)
	}
}
