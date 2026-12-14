package indicators

import (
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
