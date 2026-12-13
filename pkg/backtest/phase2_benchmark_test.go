package backtest

import (
	"math/rand"
	"testing"
	"time"

	"github.com/irfndi/goflux/pkg/decimal"
	"github.com/irfndi/goflux/pkg/metrics"
)

// Phase 2 regression benchmarks for optimizer / Monte Carlo / event-driven /
// portfolio / walk-forward / analyzer hot paths. See docs/PERFORMANCE.md.

func phase2MCTrades(n int) []Trade {
	rng := rand.New(rand.NewSource(7))
	trades := make([]Trade, n)
	for i := range trades {
		profit := (rng.Float64() - 0.48) * 200
		trades[i] = Trade{
			Profit:        decimal.New(profit),
			ProfitPercent: decimal.New(profit / 10000),
		}
	}
	return trades
}

func BenchmarkPhase2MonteCarloShuffle(b *testing.B) {
	result := BacktestResult{InitialCapital: decimal.New(10000), Trades: phase2MCTrades(200)}
	config := MCSimulationConfig{Simulations: 2000, ConfidenceLevel: 0.95, Method: MCMethodTradeShuffle, Seed: 42}
	mc := NewMonteCarloSimulator(config)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := mc.Run(result); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkPhase2MonteCarloBootstrap(b *testing.B) {
	result := BacktestResult{InitialCapital: decimal.New(10000), Trades: phase2MCTrades(200)}
	config := MCSimulationConfig{Simulations: 2000, ConfidenceLevel: 0.95, Method: MCMethodBootstrap, Seed: 42}
	mc := NewMonteCarloSimulator(config)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := mc.Run(result); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkPhase2PortfolioSimulateLongOnly(b *testing.B) {
	ts := buildBacktestWorkloadSeries(20000)
	signals := make([]int, 20000)
	for i := 0; i < 20000; i++ {
		switch i % 200 {
		case 0:
			signals[i] = 1
		case 100:
			signals[i] = -1
		}
	}
	ps := NewPortfolioSimulator(10000, 0.001, 0.0005)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = ps.SimulateLongOnly(ts, signals)
	}
}

func phase2AnalyzerInputs(nTrades, nEquity int) ([]metrics.Trade, []metrics.EquityPoint) {
	rng := rand.New(rand.NewSource(11))
	trades := make([]metrics.Trade, nTrades)
	equity := 10000.0
	for i := range trades {
		profit := (rng.Float64() - 0.48) * 100
		trades[i] = metrics.Trade{
			Profit:    decimal.New(profit),
			ProfitPct: decimal.New(profit / equity),
			Duration:  rng.Intn(500),
			IsWin:     profit > 0,
		}
	}
	curve := make([]metrics.EquityPoint, nEquity)
	for i := range curve {
		equity += (rng.Float64() - 0.49) * 10
		curve[i] = metrics.EquityPoint{Equity: decimal.New(equity)}
	}
	return trades, curve
}

func phase2FullRegistry() *AnalyzerRegistry {
	reg := NewAnalyzerRegistry()
	reg.Add(&TradeStatsAnalyzer{})
	reg.Add(&DrawdownAnalyzer{})
	reg.Add(&SharpeRatioAnalyzer{})
	reg.Add(&ExpectancyAnalyzer{})
	reg.Add(&ProfitFactorAnalyzer{})
	reg.Add(&AverageTradeDurationAnalyzer{})
	reg.Add(&MaxConsecutiveAnalyzer{})
	reg.Add(&ExpectancyPerTradeAnalyzer{})
	reg.Add(&SystemQualityNumberAnalyzer{})
	reg.Add(&WinLossRatioAnalyzer{})
	reg.Add(&RExpectancyAnalyzer{})
	return reg
}

func BenchmarkPhase2AnalyzerRegistry(b *testing.B) {
	trades, curve := phase2AnalyzerInputs(5000, 20000)
	reg := phase2FullRegistry()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = reg.Run(trades, curve)
	}
}

func BenchmarkPhase2DrawdownAnalyzer(b *testing.B) {
	_, curve := phase2AnalyzerInputs(10, 50000)
	a := &DrawdownAnalyzer{}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = a.Analyze(nil, curve)
	}
}

func BenchmarkPhase2EventDrivenBrokerBars(b *testing.B) {
	candles := benchmarkEventSeries(5000)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		broker := NewSimulatedBroker("TEST", decimal.New(10000))
		edb := NewEventDrivenBacktester()
		edb.Register("TEST", broker, &edBenchStrategy{})
		events := make([]Event, len(candles))
		base := time.Now()
		for i, c := range candles {
			events[i] = Event{Type: EventBar, Timestamp: base.Add(time.Duration(i) * time.Hour), Symbol: "TEST", Data: BarEventData{Candle: c}}
		}
		if _, err := edb.Run(events); err != nil {
			b.Fatal(err)
		}
	}
}

var phase2Sink any

func BenchmarkPhase2OptimizerObjectiveSharpe(b *testing.B) {
	trades := phase2MCTrades(2000)
	result := BacktestResult{Trades: trades}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		phase2Sink = ObjectiveSharpeRatio(result)
	}
}
