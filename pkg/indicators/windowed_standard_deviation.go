package indicators

import (
	"sync"

	"github.com/irfndi/goflux/pkg/decimal"
)

// windowedStandardDeviationIndicator computes the standard deviation over a
// sliding window in O(1) amortized time per index for sequential access,
// maintaining rolling sum and sum-of-squares over a ring buffer. It
// preserves the historical semantics for index < window-1: the average is
// the SMA value (ZERO during warmup) and the window is partial
// ([0, index]), so the deviation is measured around ZERO.
type windowedStandardDeviationIndicator struct {
	Indicator
	window    int
	windowDec decimal.Decimal

	mu        sync.Mutex
	win       *slidingWindow
	lastIndex int
	has       bool
	lastValue decimal.Decimal
}

// NewWindowedStandardDeviationIndicator returns a indicator which calculates the standard deviation of the underlying
// indicator over a window
func NewWindowedStandardDeviationIndicator(ind Indicator, window int) Indicator {
	window = safeWindow(window)
	return &windowedStandardDeviationIndicator{
		Indicator: ind,
		window:    window,
		windowDec: decimal.NewFromInt(int64(window)),
	}
}

func (sdi *windowedStandardDeviationIndicator) Calculate(index int) decimal.Decimal {
	if sdi.Indicator == nil || index < 0 {
		return decimal.ZERO
	}

	sdi.mu.Lock()
	defer sdi.mu.Unlock()

	if sdi.has && index == sdi.lastIndex {
		return sdi.lastValue
	}
	if sdi.win == nil {
		sdi.win = newSlidingWindow(sdi.window)
	}

	switch {
	case sdi.has && index == sdi.lastIndex+1:
		sdi.win.pushBack(sdi.Indicator.Calculate(index))
	case sdi.has && index == sdi.lastIndex-1 && index < sdi.window-1:
		// Partial-window warmup, stepping backward: shrink the window.
		sdi.win.popNewest()
	case sdi.has && index == sdi.lastIndex-1 && sdi.win.count == sdi.window:
		sdi.win.pushFront(sdi.Indicator.Calculate(index - sdi.window + 1))
	default:
		sdi.win.reset()
		start := index - sdi.window + 1
		if start < 0 {
			start = 0
		}
		for i := start; i <= index; i++ {
			sdi.win.pushBack(sdi.Indicator.Calculate(i))
		}
	}

	sdi.lastIndex = index
	sdi.has = true
	sdi.lastValue = sdi.standardDeviationLocked(index)
	return sdi.lastValue
}

func (sdi *windowedStandardDeviationIndicator) standardDeviationLocked(index int) decimal.Decimal {
	count := sdi.win.count
	if count == 0 {
		return decimal.ZERO
	}
	countDec := decimal.NewFromInt(int64(count))
	mean := decimal.ZERO
	if index >= sdi.window-1 {
		mean = sdi.win.sum.Div(sdi.windowDec)
	}
	variance := sdi.win.sumSq.Div(countDec).Sub(mean.Mul(mean))
	if variance.IsNegative() {
		variance = decimal.ZERO
	}
	return variance.Sqrt()
}
