package indicators

import (
	"strconv"
	"sync"

	"github.com/irfndi/goflux/pkg/decimal"
	"github.com/irfndi/goflux/pkg/math"
	"github.com/irfndi/goflux/pkg/series"
	"github.com/irfndi/goflux/pkg/telemetry"
)

// flatStochasticValue is returned when the price range is zero (min == max),
// meaning the candle is flat. The midpoint (50) is used because a flat candle
// provides no directional information, so the neutral midpoint of the 0–100
// stochastic range is the least misleading assumption. This was changed from
// +Inf to prevent propagation of non-finite values through downstream SMA/EMA
// calculations. Note: this is a behavioral change from the previous +Inf return.
const flatStochasticValue = 50

type kIndicator struct {
	closePrice Indicator
	minValue   Indicator
	maxValue   Indicator
	window     int
	series     *series.TimeSeries

	hundred decimal.Decimal

	mu         sync.Mutex
	maxExt     slidingExtremum
	minExt     slidingExtremum
	lastIndex  int
	has        bool
	lastValue  decimal.Decimal
	lastHasVal bool
}

// NewFastStochasticIndicator returns a derivative Indicator which returns the fast stochastic indicator (%K) for the
// given window.
// https://www.investopedia.com/terms/s/stochasticoscillator.asp
func NewFastStochasticIndicator(series *series.TimeSeries, timeframe int) Indicator {
	telemetry.ReportUsage("Stochastic", map[string]string{"timeframe": strconv.Itoa(timeframe), "type": "fast"})
	return &kIndicator{
		closePrice: NewClosePriceIndicator(series),
		minValue:   NewMinimumValueIndicator(NewLowPriceIndicator(series), timeframe),
		maxValue:   NewMaximumValueIndicator(NewHighPriceIndicator(series), timeframe),
		window:     timeframe,
		series:     series,
		hundred:    decimal.New(100),
		maxExt:     newSlidingExtremum(true, timeframe),
		minExt:     newSlidingExtremum(false, timeframe),
	}
}

func (k *kIndicator) Calculate(index int) decimal.Decimal {
	if k.series != nil && k.window >= 1 {
		return k.calculateFromSeries(index)
	}
	if k.series != nil {
		// Legacy path for window < 1 (expanding range from 0).
		start := 0
		maxVal, minVal, closeVal, ok := k.series.HighLowClose(start, index+1)
		if !ok {
			return decimal.ZERO
		}
		if minVal.EQ(maxVal) {
			return decimal.New(flatStochasticValue)
		}
		return closeVal.Sub(minVal).Div(maxVal.Sub(minVal)).Mul(decimal.New(100))
	}

	closeVal := k.closePrice.Calculate(index)
	minVal := k.minValue.Calculate(index)
	maxVal := k.maxValue.Calculate(index)

	if minVal.EQ(maxVal) {
		return decimal.New(flatStochasticValue)
	}

	return closeVal.Sub(minVal).Div(maxVal.Sub(minVal)).Mul(decimal.New(100))
}

func (k *kIndicator) calculateFromSeries(index int) decimal.Decimal {
	if index < 0 {
		return decimal.ZERO
	}

	k.mu.Lock()
	defer k.mu.Unlock()

	if k.hundred.IsZero() {
		k.hundred = decimal.New(100)
	}
	if k.maxExt.window != k.window {
		k.maxExt = newSlidingExtremum(true, k.window)
		k.minExt = newSlidingExtremum(false, k.window)
		k.has = false
	}

	if k.has && index == k.lastIndex && k.lastHasVal {
		return k.lastValue
	}

	pushCandle := func(i int) (*series.Candle, bool) {
		candle := k.series.GetCandle(i)
		if candle == nil {
			return nil, false
		}
		k.maxExt.push(i, candle.MaxPrice)
		k.minExt.push(i, candle.MinPrice)
		return candle, true
	}

	var closeVal decimal.Decimal
	switch {
	case k.has && index == k.lastIndex+1:
		candle, ok := pushCandle(index)
		if !ok {
			return decimal.ZERO
		}
		closeVal = candle.ClosePrice
	default:
		k.maxExt.reset()
		k.minExt.reset()
		start := math.Max(index-k.window+1, 0)
		var lastCandle *series.Candle
		for i := start; i <= index; i++ {
			candle, ok := pushCandle(i)
			if !ok {
				if i == index {
					return decimal.ZERO
				}
				continue
			}
			lastCandle = candle
		}
		if lastCandle == nil {
			return decimal.ZERO
		}
		closeVal = lastCandle.ClosePrice
	}

	maxVal, maxOk := k.maxExt.front()
	minVal, minOk := k.minExt.front()
	if !maxOk || !minOk {
		return decimal.ZERO
	}

	k.lastIndex = index
	k.has = true
	k.lastHasVal = true
	if minVal.EQ(maxVal) {
		k.lastValue = decimal.New(flatStochasticValue)
		return k.lastValue
	}
	k.lastValue = closeVal.Sub(minVal).Div(maxVal.Sub(minVal)).Mul(k.hundred)
	return k.lastValue
}

// dIndicator -- slow stochastic %D is an SMA of %K; the SMA is constructed
// once so its rolling state is retained across calls.
type dIndicator struct {
	k      Indicator
	window int
	sma    Indicator
}

// NewSlowStochasticIndicator returns a derivative Indicator which returns the slow stochastic indicator (%D) for the
// given window.
// https://www.investopedia.com/terms/s/stochasticoscillator.asp
func NewSlowStochasticIndicator(k Indicator, window int) Indicator {
	return &dIndicator{k: k, window: window, sma: NewSimpleMovingAverage(k, window)}
}

func (d *dIndicator) Calculate(index int) decimal.Decimal {
	if d.sma == nil {
		return NewSimpleMovingAverage(d.k, d.window).Calculate(index)
	}
	return d.sma.Calculate(index)
}
