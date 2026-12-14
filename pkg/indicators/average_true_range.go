package indicators

import (
	"strconv"
	"sync"

	"github.com/irfndi/goflux/pkg/decimal"
	"github.com/irfndi/goflux/pkg/series"
	"github.com/irfndi/goflux/pkg/telemetry"
)

type averageTrueRangeIndicator struct {
	series    *series.TimeSeries
	window    int
	windowDec decimal.Decimal
	trueRange Indicator

	mu        sync.Mutex
	win       *slidingWindow
	lastIndex int
	has       bool
	lastValue decimal.Decimal
}

// NewAverageTrueRangeIndicator returns a base indicator that calculates the average true range of the
// underlying over a window. Panics if window < 2 (requires at least one true range value to average).
// https://www.investopedia.com/terms/a/atr.asp
func NewAverageTrueRangeIndicator(series *series.TimeSeries, window int) Indicator {
	if window < 2 {
		panic("goflux: ATR window must be >= 2")
	}
	telemetry.ReportUsage("ATR", map[string]string{"window": strconv.Itoa(window)})
	return &averageTrueRangeIndicator{
		series:    series,
		window:    window,
		windowDec: decimal.NewFromInt(int64(window)),
		trueRange: NewTrueRangeIndicator(series),
	}
}

func (atr *averageTrueRangeIndicator) Calculate(index int) decimal.Decimal {
	if atr.series == nil || index < atr.window-1 || index >= atr.series.Length() {
		return decimal.ZERO
	}

	atr.mu.Lock()
	defer atr.mu.Unlock()

	if atr.has && index == atr.lastIndex {
		return atr.lastValue
	}
	if atr.win == nil {
		atr.win = newSlidingWindow(atr.window)
	}

	switch {
	case atr.has && index == atr.lastIndex+1:
		atr.win.pushBack(atr.trueRange.Calculate(index))
	case atr.has && index == atr.lastIndex-1 && atr.win.count == atr.window:
		atr.win.pushFront(atr.trueRange.Calculate(index - atr.window + 1))
	default:
		atr.win.reset()
		for i := index - atr.window + 1; i <= index; i++ {
			atr.win.pushBack(atr.trueRange.Calculate(i))
		}
	}

	atr.lastIndex = index
	atr.has = true
	atr.lastValue = atr.win.sum.Div(atr.windowDec)
	return atr.lastValue
}
