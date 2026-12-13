package backtest

import (
	"bufio"
	"math"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/irfndi/goflux/pkg/decimal"
	"github.com/irfndi/goflux/pkg/indicators"
	"github.com/irfndi/goflux/pkg/series"
	"github.com/irfndi/goflux/pkg/trading"
)

// Bug caught by TestE2EFixtureSMACrossoverBacktest: wiring regressions in
// the full pipeline (CSV loader -> close-price/SMA indicators -> strategy
// -> backtester accounting) that inline synthetic unit tests with loose
// assertions miss: slippage applied in the wrong direction, commission
// double-counted or skipped on the forced final exit, positions left open
// at the end, or trade P&L computed from the wrong prices. Expected values
// in testdata/e2e_golden.txt are hand-derived from the fixture (see the
// comment in that file), not snapshot from the implementation.
func TestE2EFixtureSMACrossoverBacktest(t *testing.T) {
	golden := e2eLoadGolden(t, "testdata/e2e_golden.txt")

	file, err := os.Open("testdata/e2e_series.csv")
	if err != nil {
		t.Fatalf("open fixture: %v", err)
	}
	defer func() {
		if closeErr := file.Close(); closeErr != nil {
			t.Errorf("close fixture: %v", closeErr)
		}
	}()

	ts, err := series.LoadCSV(file, series.NewCSVConfig())
	if err != nil {
		t.Fatalf("LoadCSV fixture: %v", err)
	}
	if got, want := ts.Length(), e2eGoldenInt(t, golden, "candles"); got != want {
		t.Fatalf("fixture candles = %d, want %d", got, want)
	}
	e2eAssertDecimal(t, "first_close", ts.Candles[0].ClosePrice, e2eGoldenFloat(t, golden, "first_close"))
	e2eAssertDecimal(t, "last_close", ts.Candles[ts.Length()-1].ClosePrice, e2eGoldenFloat(t, golden, "last_close"))

	closeInd := indicators.NewClosePriceIndicator(ts)
	strategy := &e2eSMAcrossStrategy{
		fast: indicators.NewSimpleMovingAverage(closeInd, 2),
		slow: indicators.NewSimpleMovingAverage(closeInd, 4),
	}
	config := BacktestConfig{
		InitialCapital: decimal.NewFromString(golden["initial_capital"]),
		PositionSize:   decimal.NewFromString(golden["position_size"]),
		Commission:     decimal.NewFromString(golden["commission"]),
		Slippage:       decimal.NewFromString(golden["slippage"]),
		AllowLong:      true,
		AllowShort:     false,
	}

	result := NewBacktester(ts, strategy).Run(config)

	if result.TotalTrades != e2eGoldenInt(t, golden, "total_trades") {
		t.Fatalf("total_trades = %d, want %d (trades=%+v)", result.TotalTrades, e2eGoldenInt(t, golden, "total_trades"), result.Trades)
	}
	if result.WinningTrades != e2eGoldenInt(t, golden, "winning_trades") {
		t.Errorf("winning_trades = %d, want %d", result.WinningTrades, e2eGoldenInt(t, golden, "winning_trades"))
	}
	if result.LosingTrades != e2eGoldenInt(t, golden, "losing_trades") {
		t.Errorf("losing_trades = %d, want %d", result.LosingTrades, e2eGoldenInt(t, golden, "losing_trades"))
	}
	for i, trade := range result.Trades {
		prefix := "trade" + strconv.Itoa(i+1) + "_"
		if trade.Direction != "long" {
			t.Errorf("%s direction = %q, want long", prefix, trade.Direction)
		}
		if trade.EntryTime != e2eGoldenInt(t, golden, prefix+"entry_index") {
			t.Errorf("%s entry_index = %d, want %d", prefix, trade.EntryTime, e2eGoldenInt(t, golden, prefix+"entry_index"))
		}
		if trade.ExitTime != e2eGoldenInt(t, golden, prefix+"exit_index") {
			t.Errorf("%s exit_index = %d, want %d", prefix, trade.ExitTime, e2eGoldenInt(t, golden, prefix+"exit_index"))
		}
		if trade.Duration != e2eGoldenInt(t, golden, prefix+"duration") {
			t.Errorf("%s duration = %d, want %d", prefix, trade.Duration, e2eGoldenInt(t, golden, prefix+"duration"))
		}
		e2eAssertDecimal(t, prefix+"entry_price", trade.EntryPrice, e2eGoldenFloat(t, golden, prefix+"entry_price"))
		e2eAssertDecimal(t, prefix+"exit_price", trade.ExitPrice, e2eGoldenFloat(t, golden, prefix+"exit_price"))
		e2eAssertDecimal(t, prefix+"quantity", trade.Quantity, e2eGoldenFloat(t, golden, prefix+"quantity"))
		e2eAssertDecimal(t, prefix+"profit", trade.Profit, e2eGoldenFloat(t, golden, prefix+"profit"))
		e2eAssertDecimal(t, prefix+"profit_percent", trade.ProfitPercent, e2eGoldenFloat(t, golden, prefix+"profit_percent"))
	}
	e2eAssertDecimal(t, "gross_profit", result.GrossProfit, e2eGoldenFloat(t, golden, "gross_profit"))
	e2eAssertDecimal(t, "gross_loss", result.GrossLoss, e2eGoldenFloat(t, golden, "gross_loss"))
	e2eAssertDecimal(t, "total_profit", result.TotalProfit, e2eGoldenFloat(t, golden, "total_profit"))
	e2eAssertDecimal(t, "net_profit", result.NetProfit, e2eGoldenFloat(t, golden, "net_profit"))
	e2eAssertDecimal(t, "final_equity", result.FinalEquity, e2eGoldenFloat(t, golden, "final_equity"))
	e2eAssertDecimal(t, "win_rate", result.WinRate, e2eGoldenFloat(t, golden, "win_rate"))
	e2eAssertDecimal(t, "profit_factor", result.ProfitFactor, e2eGoldenFloat(t, golden, "profit_factor"))
	e2eAssertDecimal(t, "average_trade", result.AverageTrade, e2eGoldenFloat(t, golden, "average_trade"))

	// A deterministic fixture must give identical results on a rerun;
	// this catches wall-clock or map-iteration dependence in the pipeline.
	rerun := NewBacktester(ts, strategy).Run(config)
	if rerun.FinalEquity.Cmp(result.FinalEquity) != 0 || rerun.TotalTrades != result.TotalTrades {
		t.Errorf("rerun differs: final_equity %s vs %s, trades %d vs %d",
			rerun.FinalEquity, result.FinalEquity, rerun.TotalTrades, result.TotalTrades)
	}
}

// e2eSMAcrossStrategy enters long when the fast SMA is above the slow SMA
// while flat, and exits when it crosses back below while open. The index
// guard skips warmup bars before the slow SMA is meaningful.
type e2eSMAcrossStrategy struct {
	fast indicators.Indicator
	slow indicators.Indicator
}

func (s *e2eSMAcrossStrategy) ShouldEnter(index int, record *trading.TradingRecord) bool {
	return index >= 4 && record.CurrentPosition().IsNew() && s.fast.Calculate(index).GT(s.slow.Calculate(index))
}

func (s *e2eSMAcrossStrategy) ShouldExit(index int, record *trading.TradingRecord) bool {
	return record.CurrentPosition().IsOpen() && s.fast.Calculate(index).LT(s.slow.Calculate(index))
}

func e2eLoadGolden(t *testing.T, path string) map[string]string {
	t.Helper()
	file, err := os.Open(path)
	if err != nil {
		t.Fatalf("open golden file: %v", err)
	}
	defer func() {
		if closeErr := file.Close(); closeErr != nil {
			t.Errorf("close golden file: %v", closeErr)
		}
	}()

	values := make(map[string]string)
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			t.Fatalf("golden line %q is not key=value", line)
		}
		values[strings.TrimSpace(key)] = strings.TrimSpace(value)
	}
	if err := scanner.Err(); err != nil {
		t.Fatalf("read golden file: %v", err)
	}
	return values
}

func e2eGoldenFloat(t *testing.T, golden map[string]string, key string) float64 {
	t.Helper()
	raw, ok := golden[key]
	if !ok {
		t.Fatalf("golden file missing key %q", key)
	}
	value, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		t.Fatalf("golden key %q value %q: %v", key, raw, err)
	}
	return value
}

func e2eGoldenInt(t *testing.T, golden map[string]string, key string) int {
	t.Helper()
	return int(e2eGoldenFloat(t, golden, key))
}

func e2eAssertDecimal(t *testing.T, label string, got decimal.Decimal, want float64) {
	t.Helper()
	if math.Abs(got.Float()-want) > 1e-9*math.Max(1, math.Abs(want)) {
		t.Errorf("%s = %v (%f), want %v", label, got, got.Float(), want)
	}
}
