package trading

import (
	"strconv"
	"sync"

	"github.com/irfndi/goflux/pkg/decimal"
	"github.com/irfndi/goflux/pkg/indicators"
	"github.com/irfndi/goflux/pkg/series"
	"github.com/irfndi/goflux/pkg/telemetry"
)

// maxDivergenceCacheLookback bounds the per-rule slot cache. Rule values
// created with a larger lookback fall back to direct calculation.
const maxDivergenceCacheLookback = 8192

// divergenceSlot is a single cached indicator value, keyed by bar index.
type divergenceSlot struct {
	index int
	value decimal.Decimal
}

// divergenceCache memoizes the most recent (lookback+1) values of the price
// and oscillator indicators. A sequential per-bar scan then only calculates
// the new bar for each indicator instead of recalculating both the current
// bar and the lookback bar for both indicators on every call (and bouncing
// the underlying stateful indicators backwards by lookback each time).
// Slots are validated by index, so arbitrary backward/random access stays
// correct: a miss simply calculates (and stores) the requested value.
type divergenceCache struct {
	mu         sync.Mutex
	priceSlots []divergenceSlot
	oscSlots   []divergenceSlot
}

func newDivergenceCache(lookback int) *divergenceCache {
	if lookback > maxDivergenceCacheLookback {
		return &divergenceCache{}
	}
	size := lookback + 1
	priceSlots := make([]divergenceSlot, size)
	oscSlots := make([]divergenceSlot, size)
	for i := range priceSlots {
		priceSlots[i].index = -1
		oscSlots[i].index = -1
	}
	return &divergenceCache{priceSlots: priceSlots, oscSlots: oscSlots}
}

// valueAt returns ind's value at index, using the slot ring. Callers hold
// cache.mu and guarantee index >= 0.
func (c *divergenceCache) valueAt(slots []divergenceSlot, ind indicators.Indicator, index int) decimal.Decimal {
	if slots != nil {
		slot := &slots[index%len(slots)]
		if slot.index == index {
			return slot.value
		}
		v := ind.Calculate(index)
		slot.index = index
		slot.value = v
		return v
	}
	return ind.Calculate(index)
}

func divergenceIsSatisfied(cache *divergenceCache, price, osc indicators.Indicator, lookback, index int, bullish bool) bool {
	if index < lookback {
		return false
	}
	if cache == nil || cache.priceSlots == nil || lookback < 1 {
		startPrice := price.Calculate(index - lookback)
		endPrice := price.Calculate(index)
		startOsc := osc.Calculate(index - lookback)
		endOsc := osc.Calculate(index)
		if bullish {
			return endPrice.LT(startPrice) && endOsc.GT(startOsc)
		}
		return endPrice.GT(startPrice) && endOsc.LT(startOsc)
	}

	cache.mu.Lock()
	defer cache.mu.Unlock()
	startPrice := cache.valueAt(cache.priceSlots, price, index-lookback)
	endPrice := cache.valueAt(cache.priceSlots, price, index)
	startOsc := cache.valueAt(cache.oscSlots, osc, index-lookback)
	endOsc := cache.valueAt(cache.oscSlots, osc, index)
	if bullish {
		return endPrice.LT(startPrice) && endOsc.GT(startOsc)
	}
	return endPrice.GT(startPrice) && endOsc.LT(startOsc)
}

// --- Bullish Divergence ---

// bullishDivergenceRule is satisfied when price has made a lower low
// over the lookback window while the oscillator has made a higher low.
type bullishDivergenceRule struct {
	price    indicators.Indicator
	osc      indicators.Indicator
	lookback int
	cache    *divergenceCache
}

// NewBullishDivergenceRule returns a rule that detects bullish divergence
// between price and an oscillator over the given lookback window.
// Panics if price or osc is nil or lookback <= 0.
func NewBullishDivergenceRule(price, osc indicators.Indicator, lookback int) Rule {
	if price == nil || osc == nil {
		panic("goflux: BullishDivergenceRule requires non-nil indicators")
	}
	if lookback <= 0 {
		panic("goflux: BullishDivergenceRule lookback must be > 0")
	}
	telemetry.ReportUsage("BullishDivergenceRule", map[string]string{"lookback": strconv.Itoa(lookback)})
	return bullishDivergenceRule{price: price, osc: osc, lookback: lookback, cache: newDivergenceCache(lookback)}
}

func (r bullishDivergenceRule) IsSatisfied(index int, record *TradingRecord) bool {
	return divergenceIsSatisfied(r.cache, r.price, r.osc, r.lookback, index, true)
}

// --- Bearish Divergence ---

// bearishDivergenceRule is satisfied when price has made a higher high
// over the lookback window while the oscillator has made a lower high.
type bearishDivergenceRule struct {
	price    indicators.Indicator
	osc      indicators.Indicator
	lookback int
	cache    *divergenceCache
}

// NewBearishDivergenceRule returns a rule that detects bearish divergence
// between price and an oscillator over the given lookback window.
// Panics if price or osc is nil or lookback <= 0.
func NewBearishDivergenceRule(price, osc indicators.Indicator, lookback int) Rule {
	if price == nil || osc == nil {
		panic("goflux: BearishDivergenceRule requires non-nil indicators")
	}
	if lookback <= 0 {
		panic("goflux: BearishDivergenceRule lookback must be > 0")
	}
	telemetry.ReportUsage("BearishDivergenceRule", map[string]string{"lookback": strconv.Itoa(lookback)})
	return bearishDivergenceRule{price: price, osc: osc, lookback: lookback, cache: newDivergenceCache(lookback)}
}

func (r bearishDivergenceRule) IsSatisfied(index int, record *TradingRecord) bool {
	return divergenceIsSatisfied(r.cache, r.price, r.osc, r.lookback, index, false)
}

// --- Convenience constructors for RSI ---

// NewRSIBullishDivergenceRule returns a bullish divergence rule using close price
// and RSI constructed from the given time series.
// Panics if s is nil or lookback <= 0.
func NewRSIBullishDivergenceRule(s *series.TimeSeries, lookback int) Rule {
	if s == nil {
		panic("goflux: RSIBullishDivergenceRule series cannot be nil")
	}
	price := indicators.NewClosePriceIndicator(s)
	rsi := indicators.NewRelativeStrengthIndexIndicator(price, 14)
	return NewBullishDivergenceRule(price, rsi, lookback)
}

// NewRSIBearishDivergenceRule returns a bearish divergence rule using close price
// and RSI constructed from the given time series.
// Panics if s is nil or lookback <= 0.
func NewRSIBearishDivergenceRule(s *series.TimeSeries, lookback int) Rule {
	if s == nil {
		panic("goflux: RSIBearishDivergenceRule series cannot be nil")
	}
	price := indicators.NewClosePriceIndicator(s)
	rsi := indicators.NewRelativeStrengthIndexIndicator(price, 14)
	return NewBearishDivergenceRule(price, rsi, lookback)
}

// --- Convenience constructors for MACD ---

// NewMACDBullishDivergenceRule returns a bullish divergence rule using close price
// and MACD constructed from the given time series.
// Panics if s is nil or lookback <= 0.
func NewMACDBullishDivergenceRule(s *series.TimeSeries, lookback int) Rule {
	if s == nil {
		panic("goflux: MACDBullishDivergenceRule series cannot be nil")
	}
	price := indicators.NewClosePriceIndicator(s)
	macd := indicators.NewMACDIndicator(price, 12, 26)
	return NewBullishDivergenceRule(price, macd, lookback)
}

// NewMACDBearishDivergenceRule returns a bearish divergence rule using close price
// and MACD constructed from the given time series.
// Panics if s is nil or lookback <= 0.
func NewMACDBearishDivergenceRule(s *series.TimeSeries, lookback int) Rule {
	if s == nil {
		panic("goflux: MACDBearishDivergenceRule series cannot be nil")
	}
	price := indicators.NewClosePriceIndicator(s)
	macd := indicators.NewMACDIndicator(price, 12, 26)
	return NewBearishDivergenceRule(price, macd, lookback)
}
