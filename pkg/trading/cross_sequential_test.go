package trading

import (
	"testing"
	"time"

	"github.com/irfndi/goflux/pkg/decimal"
	"github.com/irfndi/goflux/pkg/indicators"
	"github.com/irfndi/goflux/pkg/series"
	"github.com/irfndi/goflux/pkg/testutils"
)

// legacyCrossUp replicates the historical backward-scan semantics directly,
// as an oracle for the incremental crossRule implementation.
func legacyCrossUp(upper, lower indicators.Indicator, index int) bool {
	if index == 0 {
		return false
	}
	cmpAt := func(i int) int { return lower.Calculate(i).Cmp(upper.Calculate(i)) }
	if c := cmpAt(index); c == 0 || c == 1 {
		for i := index; i >= 0; i-- {
			if c := cmpAt(i); c == 0 || c == -1 {
				return true
			}
		}
	}
	return false
}

func TestCrossRuleSequentialMatchesLegacyWithGaps(t *testing.T) {
	ts := testutils.RandomTimeSeries(500)
	closeInd := indicators.NewClosePriceIndicator(ts)
	ema := indicators.NewEMAIndicator(closeInd, 10)

	rule := NewCrossUpIndicatorRule(ema, closeInd)
	record := NewTradingRecord()

	// Evaluate only at a subset of indices (simulating position-state
	// gating in RuleStrategy) and compare against the legacy oracle at
	// the same indices.
	for i := 0; i < ts.Length(); i++ {
		if i%3 != 0 && i%7 != 0 {
			continue
		}
		got := rule.IsSatisfied(i, record)
		want := legacyCrossUp(ema, closeInd, i)
		if got != want {
			t.Fatalf("cross rule at %d: got %v want %v", i, got, want)
		}
	}

	// Random-access (backward) queries must also match the oracle.
	for _, i := range []int{400, 10, 499, 0, 250, 250, 1} {
		got := rule.IsSatisfied(i, record)
		want := legacyCrossUp(ema, closeInd, i)
		if got != want {
			t.Fatalf("cross rule random at %d: got %v want %v", i, got, want)
		}
	}
}

func TestCrossRuleWithConstantLevels(t *testing.T) {
	// Deterministic series crossing a constant level repeatedly.
	ts := series.NewTimeSeries()
	prices := []float64{90, 95, 101, 105, 99, 94, 102, 108, 100, 90, 110}
	for i, p := range prices {
		candle := series.NewCandle(series.NewTimePeriod(time.Unix(int64(i*60), 0), time.Minute))
		candle.ClosePrice = decimal.New(p)
		ts.AddCandle(candle)
	}
	closeInd := indicators.NewClosePriceIndicator(ts)
	rule := NewCrossUpIndicatorRule(indicators.NewConstantIndicator(100), closeInd)
	record := NewTradingRecord()
	for i := range prices {
		got := rule.IsSatisfied(i, record)
		want := legacyCrossUp(indicators.NewConstantIndicator(100), closeInd, i)
		if got != want {
			t.Fatalf("constant cross at %d: got %v want %v", i, got, want)
		}
	}
}
