package indicators

import (
	"sync"

	"github.com/irfndi/goflux/pkg/decimal"
)

// meanDeviationIndicator averages |x - mean(x)| over the trailing window.
// The window values are kept in a rolling ring buffer so sequential access
// costs O(window) arithmetic with no repeated source calls (previously the
// source was re-queried for every element of every window).
type meanDeviationIndicator struct {
	Indicator
	window    int
	windowDec decimal.Decimal

	mu        sync.Mutex
	win       *slidingWindow
	lastIndex int
	has       bool
	lastValue decimal.Decimal
}

// NewMeanDeviationIndicator returns a derivative Indicator which returns the mean deviation of a base indicator
// in a given window. Mean deviation is an average of all values on the base indicator from the mean of that indicator.
func NewMeanDeviationIndicator(indicator Indicator, window int) Indicator {
	window = safeWindow(window)
	return &meanDeviationIndicator{
		Indicator: indicator,
		window:    window,
		windowDec: decimal.NewFromInt(int64(window)),
	}
}

func (mdi *meanDeviationIndicator) Calculate(index int) decimal.Decimal {
	if mdi.Indicator == nil || index < mdi.window-1 {
		return decimal.ZERO
	}

	mdi.mu.Lock()
	defer mdi.mu.Unlock()

	if mdi.has && index == mdi.lastIndex {
		return mdi.lastValue
	}
	if mdi.win == nil {
		mdi.win = newSlidingWindow(mdi.window)
	}

	switch {
	case mdi.has && index == mdi.lastIndex+1:
		mdi.win.pushBack(mdi.Indicator.Calculate(index))
	case mdi.has && index == mdi.lastIndex-1 && mdi.win.count == mdi.window:
		mdi.win.pushFront(mdi.Indicator.Calculate(index - mdi.window + 1))
	default:
		mdi.win.reset()
		for i := index - mdi.window + 1; i <= index; i++ {
			mdi.win.pushBack(mdi.Indicator.Calculate(i))
		}
	}

	mdi.lastIndex = index
	mdi.has = true

	mean := mdi.win.sum.Div(mdi.windowDec)
	total := decimal.ZERO
	mdi.win.forEach(func(v decimal.Decimal) {
		total = total.Add(mean.Sub(v).Abs())
	})
	mdi.lastValue = total.Div(mdi.windowDec)
	return mdi.lastValue
}
