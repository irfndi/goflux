package metrics

import (
	"fmt"
	"math"
	"sort"
	"testing"

	"github.com/irfndi/goflux/pkg/decimal"
)

var (
	phase2SinkDecimal decimal.Decimal
	phase2SinkFloat   float64
)

// phase2RNG is a tiny deterministic PRNG (Knuth MMIX LCG) so benchmark and
// golden-test inputs are identical across runs and machines.
type phase2RNG struct{ state uint64 }

func (r *phase2RNG) next() float64 {
	r.state = r.state*6364136223846793005 + 1442695040888963407
	return float64(r.state>>11) / float64(uint64(1)<<53)
}

func phase2Trades(n int) []Trade {
	rng := &phase2RNG{state: 0x123456789}
	trades := make([]Trade, n)
	for i := range trades {
		pct := (rng.next() - 0.48) * 0.03
		trades[i] = Trade{
			Profit:    decimal.New(pct * 100000),
			ProfitPct: decimal.New(pct),
			IsWin:     pct >= 0,
		}
	}
	return trades
}

func phase2EquityCurve(n int) []EquityPoint {
	rng := &phase2RNG{state: 0x987654321}
	points := make([]EquityPoint, n)
	equity := decimal.New(100000)
	peak := equity
	for i := range points {
		equity = equity.Add(decimal.New((rng.next() - 0.495) * 200))
		if equity.GT(peak) {
			peak = equity
		}
		dd := peak.Sub(equity)
		ddPct := decimal.ZERO
		if !peak.IsZero() {
			ddPct = dd.Div(peak)
		}
		points[i] = EquityPoint{Equity: equity, Drawdown: dd, DrawdownPct: ddPct}
	}
	return points
}

func phase2Returns(n int) []decimal.Decimal {
	rng := &phase2RNG{state: 0xabcdef123}
	returns := make([]decimal.Decimal, n)
	for i := range returns {
		returns[i] = decimal.New((rng.next() - 0.49) * 0.04)
	}
	return returns
}

func phase2FloatReturns(n int) []float64 {
	rng := &phase2RNG{state: 0x5555aaaa1234}
	returns := make([]float64, n)
	for i := range returns {
		returns[i] = (rng.next() - 0.49) * 0.08
	}
	return returns
}

func BenchmarkPhase2PerformanceMetricsCalculate(b *testing.B) {
	trades := phase2Trades(5000)
	equityCurve := phase2EquityCurve(50000)
	initial := decimal.New(100000)
	final := equityCurve[len(equityCurve)-1].Equity
	pm := NewPerformanceMetrics()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		pm.Calculate(trades, equityCurve, initial, final, 50000)
	}
	phase2SinkDecimal = pm.SharpeRatio.Add(pm.SortinoRatio).Add(pm.Skewness)
}

func BenchmarkPhase2SharpeSortino(b *testing.B) {
	returns := phase2Returns(50000)
	riskFree := decimal.New(0.02)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		phase2SinkDecimal = SharpeRatio(returns, riskFree).Add(SortinoRatio(returns, riskFree))
	}
}

func BenchmarkPhase2ValueAtRisk(b *testing.B) {
	returns := phase2FloatReturns(100000)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		phase2SinkFloat = ValueAtRisk(returns, 0.95)
	}
}

func BenchmarkPhase2ConditionalValueAtRisk(b *testing.B) {
	returns := phase2FloatReturns(100000)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		phase2SinkFloat = ConditionalValueAtRisk(returns, 0.95)
	}
}

func BenchmarkPhase2ParametricValueAtRisk(b *testing.B) {
	returns := phase2FloatReturns(100000)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		phase2SinkFloat = ParametricValueAtRisk(returns, 0.95)
	}
}

func BenchmarkPhase2MonteCarloValueAtRisk(b *testing.B) {
	returns := phase2FloatReturns(10000)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		phase2SinkFloat = MonteCarloValueAtRisk(returns, 0.95, 20000)
	}
}

// TestPhase2GoldenMetrics pins the exact bit-for-bit output of the metrics
// calculations on a fixed dataset, so optimizations that reorder arithmetic
// are caught. Expected values were captured from the pre-optimization code.
func TestPhase2GoldenMetrics(t *testing.T) {
	trades := phase2Trades(257)
	equityCurve := phase2EquityCurve(1031)
	initial := decimal.New(100000)
	final := equityCurve[len(equityCurve)-1].Equity

	pm := NewPerformanceMetrics()
	pm.Calculate(trades, equityCurve, initial, final, 1031)

	fields := []struct {
		name string
		val  decimal.Decimal
	}{
		{"WinRate", pm.WinRate}, {"TotalProfit", pm.TotalProfit},
		{"GrossProfit", pm.GrossProfit}, {"GrossLoss", pm.GrossLoss},
		{"ProfitFactor", pm.ProfitFactor}, {"AverageWin", pm.AverageWin},
		{"AverageLoss", pm.AverageLoss}, {"AverageTrade", pm.AverageTrade},
		{"AverageWinPct", pm.AverageWinPct}, {"AverageLossPct", pm.AverageLossPct},
		{"MaxDrawdown", pm.MaxDrawdown}, {"MaxDrawdownPct", pm.MaxDrawdownPct},
		{"AvgDrawdown", pm.AvgDrawdown}, {"AvgDrawdownPct", pm.AvgDrawdownPct},
		{"RecoveryFactor", pm.RecoveryFactor}, {"RiskRewardRatio", pm.RiskRewardRatio},
		{"CAGR", pm.CAGR}, {"SharpeRatio", pm.SharpeRatio},
		{"SortinoRatio", pm.SortinoRatio}, {"CalmarRatio", pm.CalmarRatio},
		{"SterlingRatio", pm.SterlingRatio}, {"BurkeRatio", pm.BurkeRatio},
		{"Skewness", pm.Skewness}, {"Kurtosis", pm.Kurtosis},
		{"TotalReturn", pm.TotalReturn}, {"TotalReturnPct", pm.TotalReturnPct},
	}
	expected := map[string]string{
		"WinRate": "0.5408560311284046", "TotalProfit": "33092.68037770475",
		"GrossProfit": "117045.46237495812", "GrossLoss": "83952.78199725329",
		"ProfitFactor": "1.394182057942851", "AverageWin": "842.0536861507778",
		"AverageLoss": "711.4642542140109", "AverageTrade": "128.76529329846207",
		"AverageWinPct": "0.008420536861507774", "AverageLossPct": "-0.007114642542140108",
		"MaxDrawdown": "2197.878112334147", "MaxDrawdownPct": "0.02193634299857647",
		"AvgDrawdown": "1084.630277377036", "AvgDrawdownPct": "0.01082540505454312",
		"RecoveryFactor": "15.056649498438437", "RiskRewardRatio": "1.1835502362392547",
		"CAGR": "-0.007142596958439884", "SharpeRatio": "0.06796051649870141",
		"SortinoRatio": "0.06836697042757331", "CalmarRatio": "-0.32560563804565756",
		"SterlingRatio": "-0.43986634048655976", "BurkeRatio": "0.006850538896557951",
		"Skewness": "-0.046448329867988816", "Kurtosis": "-1.2742517151149577",
		"TotalReturn": "-2004.4177677007974", "TotalReturnPct": "-0.020044177677007974",
	}
	for _, f := range fields {
		if got := f.val.String(); got != expected[f.name] {
			t.Errorf("%s: got %s, want %s", f.name, got, expected[f.name])
		}
	}
	if pm.TotalTrades != 257 || pm.WinningTrades != 139 || pm.LosingTrades != 118 ||
		pm.MaxConsecutiveWins != 9 || pm.MaxConsecutiveLosses != 5 || pm.TradingDays != 1031 {
		t.Errorf("counts mismatch: trades=%d wins=%d losses=%d consecW=%d consecL=%d days=%d",
			pm.TotalTrades, pm.WinningTrades, pm.LosingTrades,
			pm.MaxConsecutiveWins, pm.MaxConsecutiveLosses, pm.TradingDays)
	}

	returns := phase2Returns(511)
	if got := SharpeRatio(returns, decimal.New(0.02)).String(); got != "-27.871169123370482" {
		t.Errorf("SharpeRatio: got %s", got)
	}
	if got := SortinoRatio(returns, decimal.New(0.02)).String(); got != "-28.252392435015242" {
		t.Errorf("SortinoRatio: got %s", got)
	}

	floats := phase2FloatReturns(1023)
	wantVaR := map[float64]uint64{0.90: 0x3f9f9df9e43e3727, 0.95: 0x3fa1e11a149cf803, 0.99: 0x3fa3cbeb5f892889, 0.5: 0x3f18358419d03ae1}
	wantCVaR := map[float64]uint64{0.90: 0x3fa1f1e1c5672244, 0.95: 0x3fa30f1c920b3a23, 0.99: 0x3fa3ebfdc311f7de, 0.5: 0x3f93db586e370f63}
	wantParametric := map[float64]uint64{0.90: 0x3f9daa29e9b1b66a, 0.95: 0x3fa30eb2b431e754, 0.99: 0x3faafbd887121559, 0.5: 0x3f9719a2d58ce965}
	for conf, want := range wantVaR {
		if got := math.Float64bits(ValueAtRisk(floats, conf)); got != want {
			t.Errorf("VaR conf=%v: got %x want %x", conf, got, want)
		}
		if got := math.Float64bits(ConditionalValueAtRisk(floats, conf)); got != wantCVaR[conf] {
			t.Errorf("CVaR conf=%v: got %x want %x", conf, got, wantCVaR[conf])
		}
		if got := math.Float64bits(ParametricValueAtRisk(floats, conf)); got != wantParametric[conf] {
			t.Errorf("ParametricVaR conf=%v: got %x want %x", conf, got, wantParametric[conf])
		}
	}
	// Callers' slices must not be mutated by VaR helpers.
	orig := fmt.Sprintf("%x", math.Float64bits(floats[0]))
	_ = ValueAtRisk(floats, 0.95)
	_ = ConditionalValueAtRisk(floats, 0.95)
	if orig != fmt.Sprintf("%x", math.Float64bits(floats[0])) {
		t.Errorf("input slice mutated")
	}
}

// TestPhase2VaRAdversarial compares the selection-based VaR/CVaR against the
// original copy-and-full-sort reference on adversarial inputs (pre-sorted,
// reverse-sorted, all-equal, duplicate-heavy, NaN/Inf-bearing).
func TestPhase2VaRAdversarial(t *testing.T) {
	asc := make([]float64, 257)
	for i := range asc {
		asc[i] = float64(i) - 128
	}
	desc := make([]float64, len(asc))
	for i, v := range asc {
		desc[len(asc)-1-i] = v
	}
	allEqual := make([]float64, 100)
	for i := range allEqual {
		allEqual[i] = -0.03
	}
	fewValues := make([]float64, 1000)
	rng := &phase2RNG{state: 42}
	for i := range fewValues {
		fewValues[i] = float64(int(rng.next()*5)-2) * 0.01
	}
	cases := map[string][]float64{
		"ascending":  asc,
		"descending": desc,
		"allEqual":   allEqual,
		"fewValues":  fewValues,
		"single":     {-0.05},
		"pair":       {0.02, -0.01},
		"withNaN":    {-0.05, math.NaN(), -0.01, 0.03, -0.02},
		"withInf":    {math.Inf(-1), -0.01, 0.02, math.Inf(1)},
		"zeros":      {0, math.Copysign(0, -1), 0.0, -1, 1},
	}
	referenceVaR := func(returns []float64, confidence float64) float64 {
		sorted := make([]float64, len(returns))
		copy(sorted, returns)
		sort.Float64s(sorted)
		index := int(math.Floor((1 - confidence) * float64(len(sorted))))
		if index < 0 {
			index = 0
		}
		if index >= len(sorted) {
			index = len(sorted) - 1
		}
		return -sorted[index]
	}
	referenceCVaR := func(returns []float64, confidence float64) float64 {
		sorted := make([]float64, len(returns))
		copy(sorted, returns)
		sort.Float64s(sorted)
		limit := int(math.Floor((1 - confidence) * float64(len(sorted))))
		if limit <= 0 {
			return -sorted[0]
		}
		sum := 0.0
		for i := 0; i < limit; i++ {
			sum += sorted[i]
		}
		return -sum / float64(limit)
	}
	sameFloat := func(a, b float64) bool {
		if math.IsNaN(a) && math.IsNaN(b) {
			return true
		}
		// a == b also equates +0 and -0, whose sign bits may legitimately
		// differ between sort and selection orderings of equal zeros.
		return a == b
	}
	for name, input := range cases {
		snapshot := make([]float64, len(input))
		copy(snapshot, input)
		for _, conf := range []float64{0, 0.5, 0.9, 0.95, 0.99, 1, 1.5} {
			if got, want := ValueAtRisk(input, conf), referenceVaR(input, conf); !sameFloat(got, want) {
				t.Errorf("%s VaR conf=%v: got %v want %v", name, conf, got, want)
			}
			if conf >= 0 {
				if got, want := ConditionalValueAtRisk(input, conf), referenceCVaR(input, conf); !sameFloat(got, want) {
					t.Errorf("%s CVaR conf=%v: got %v want %v", name, conf, got, want)
				}
			}
		}
		for i := range input {
			if !sameFloat(input[i], snapshot[i]) {
				t.Fatalf("%s: input mutated at %d", name, i)
			}
		}
	}
}
