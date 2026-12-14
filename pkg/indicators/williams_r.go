package indicators

import (
	"sync"

	"github.com/irfndi/goflux/pkg/decimal"
	"github.com/irfndi/goflux/pkg/series"
)

type williamsRIndicator struct {
	Indicator
	series *series.TimeSeries
	high   Indicator
	low    Indicator
	close  Indicator
	window int

	// Deque-based donchian extremes, used when window >= 1.
	highestHigh Indicator
	lowestLow   Indicator

	mu          sync.Mutex
	servedIndex int
	servedValid bool
}

func NewWilliamsRIndicator(s *series.TimeSeries, window int) Indicator {
	wi := &williamsRIndicator{
		series: s,
		high:   NewHighPriceIndicator(s),
		low:    NewLowPriceIndicator(s),
		close:  NewClosePriceIndicator(s),
		window: window,
	}
	if s != nil && window >= 1 {
		wi.highestHigh = NewDonchianUpperBandIndicator(s, window)
		wi.lowestLow = NewDonchianLowerBandIndicator(s, window)
	}
	return wi
}

func (wi *williamsRIndicator) Calculate(index int) decimal.Decimal {
	if wi == nil || wi.series == nil || index < wi.window-1 {
		return decimal.ZERO
	}

	if wi.highestHigh != nil && wi.lowestLow != nil {
		wi.mu.Lock()
		defer wi.mu.Unlock()

		// Cold single-shot query: answer from one locked range scan
		// instead of building deque state for a single answer. A
		// sequential continuation falls through to the deque path.
		if donchianCold(wi.highestHigh) && donchianCold(wi.lowestLow) {
			continuation := wi.servedValid && index == wi.servedIndex+1
			if !continuation && wi.window <= 64 {
				if hh, ll, ok := wi.series.HighLowRange(index+1, wi.window, 64); ok {
					// Match HighLowClose semantics: a missing final
					// candle makes the whole query ZERO.
					closeCandle := wi.series.GetCandle(index)
					if closeCandle == nil {
						return decimal.ZERO
					}
					wi.servedIndex = index
					wi.servedValid = true
					rangeVal := hh.Sub(ll)
					if rangeVal.Zero() {
						return decimal.ZERO
					}
					return hh.Sub(closeCandle.ClosePrice).Div(rangeVal).Mul(decimal.New(-100))
				}
			}
		}
		wi.servedValid = false

		highestHigh := wi.highestHigh.Calculate(index)
		lowestLow := wi.lowestLow.Calculate(index)
		closePrice := wi.close.Calculate(index)

		rangeVal := highestHigh.Sub(lowestLow)
		if rangeVal.Zero() {
			return decimal.ZERO
		}
		return highestHigh.Sub(closePrice).Div(rangeVal).Mul(decimal.New(-100))
	}

	highestHigh, lowestLow, closePrice, ok := wi.series.HighLowClose(index-wi.window+1, index+1)
	if !ok {
		return decimal.ZERO
	}
	rangeVal := highestHigh.Sub(lowestLow)

	if rangeVal.Zero() {
		return decimal.ZERO
	}

	numerator := highestHigh.Sub(closePrice)
	result := numerator.Div(rangeVal).Mul(decimal.New(-100))

	return result
}
