package trading

import (
	"sync"
	"time"

	"github.com/irfndi/goflux/pkg/decimal"
	"github.com/irfndi/goflux/pkg/indicators"
	"github.com/irfndi/goflux/pkg/series"
)

type stopLossRule struct {
	indicators.Indicator
	tolerance decimal.Decimal
}

// NewStopLossRule returns a new rule that is satisfied when the given loss tolerance (a percentage) is met or exceeded.
// Loss tolerance should be a value between -1 and 1.
func NewStopLossRule(series *series.TimeSeries, lossTolerance float64) Rule {
	return stopLossRule{
		Indicator: indicators.NewClosePriceIndicator(series),
		tolerance: decimal.New(lossTolerance),
	}
}

func (slr stopLossRule) IsSatisfied(index int, record *TradingRecord) bool {
	if !record.CurrentPosition().IsOpen() {
		return false
	}

	entryOrder := record.CurrentPosition().EntranceOrder()
	entryPrice := entryOrder.Price
	if !entryOrder.FilledPrice.IsZero() {
		entryPrice = entryOrder.FilledPrice
	}
	if entryPrice.IsZero() {
		return false
	}

	currentPrice := slr.Calculate(index)
	loss := currentPrice.Div(entryPrice).Sub(decimal.ONE)
	if record.CurrentPosition().IsShort() {
		loss = entryPrice.Div(currentPrice).Sub(decimal.ONE)
	}
	return loss.LTE(slr.tolerance)
}

// trailingStopState is the incremental state for trailingStopLossRule: the
// entry index and running maximum reached while scanning forward from the
// entry candle. It is keyed by entry time; a new position (different entry
// time) or a backward/jumping access re-anchors with one direct scan.
type trailingStopState struct {
	mu            sync.Mutex
	has           bool
	entryTime     time.Time
	entryIndex    int
	searchedIndex int
	maxPrice      decimal.Decimal
	lastIndex     int
	lastResult    bool
	hasResult     bool
}

type trailingStopLossRule struct {
	series    *series.TimeSeries
	tolerance decimal.Decimal
	state     *trailingStopState
}

// NewTrailingStopLossRule returns a new rule that is satisfied when the price drops by a percentage
// from its peak since the position was opened.
func NewTrailingStopLossRule(series *series.TimeSeries, tolerance float64) Rule {
	return trailingStopLossRule{
		series:    series,
		tolerance: decimal.New(tolerance),
		state:     &trailingStopState{entryIndex: -1},
	}
}

func (tsl trailingStopLossRule) IsSatisfied(index int, record *TradingRecord) bool {
	if !record.CurrentPosition().IsOpen() {
		return false
	}

	entryTime := record.CurrentPosition().EntranceOrder().ExecutionTime
	if tsl.state == nil {
		return tsl.isSatisfiedDirect(index, entryTime)
	}

	st := tsl.state
	st.mu.Lock()
	defer st.mu.Unlock()

	if st.has && st.entryTime.Equal(entryTime) && st.hasResult && index == st.lastIndex {
		return st.lastResult
	}

	if st.has && st.entryTime.Equal(entryTime) && index > st.searchedIndex {
		// Advance bar by bar over the gap only: total work over a position
		// is O(position length) instead of O(position length) per bar.
		entryIndex := st.entryIndex
		maxPrice := st.maxPrice
		currentPrice := decimal.ZERO
		for j := st.searchedIndex + 1; j <= index; j++ {
			candle := tsl.series.GetCandle(j)
			if candle == nil {
				continue
			}
			if candle.Period.End.Equal(entryTime) {
				entryIndex = j
				maxPrice = decimal.ZERO
			}
			if entryIndex >= 0 && candle.MaxPrice.GT(maxPrice) {
				maxPrice = candle.MaxPrice
			}
			if j == index {
				currentPrice = candle.ClosePrice
			}
		}
		st.entryIndex = entryIndex
		st.maxPrice = maxPrice
		st.searchedIndex = index
		if entryIndex < 0 {
			st.lastIndex, st.lastResult, st.hasResult = index, false, true
			return false
		}
		loss := currentPrice.Div(maxPrice).Sub(decimal.ONE)
		result := loss.LTE(tsl.tolerance)
		st.lastIndex, st.lastResult, st.hasResult = index, result, true
		return result
	}

	// Anchor: new entry time, or a backward/random access. One backward
	// search for the entry candle plus one forward scan to index, exactly
	// the original computation.
	entryIndex := -1
	for i := index; i >= 0; i-- {
		candle := tsl.series.GetCandle(i)
		if candle != nil && candle.Period.End.Equal(entryTime) {
			entryIndex = i
			break
		}
	}
	maxPrice := decimal.ZERO
	currentPrice := decimal.ZERO
	if entryIndex >= 0 {
		for i := entryIndex; i <= index; i++ {
			candle := tsl.series.GetCandle(i)
			if candle == nil {
				continue
			}
			if candle.MaxPrice.GT(maxPrice) {
				maxPrice = candle.MaxPrice
			}
			if i == index {
				currentPrice = candle.ClosePrice
			}
		}
	}
	st.has = true
	st.entryTime = entryTime
	st.entryIndex = entryIndex
	st.searchedIndex = index
	st.maxPrice = maxPrice
	if entryIndex < 0 {
		st.lastIndex, st.lastResult, st.hasResult = index, false, true
		return false
	}
	loss := currentPrice.Div(maxPrice).Sub(decimal.ONE)
	result := loss.LTE(tsl.tolerance)
	st.lastIndex, st.lastResult, st.hasResult = index, result, true
	return result
}

// isSatisfiedDirect is the original per-call scan, used when the rule was
// constructed without incremental state.
func (tsl trailingStopLossRule) isSatisfiedDirect(index int, entryTime time.Time) bool {
	entryIndex := -1
	for i := index; i >= 0; i-- {
		candle := tsl.series.GetCandle(i)
		if candle != nil && candle.Period.End.Equal(entryTime) {
			entryIndex = i
			break
		}
	}
	if entryIndex == -1 {
		return false
	}
	maxPrice := decimal.ZERO
	for i := entryIndex; i <= index; i++ {
		candle := tsl.series.GetCandle(i)
		if candle != nil && candle.MaxPrice.GT(maxPrice) {
			maxPrice = candle.MaxPrice
		}
	}
	currentPrice := decimal.ZERO
	if candle := tsl.series.GetCandle(index); candle != nil {
		currentPrice = candle.ClosePrice
	}
	loss := currentPrice.Div(maxPrice).Sub(decimal.ONE)
	return loss.LTE(tsl.tolerance)
}

type fixedProfitRule struct {
	indicators.Indicator
	target decimal.Decimal
}

// NewFixedProfitRule returns a new rule that is satisfied when the given profit target (a percentage) is met or exceeded.
// Profit target should be a value between 0 and 1 (e.g. 0.1 for 10% gain).
func NewFixedProfitRule(series *series.TimeSeries, profitTarget float64) Rule {
	return fixedProfitRule{
		Indicator: indicators.NewClosePriceIndicator(series),
		target:    decimal.New(profitTarget),
	}
}

func (fpr fixedProfitRule) IsSatisfied(index int, record *TradingRecord) bool {
	if !record.CurrentPosition().IsOpen() {
		return false
	}

	entryOrder := record.CurrentPosition().EntranceOrder()
	entryPrice := entryOrder.Price
	if !entryOrder.FilledPrice.IsZero() {
		entryPrice = entryOrder.FilledPrice
	}
	if entryPrice.IsZero() {
		return false
	}

	currentPrice := fpr.Calculate(index)
	gain := currentPrice.Div(entryPrice).Sub(decimal.ONE)
	if record.CurrentPosition().IsShort() {
		gain = entryPrice.Div(currentPrice).Sub(decimal.ONE)
	}
	return gain.GTE(fpr.target)
}

// trailingTakeProfitState is the incremental state for
// trailingTakeProfitRule, keyed by entry time and open price.
type trailingTakeProfitState struct {
	mu            sync.Mutex
	has           bool
	entryTime     time.Time
	openPrice     decimal.Decimal
	entryIndex    int
	searchedIndex int
	hitThreshold  bool
	maxSince      decimal.Decimal
	lastIndex     int
	lastResult    bool
	hasResult     bool
}

type trailingTakeProfitRule struct {
	series    *series.TimeSeries
	threshold decimal.Decimal
	trailing  decimal.Decimal
	state     *trailingTakeProfitState
}

// NewTrailingTakeProfitRule returns a new rule that is satisfied when the price reaches a threshold profit
// and then drops by a trailing percentage from its peak since that threshold was hit.
func NewTrailingTakeProfitRule(series *series.TimeSeries, threshold, trailing float64) Rule {
	return trailingTakeProfitRule{
		series:    series,
		threshold: decimal.New(threshold),
		trailing:  decimal.New(trailing),
		state:     &trailingTakeProfitState{entryIndex: -1},
	}
}

func (ttp trailingTakeProfitRule) IsSatisfied(index int, record *TradingRecord) bool {
	if !record.CurrentPosition().IsOpen() {
		return false
	}

	pos := record.CurrentPosition()
	openPrice := pos.EntranceOrder().Price
	entryTime := pos.EntranceOrder().ExecutionTime
	if ttp.state == nil {
		return ttp.isSatisfiedDirect(index, openPrice, entryTime)
	}

	st := ttp.state
	st.mu.Lock()
	defer st.mu.Unlock()

	sameKey := st.has && st.entryTime.Equal(entryTime) && st.openPrice.Cmp(openPrice) == 0
	if sameKey && st.hasResult && index == st.lastIndex {
		return st.lastResult
	}

	if sameKey && index > st.searchedIndex {
		entryIndex := st.entryIndex
		hit := st.hitThreshold
		maxSince := st.maxSince
		currentPrice := decimal.ZERO
		for j := st.searchedIndex + 1; j <= index; j++ {
			candle := ttp.series.GetCandle(j)
			if candle == nil {
				continue
			}
			if candle.Period.End.Equal(entryTime) {
				entryIndex = j
				hit = false
				maxSince = decimal.ZERO
			}
			if entryIndex >= 0 {
				// Once hit, the threshold stays hit for this entry, so
				// the per-bar gain division is only needed until then.
				if !hit {
					gainAtI := candle.MaxPrice.Div(openPrice).Sub(decimal.ONE)
					if gainAtI.GTE(ttp.threshold) {
						hit = true
					}
				}
				if hit && candle.MaxPrice.GT(maxSince) {
					maxSince = candle.MaxPrice
				}
			}
			if j == index {
				currentPrice = candle.ClosePrice
			}
		}
		st.entryIndex = entryIndex
		st.hitThreshold = hit
		st.maxSince = maxSince
		st.searchedIndex = index
		result := false
		if hit {
			drop := currentPrice.Div(maxSince).Sub(decimal.ONE)
			result = drop.LTE(ttp.trailing.Neg())
		}
		st.lastIndex, st.lastResult, st.hasResult = index, result, true
		return result
	}

	// Anchor: new key, or a backward/random access. One backward search
	// plus one forward scan, as in the original computation.
	entryIndex := -1
	for i := index; i >= 0; i-- {
		candle := ttp.series.GetCandle(i)
		if candle != nil && candle.Period.End.Equal(entryTime) {
			entryIndex = i
			break
		}
	}
	hit := false
	maxSince := decimal.ZERO
	currentPrice := decimal.ZERO
	if entryIndex >= 0 {
		for i := entryIndex; i <= index; i++ {
			candle := ttp.series.GetCandle(i)
			if candle == nil {
				continue
			}
			if !hit {
				gainAtI := candle.MaxPrice.Div(openPrice).Sub(decimal.ONE)
				if gainAtI.GTE(ttp.threshold) {
					hit = true
				}
			}
			if hit && candle.MaxPrice.GT(maxSince) {
				maxSince = candle.MaxPrice
			}
			if i == index {
				currentPrice = candle.ClosePrice
			}
		}
	}
	st.has = true
	st.entryTime = entryTime
	st.openPrice = openPrice
	st.entryIndex = entryIndex
	st.searchedIndex = index
	st.hitThreshold = hit
	st.maxSince = maxSince
	result := false
	if hit {
		drop := currentPrice.Div(maxSince).Sub(decimal.ONE)
		result = drop.LTE(ttp.trailing.Neg())
	}
	st.lastIndex, st.lastResult, st.hasResult = index, result, true
	return result
}

// isSatisfiedDirect is the original per-call scan, used when the rule was
// constructed without incremental state.
func (ttp trailingTakeProfitRule) isSatisfiedDirect(index int, openPrice decimal.Decimal, entryTime time.Time) bool {
	currentPrice := decimal.ZERO
	if candle := ttp.series.GetCandle(index); candle != nil {
		currentPrice = candle.ClosePrice
	}

	entryIndex := -1
	for i := index; i >= 0; i-- {
		candle := ttp.series.GetCandle(i)
		if candle != nil && candle.Period.End.Equal(entryTime) {
			entryIndex = i
			break
		}
	}
	if entryIndex == -1 {
		return false
	}

	hitThreshold := false
	maxPriceSinceThreshold := decimal.ZERO
	for i := entryIndex; i <= index; i++ {
		candle := ttp.series.GetCandle(i)
		if candle == nil {
			continue
		}
		price := candle.MaxPrice
		if !hitThreshold {
			gainAtI := price.Div(openPrice).Sub(decimal.ONE)
			if gainAtI.GTE(ttp.threshold) {
				hitThreshold = true
			}
		}
		if hitThreshold && price.GT(maxPriceSinceThreshold) {
			maxPriceSinceThreshold = price
		}
	}

	if !hitThreshold {
		return false
	}

	drop := currentPrice.Div(maxPriceSinceThreshold).Sub(decimal.ONE)
	return drop.LTE(ttp.trailing.Neg())
}
