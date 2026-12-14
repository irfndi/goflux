package indicators

import (
	"strconv"
	"sync"

	"github.com/irfndi/goflux/pkg/decimal"
	"github.com/irfndi/goflux/pkg/telemetry"
)

// smaIndicator computes a simple moving average in O(1) amortized time per
// index for sequential (ascending or descending-by-one) access patterns,
// using a rolling window sum. Random jumps reload the window directly.
// The window is seeded lazily on first use.
type smaIndicator struct {
	indicator Indicator
	window    int
	windowDec decimal.Decimal

	mu        sync.Mutex
	win       *slidingWindow
	lastIndex int
	has       bool
	lastValue decimal.Decimal
}

// NewSimpleMovingAverage returns a derivative Indicator which returns the average of the current value and preceding
// values in the given windowSize.
func NewSimpleMovingAverage(indicator Indicator, window int) Indicator {
	window = safeWindow(window)
	telemetry.ReportUsage("SMA", map[string]string{"window": strconv.Itoa(window)})
	return &smaIndicator{
		indicator: indicator,
		window:    window,
		windowDec: decimal.NewFromInt(int64(window)),
	}
}

func (sma *smaIndicator) Calculate(index int) decimal.Decimal {
	if index < 0 || sma.indicator == nil {
		return decimal.ZERO
	}
	if index < sma.window-1 {
		return decimal.ZERO
	}

	sma.mu.Lock()
	defer sma.mu.Unlock()

	if sma.has && index == sma.lastIndex {
		return sma.lastValue
	}
	if sma.win == nil {
		sma.win = newSlidingWindow(sma.window)
	}

	switch {
	case sma.has && index == sma.lastIndex+1:
		sma.win.pushBack(sma.indicator.Calculate(index))
	case sma.has && index == sma.lastIndex-1 && sma.win.count == sma.window:
		sma.win.pushFront(sma.indicator.Calculate(index - sma.window + 1))
	default:
		sma.win.reset()
		for i := index - sma.window + 1; i <= index; i++ {
			sma.win.pushBack(sma.indicator.Calculate(i))
		}
	}

	sma.lastIndex = index
	sma.has = true
	sma.lastValue = sma.win.sum.Div(sma.windowDec)
	return sma.lastValue
}

func (sma *smaIndicator) Lookback() int {
	return sma.window - 1
}

func (sma *smaIndicator) Metadata() IndicatorMetadata {
	m, _ := GetMetadata("sma")
	return m
}
