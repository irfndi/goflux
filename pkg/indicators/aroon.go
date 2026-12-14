package indicators

import (
	"math"
	"sync"

	"github.com/irfndi/goflux/pkg/decimal"
)

type aroonIndicator struct {
	mu        sync.Mutex
	indicator Indicator
	window    int
	direction decimal.Decimal
	lowIndex  int
	// forIndex is the index lowIndex was computed for. The cached extremum
	// may only be reused for that same index or the next one: reuse across
	// larger jumps (or backward jumps) would miss bars that entered the
	// window in between, so those queries take the full-scan path.
	forIndex int
}

func (ai *aroonIndicator) Calculate(index int) decimal.Decimal {
	if ai == nil || ai.indicator == nil || index < 0 || index < ai.window-1 {
		return decimal.ZERO
	}

	ai.mu.Lock()
	defer ai.mu.Unlock()

	oneHundred := decimal.New(100)
	ai.lowIndex = ai.findLowIndex(index)
	ai.forIndex = index
	pSince := decimal.New(float64(index - ai.lowIndex))
	windowAsDecimal := decimal.New(float64(ai.window))

	return windowAsDecimal.Sub(pSince).Div(windowAsDecimal).Mul(oneHundred)
}

// findLowIndex must be called with ai.mu held.
func (ai *aroonIndicator) findLowIndex(index int) int {
	windowStart := index + 1 - ai.window
	cacheValid := ai.lowIndex >= windowStart && ai.lowIndex <= index &&
		(index == ai.forIndex || index == ai.forIndex+1)
	if !cacheValid {
		lv := decimal.New(math.MaxFloat64)
		lowIndex := -1
		for i := (index + 1) - ai.window; i <= index; i++ {
			value := ai.indicator.Calculate(i).Mul(ai.direction)
			if value.LT(lv) {
				lv = value
				lowIndex = i
			}
		}

		return lowIndex
	}

	v1 := ai.indicator.Calculate(index).Mul(ai.direction)
	v2 := ai.indicator.Calculate(ai.lowIndex).Mul(ai.direction)

	if v1.LT(v2) {
		return index
	}

	return ai.lowIndex
}

// NewAroonUpIndicator returns a derivative indicator that will return a value based on
// the number of ticks since the highest price in the window
// https://www.investopedia.com/terms/a/aroon.asp
//
// Note: this indicator should be constructed with a either a HighPriceIndicator or a derivative thereof
func NewAroonUpIndicator(indicator Indicator, window int) Indicator {
	window = safeWindow(window)
	return &aroonIndicator{
		indicator: indicator,
		window:    window,
		direction: decimal.ONE.Neg(),
		lowIndex:  -1,
		forIndex:  -1,
	}
}

// NewAroonDownIndicator returns a derivative indicator that will return a value based on
// the number of ticks since the lowest price in the window
// https://www.investopedia.com/terms/a/aroon.asp
//
// Note: this indicator should be constructed with a either a LowPriceIndicator or a derivative thereof
func NewAroonDownIndicator(indicator Indicator, window int) Indicator {
	window = safeWindow(window)
	return &aroonIndicator{
		indicator: indicator,
		window:    window,
		direction: decimal.ONE,
		lowIndex:  -1,
		forIndex:  -1,
	}
}
