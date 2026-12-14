package trading_test

import (
	"math/rand"
	"sort"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/irfndi/goflux/pkg/decimal"
	"github.com/irfndi/goflux/pkg/indicators"
	"github.com/irfndi/goflux/pkg/series"
	"github.com/irfndi/goflux/pkg/trading"
)

// --- helpers ---

type phase2MockIndicator struct {
	values []float64
}

func (m *phase2MockIndicator) Calculate(index int) decimal.Decimal {
	if index < 0 || index >= len(m.values) {
		return decimal.ZERO
	}
	return decimal.New(m.values[index])
}

func phase2NaiveBullish(price, osc []float64, lookback, index int) bool {
	if index < lookback {
		return false
	}
	return price[index] < price[index-lookback] && osc[index] > osc[index-lookback]
}

func phase2NaiveBearish(price, osc []float64, lookback, index int) bool {
	if index < lookback {
		return false
	}
	return price[index] > price[index-lookback] && osc[index] < osc[index-lookback]
}

func phase2ShuffledIndices(n int, seed int64) []int {
	idx := make([]int, n)
	for i := range idx {
		idx[i] = i
	}
	rand.New(rand.NewSource(seed)).Shuffle(n, func(a, b int) { idx[a], idx[b] = idx[b], idx[a] })
	return idx
}

// --- divergence oracle ---

func TestPhase2DivergenceMatchesNaiveArbitraryAccess(t *testing.T) {
	rng := rand.New(rand.NewSource(42))
	n := 300
	price := make([]float64, n)
	osc := make([]float64, n)
	p, o := 100.0, 50.0
	for i := range price {
		p += rng.Float64()*2 - 0.9
		o += rng.Float64()*2 - 1.0
		price[i] = p
		osc[i] = o
	}
	shuffled := phase2ShuffledIndices(n, 7)
	descending := make([]int, n)
	for i := range descending {
		descending[i] = n - 1 - i
	}
	patterns := map[string][]int{
		"sequential": func() []int {
			s := make([]int, n)
			for i := range s {
				s[i] = i
			}
			return s
		}(),
		"descending": descending,
		"shuffled":   shuffled,
		"repeats":    {0, 0, 5, 5, 5, 100, 100, 99, 100, 299, 299, 0, 150, 151, 150},
		"gaps":       {0, 10, 11, 12, 100, 101, 250},
	}
	for _, lookback := range []int{1, 2, 5, 14, 57} {
		for name, order := range patterns {
			bull := trading.NewBullishDivergenceRule(
				&phase2MockIndicator{values: price},
				&phase2MockIndicator{values: osc}, lookback)
			bear := trading.NewBearishDivergenceRule(
				&phase2MockIndicator{values: price},
				&phase2MockIndicator{values: osc}, lookback)
			for _, idx := range order {
				assert.Equal(t, phase2NaiveBullish(price, osc, lookback, idx), bull.IsSatisfied(idx, nil),
					"bullish lookback=%d pattern=%s idx=%d", lookback, name, idx)
				assert.Equal(t, phase2NaiveBearish(price, osc, lookback, idx), bear.IsSatisfied(idx, nil),
					"bearish lookback=%d pattern=%s idx=%d", lookback, name, idx)
			}
		}
	}
}

type phase2CountingIndicator struct {
	values []float64
	calls  int
}

func (m *phase2CountingIndicator) Calculate(index int) decimal.Decimal {
	m.calls++
	if index < 0 || index >= len(m.values) {
		return decimal.ZERO
	}
	return decimal.New(m.values[index])
}

func TestPhase2DivergenceSequentialCallCount(t *testing.T) {
	n := 1000
	price := &phase2CountingIndicator{values: make([]float64, n)}
	osc := &phase2CountingIndicator{values: make([]float64, n)}
	for i := 0; i < n; i++ {
		price.values[i] = float64(100 - i%50)
		osc.values[i] = float64(i % 70)
	}
	rule := trading.NewBullishDivergenceRule(price, osc, 14)
	for i := 14; i < n; i++ {
		_ = rule.IsSatisfied(i, nil)
	}
	// Without caching each evaluation costs 2 calls per indicator
	// (2 * 986). With the slot cache, the first lookback evaluations
	// populate the ring (2 calls each) and every later evaluation only
	// calculates the new bar (1 call each): n calls per indicator total.
	assert.Equal(t, n, price.calls)
	assert.Equal(t, n, osc.calls)
}

// --- trailing stop oracles (original algorithms) ---

func phase2NaiveTrailingStop(ts *series.TimeSeries, tolerance float64, entryTime time.Time, index int) bool {
	entryIndex := -1
	for i := index; i >= 0; i-- {
		if ts.GetCandle(i).Period.End.Equal(entryTime) {
			entryIndex = i
			break
		}
	}
	if entryIndex == -1 {
		return false
	}
	maxPrice := decimal.ZERO
	for i := entryIndex; i <= index; i++ {
		if p := ts.GetCandle(i).MaxPrice; p.GT(maxPrice) {
			maxPrice = p
		}
	}
	loss := ts.GetCandle(index).ClosePrice.Div(maxPrice).Sub(decimal.ONE)
	return loss.LTE(decimal.New(tolerance))
}

func phase2NaiveTrailingTakeProfit(ts *series.TimeSeries, threshold, trailing float64, openPrice decimal.Decimal, entryTime time.Time, index int) bool {
	entryIndex := -1
	for i := index; i >= 0; i-- {
		if ts.GetCandle(i).Period.End.Equal(entryTime) {
			entryIndex = i
			break
		}
	}
	if entryIndex == -1 {
		return false
	}
	hit := false
	maxSince := decimal.ZERO
	thr := decimal.New(threshold)
	for i := entryIndex; i <= index; i++ {
		price := ts.GetCandle(i).MaxPrice
		if price.Div(openPrice).Sub(decimal.ONE).GTE(thr) {
			hit = true
		}
		if hit && price.GT(maxSince) {
			maxSince = price
		}
	}
	if !hit {
		return false
	}
	drop := ts.GetCandle(index).ClosePrice.Div(maxSince).Sub(decimal.ONE)
	return drop.LTE(decimal.New(trailing).Neg())
}

func phase2SeriesWithCandles(maxPrices, closes []float64, ends []time.Time) *series.TimeSeries {
	ts := series.NewTimeSeries()
	for i := range maxPrices {
		c := series.NewCandle(series.NewTimePeriod(ends[i].Add(-time.Second), time.Second))
		c.ClosePrice = decimal.New(closes[i])
		c.MaxPrice = decimal.New(maxPrices[i])
		c.MinPrice = decimal.New(closes[i] - 1)
		c.OpenPrice = decimal.New(closes[i])
		// Append directly: AddCandle rejects candles whose period does not
		// start after the previous candle's end, which would drop the
		// duplicate-End candles used to exercise entry-time matching.
		ts.Candles = append(ts.Candles, c)
	}
	return ts
}

func phase2RandomWalkSeries(n int, seed int64) (*series.TimeSeries, []time.Time) {
	rng := rand.New(rand.NewSource(seed))
	maxPrices := make([]float64, n)
	closes := make([]float64, n)
	ends := make([]time.Time, n)
	p := 100.0
	for i := 0; i < n; i++ {
		p += rng.Float64()*3 - 1.4
		if p < 10 {
			p = 10
		}
		closes[i] = p
		maxPrices[i] = p + rng.Float64()
		ends[i] = time.Unix(int64(i+1), 0)
	}
	return phase2SeriesWithCandles(maxPrices, closes, ends), ends
}

func TestPhase2TrailingStopMatchesNaiveArbitraryAccess(t *testing.T) {
	ts, ends := phase2RandomWalkSeries(400, 11)
	entryTime := ends[37]
	record := phase2MakeOpenRecord(entryTime)
	rule := trading.NewTrailingStopLossRule(ts, -0.08)

	check := func(idx int) {
		assert.Equal(t, phase2NaiveTrailingStop(ts, -0.08, entryTime, idx), rule.IsSatisfied(idx, record), "idx=%d", idx)
	}
	for i := 0; i < 400; i++ {
		check(i)
	}
	for i := 399; i >= 0; i-- {
		check(i)
	}
	for _, idx := range phase2ShuffledIndices(400, 3) {
		check(idx)
	}
	for _, idx := range []int{100, 100, 100, 50, 200, 200, 0, 399} {
		check(idx)
	}
}

func TestPhase2TrailingStopDuplicateEntryTimesAndNewPosition(t *testing.T) {
	// Duplicate Period.End values: semantics pick the largest matching index <= index.
	ends := []time.Time{
		time.Unix(1, 0), time.Unix(2, 0), time.Unix(3, 0), time.Unix(3, 0),
		time.Unix(5, 0), time.Unix(6, 0), time.Unix(7, 0), time.Unix(8, 0),
	}
	maxPrices := []float64{100, 200, 150, 120, 130, 140, 110, 105}
	closes := []float64{100, 190, 140, 118, 125, 135, 108, 100}
	ts := phase2SeriesWithCandles(maxPrices, closes, ends)
	entryTime := time.Unix(3, 0)
	record := phase2MakeOpenRecord(entryTime)
	rule := trading.NewTrailingStopLossRule(ts, -0.1)
	// Sequential across the duplicate at index 3.
	for i := 0; i < len(ends); i++ {
		assert.Equal(t, phase2NaiveTrailingStop(ts, -0.1, entryTime, i), rule.IsSatisfied(i, record), "seq idx=%d", i)
	}
	for i := len(ends) - 1; i >= 0; i-- {
		assert.Equal(t, phase2NaiveTrailingStop(ts, -0.1, entryTime, i), rule.IsSatisfied(i, record), "desc idx=%d", i)
	}

	// Same rule instance, new position with a different entry time.
	record2 := phase2MakeOpenRecord(time.Unix(6, 0))
	for i := 0; i < len(ends); i++ {
		assert.Equal(t, phase2NaiveTrailingStop(ts, -0.1, time.Unix(6, 0), i), rule.IsSatisfied(i, record2), "newpos idx=%d", i)
	}
	// And back to the first position.
	for i := 0; i < len(ends); i++ {
		assert.Equal(t, phase2NaiveTrailingStop(ts, -0.1, entryTime, i), rule.IsSatisfied(i, record), "back idx=%d", i)
	}
}

func TestPhase2TrailingStopEntryNotFoundSequential(t *testing.T) {
	ts, _ := phase2RandomWalkSeries(200, 12)
	record := phase2MakeOpenRecord(time.Unix(999999, 0)) // no matching candle
	rule := trading.NewTrailingStopLossRule(ts, -0.08)
	for i := 0; i < 200; i++ {
		assert.False(t, rule.IsSatisfied(i, record), "idx=%d", i)
	}
	require.False(t, rule.IsSatisfied(199, record))
	_ = sort.Ints // keep sort imported if helpers change
}

func TestPhase2TrailingTakeProfitMatchesNaiveArbitraryAccess(t *testing.T) {
	ts, ends := phase2RandomWalkSeries(400, 13)
	entryTime := ends[20]
	record := phase2MakeOpenRecord(entryTime) // open price 100
	rule := trading.NewTrailingTakeProfitRule(ts, 0.10, 0.05)
	openPrice := decimal.New(100)

	check := func(idx int) {
		assert.Equal(t, phase2NaiveTrailingTakeProfit(ts, 0.10, 0.05, openPrice, entryTime, idx),
			rule.IsSatisfied(idx, record), "idx=%d", idx)
	}
	for i := 0; i < 400; i++ {
		check(i)
	}
	for i := 399; i >= 0; i-- {
		check(i)
	}
	for _, idx := range phase2ShuffledIndices(400, 9) {
		check(idx)
	}
}

// --- risk rule oracles (original scans) ---

func phase2PositionPnL(p *trading.Position) decimal.Decimal {
	if p.IsShort() {
		return p.CostBasis().Sub(p.ExitValue())
	}
	return p.ExitValue().Sub(p.CostBasis())
}

func phase2NaiveDrawdown(record *trading.TradingRecord, maxDD, capital float64) bool {
	if len(record.Trades) == 0 && record.CurrentPosition().IsNew() {
		return false
	}
	peak := decimal.New(capital)
	current := decimal.New(capital)
	for _, trade := range record.Trades {
		if trade.IsClosed() {
			current = current.Add(phase2PositionPnL(trade))
			if current.GT(peak) {
				peak = current
			}
		}
	}
	if peak.IsZero() {
		return false
	}
	return peak.Sub(current).Div(peak).GTE(decimal.New(maxDD))
}

func phase2NaiveMaxLoss(record *trading.TradingRecord, maxLossPct, capital float64) bool {
	if record.CurrentPosition().IsNew() && len(record.Trades) == 0 {
		return false
	}
	var totalPL decimal.Decimal
	for _, trade := range record.Trades {
		if trade.IsClosed() {
			totalPL = totalPL.Add(phase2PositionPnL(trade))
		}
	}
	capDec := decimal.New(capital)
	maxAllowed := capDec.Mul(decimal.New(maxLossPct))
	currentLoss := capDec.Sub(capDec.Add(totalPL))
	return currentLoss.GTE(maxAllowed)
}

func phase2NaiveDailyLoss(record *trading.TradingRecord, maxDaily float64) bool {
	if record == nil || len(record.Trades) == 0 {
		return false
	}
	var latestExit time.Time
	for _, trade := range record.Trades {
		if trade == nil || !trade.IsClosed() {
			continue
		}
		et := trade.ExitOrder().ExecutionTime
		if !et.IsZero() && (latestExit.IsZero() || et.After(latestExit)) {
			latestExit = et
		}
	}
	var sessionPL decimal.Decimal
	for _, trade := range record.Trades {
		if trade == nil || !trade.IsClosed() {
			continue
		}
		if !latestExit.IsZero() {
			et := trade.ExitOrder().ExecutionTime
			if et.IsZero() || !phase2SameDay(et, latestExit) {
				continue
			}
		}
		sessionPL = sessionPL.Add(phase2PositionPnL(trade))
	}
	return sessionPL.LTE(decimal.New(maxDaily).Neg())
}

func phase2SameDay(a, b time.Time) bool {
	ay, am, ad := a.Date()
	by, bm, bd := b.Date()
	return ay == by && am == bm && ad == bd
}

func phase2ClosedPosition(entryPrice, exitPrice float64, entryTime, exitTime time.Time) *trading.Position {
	pos := trading.NewPosition(trading.Order{
		Side: trading.BUY, Amount: decimal.New(10), Price: decimal.New(entryPrice), ExecutionTime: entryTime,
	})
	pos.Exit(trading.Order{
		Side: trading.SELL, Amount: decimal.New(10), Price: decimal.New(exitPrice), ExecutionTime: exitTime,
	})
	return pos
}

func TestPhase2RiskRulesIncrementalAndReplacement(t *testing.T) {
	day1 := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	day2 := day1.Add(24 * time.Hour)

	record := trading.NewTradingRecord()
	drawdown := trading.NewDrawdownProtectionRuleWithCapital(0.05, 10000)
	maxLoss := trading.NewMaxLossRuleWithCapital(0.05, 10000)

	check := func(stage string) {
		assert.Equal(t, phase2NaiveDrawdown(record, 0.05, 10000), drawdown.IsSatisfied(0, record), "drawdown %s", stage)
		assert.Equal(t, phase2NaiveMaxLoss(record, 0.05, 10000), maxLoss.IsSatisfied(0, record), "maxloss %s", stage)
		// Repeat: must be stable.
		assert.Equal(t, phase2NaiveDrawdown(record, 0.05, 10000), drawdown.IsSatisfied(0, record), "drawdown repeat %s", stage)
	}

	check("empty")
	for i := 0; i < 20; i++ {
		record.Trades = append(record.Trades, phase2ClosedPosition(100, 99, day1, day1.Add(time.Hour)))
		check("first20")
	}
	// Append a winning trade via the slice, then a big loser.
	record.Trades = append(record.Trades,
		phase2ClosedPosition(100, 110, day1, day1.Add(2*time.Hour)),
		phase2ClosedPosition(100, 90, day2, day2.Add(time.Hour)))
	check("appended")

	// Replace the whole slice with different trades of the same length.
	record.Trades = []*trading.Position{
		phase2ClosedPosition(100, 100.5, day1, day1),
		phase2ClosedPosition(100, 100.5, day1, day1),
	}
	// Pad back to a comparable length with winners to keep same-length replacement honest.
	for len(record.Trades) < 22 {
		record.Trades = append(record.Trades, phase2ClosedPosition(100, 100.5, day1, day1))
	}
	check("replaced-same-length")

	// Swap in a single trade at the same length position (replacement detection).
	record.Trades[5] = phase2ClosedPosition(100, 50, day1, day1)
	check("replaced-one")

	// A different record alternating with the same rule instances.
	other := trading.NewTradingRecord()
	other.Trades = []*trading.Position{phase2ClosedPosition(100, 10, day1, day1)}
	assert.Equal(t, phase2NaiveDrawdown(other, 0.05, 10000), drawdown.IsSatisfied(0, other), "other drawdown")
	assert.Equal(t, phase2NaiveMaxLoss(other, 0.05, 10000), maxLoss.IsSatisfied(0, other), "other maxloss")
	check("back-to-first")

	// Shorten the slice.
	record.Trades = record.Trades[:3]
	check("shortened")
}

func TestPhase2DailyLossMatchesNaiveOutOfOrder(t *testing.T) {
	day1 := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	day2 := day1.Add(24 * time.Hour)
	day3 := day2.Add(24 * time.Hour)

	cases := map[string][]*trading.Position{
		"out of order days": {
			phase2ClosedPosition(100, 90, day2, day2.Add(9*time.Hour)),   // day2 loser
			phase2ClosedPosition(100, 80, day1, day1.Add(9*time.Hour)),   // day1 loser (ignored)
			phase2ClosedPosition(100, 95, day3, day3.Add(7*time.Hour)),   // day3 loser (latest day, early)
			phase2ClosedPosition(100, 120, day3, day3.Add(15*time.Hour)), // day3 win (latest exit)
			phase2ClosedPosition(100, 90, day3, day3.Add(8*time.Hour)),   // day3 loser after max in slice
		},
		"all zero exit times": {
			phase2ClosedPosition(100, 90, time.Time{}, time.Time{}),
			phase2ClosedPosition(100, 95, time.Time{}, time.Time{}),
		},
		"mixed zero and timed": {
			phase2ClosedPosition(100, 50, time.Time{}, time.Time{}), // zero exit: excluded once a timed exit exists
			phase2ClosedPosition(100, 99, day1, day1.Add(time.Hour)),
			phase2ClosedPosition(100, 99, day1, day1.Add(2*time.Hour)),
		},
		"zero exit after timed": {
			phase2ClosedPosition(100, 99, day1, day1.Add(time.Hour)),
			phase2ClosedPosition(100, 50, time.Time{}, time.Time{}),
		},
		"single timed": {
			phase2ClosedPosition(100, 90, day1, day1.Add(time.Hour)),
		},
	}
	for name, trades := range cases {
		record := trading.NewTradingRecord()
		record.Trades = trades
		rule := trading.NewDailyLossLimitRule(200)
		assert.Equal(t, phase2NaiveDailyLoss(record, 200), rule.IsSatisfied(0, record), name)
		rule2 := trading.NewDailyLossLimitRule(100000)
		assert.Equal(t, phase2NaiveDailyLoss(record, 100000), rule2.IsSatisfied(0, record), name+" loose")
	}
}

// Ensure indicators import is used even if helpers above change.
var _ indicators.Indicator = &phase2MockIndicator{}
