package indicators

import (
	"math"
	"sync"

	"github.com/irfndi/goflux/pkg/decimal"
)

// NewMaximumValueIndicator returns a derivative Indicator which returns the maximum value
// present in a given window. Use a window value of -1 to include all values in the
// underlying indicator.
func NewMaximumValueIndicator(ind Indicator, window int) Indicator {
	return &maximumValueIndicator{
		indicator: ind,
		window:    window,
		ext:       newSlidingExtremum(true, window),
		initVal:   decimal.New(math.Inf(-1)),
	}
}

type maximumValueIndicator = slidingExtremumIndicator

// slidingExtremumIndicator returns the maximum (or minimum) of a source
// indicator over a sliding window in O(1) amortized time per index for
// sequential access (monotonic deque), and maintains a running extremum in
// expanding-window mode (window <= 0).
type slidingExtremumIndicator struct {
	indicator Indicator
	window    int
	ext       slidingExtremum
	initVal   decimal.Decimal

	mu        sync.Mutex
	best      decimal.Decimal // expanding mode
	lastIndex int
	has       bool
	lastValue decimal.Decimal
}

func (sei *slidingExtremumIndicator) better(v, current decimal.Decimal) bool {
	if sei.ext.isMax {
		return v.GT(current)
	}
	return v.LT(current)
}

func (sei *slidingExtremumIndicator) Calculate(index int) decimal.Decimal {
	if sei.indicator == nil {
		return sei.initVal
	}
	if index < 0 {
		return sei.initVal
	}

	sei.mu.Lock()
	defer sei.mu.Unlock()

	if sei.has && index == sei.lastIndex {
		return sei.lastValue
	}

	if sei.window > 0 {
		switch {
		case sei.has && index == sei.lastIndex+1:
			sei.ext.push(index, sei.indicator.Calculate(index))
		default:
			sei.ext.reset()
			start := index - sei.window + 1
			if start < 0 {
				start = 0
			}
			for i := start; i <= index; i++ {
				sei.ext.push(i, sei.indicator.Calculate(i))
			}
		}
		sei.lastValue, _ = sei.ext.front()
	} else {
		switch {
		case sei.has && index > sei.lastIndex:
			for i := sei.lastIndex + 1; i <= index; i++ {
				if v := sei.indicator.Calculate(i); sei.better(v, sei.best) {
					sei.best = v
				}
			}
		default:
			sei.best = sei.initVal
			for i := 0; i <= index; i++ {
				if v := sei.indicator.Calculate(i); sei.better(v, sei.best) {
					sei.best = v
				}
			}
		}
		sei.lastValue = sei.best
	}

	sei.lastIndex = index
	sei.has = true
	return sei.lastValue
}
