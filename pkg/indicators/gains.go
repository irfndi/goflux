package indicators

import (
	"sync"

	"github.com/irfndi/goflux/pkg/decimal"
)

type gainLossIndicator struct {
	Indicator
	coefficient decimal.Decimal
}

// NewGainIndicator returns a derivative indicator that returns the gains in the underlying indicator in the last bar,
// if any. If the delta is negative, zero is returned
func NewGainIndicator(indicator Indicator) Indicator {
	return gainLossIndicator{
		Indicator:   indicator,
		coefficient: decimal.ONE,
	}
}

// NewLossIndicator returns a derivative indicator that returns the losses in the underlying indicator in the last bar,
// if any. If the delta is positive, zero is returned
func NewLossIndicator(indicator Indicator) Indicator {
	return gainLossIndicator{
		Indicator:   indicator,
		coefficient: decimal.ONE.Neg(),
	}
}

func (gli gainLossIndicator) Calculate(index int) decimal.Decimal {
	if index == 0 {
		return decimal.ZERO
	}

	delta := gli.Indicator.Calculate(index).Sub(gli.Indicator.Calculate(index - 1)).Mul(gli.coefficient)
	if delta.GT(decimal.ZERO) {
		return delta
	}

	return decimal.ZERO
}

// cumulativeIndicator sums per-bar gains (or losses) over a trailing
// window, maintained as a rolling sum over a ring buffer of per-bar gain
// values: O(1) amortized per index instead of O(window) source calls.
type cumulativeIndicator struct {
	Indicator
	window int
	mult   decimal.Decimal

	mu        sync.Mutex
	win       *slidingWindow
	lastIndex int
	has       bool
	lastValue decimal.Decimal
}

// NewCumulativeGainsIndicator returns a derivative indicator which returns all gains made in a base indicator for a given
// window.
func NewCumulativeGainsIndicator(indicator Indicator, window int) Indicator {
	return &cumulativeIndicator{
		Indicator: indicator,
		window:    window,
		mult:      decimal.ONE,
	}
}

// NewCumulativeLossesIndicator returns a derivative indicator which returns all losses in a base indicator for a given
// window.
func NewCumulativeLossesIndicator(indicator Indicator, window int) Indicator {
	return &cumulativeIndicator{
		Indicator: indicator,
		window:    window,
		mult:      decimal.ONE.Neg(),
	}
}

// gainAt returns the gain (or loss, when mult is negative) produced by
// bar i relative to bar i-1, or ZERO when the move is in the other
// direction or i < 1.
func (ci *cumulativeIndicator) gainAt(i int) decimal.Decimal {
	if i < 1 {
		return decimal.ZERO
	}
	diff := ci.Indicator.Calculate(i).Sub(ci.Indicator.Calculate(i - 1))
	signed := diff.Mul(ci.mult)
	if signed.GT(decimal.ZERO) {
		return diff.Abs()
	}
	return decimal.ZERO
}

func (ci *cumulativeIndicator) Calculate(index int) decimal.Decimal {
	if ci.window < 1 || index < 1 {
		return decimal.ZERO
	}

	ci.mu.Lock()
	defer ci.mu.Unlock()

	if ci.has && index == ci.lastIndex {
		return ci.lastValue
	}
	if ci.win == nil {
		ci.win = newSlidingWindow(ci.window)
	}

	switch {
	case ci.has && index == ci.lastIndex+1:
		ci.win.pushBack(ci.gainAt(index))
	case ci.has && index == ci.lastIndex-1 && ci.win.count == ci.window:
		ci.win.pushFront(ci.gainAt(index - ci.window + 1))
	case ci.has && index == ci.lastIndex-1 && ci.win.count < ci.window:
		// Partial window at the start of the series: drop the newest.
		ci.win.popNewest()
	default:
		ci.win.reset()
		start := index - ci.window + 1
		if start < 1 {
			start = 1
		}
		for i := start; i <= index; i++ {
			ci.win.pushBack(ci.gainAt(i))
		}
	}

	ci.lastIndex = index
	ci.has = true
	ci.lastValue = ci.win.sum
	return ci.lastValue
}

type percentChangeIndicator struct {
	Indicator
}

// NewPercentChangeIndicator returns a derivative indicator which returns the percent change (positive or negative)
// made in a base indicator up until the given indicator
func NewPercentChangeIndicator(indicator Indicator) Indicator {
	return percentChangeIndicator{indicator}
}

func (pgi percentChangeIndicator) Calculate(index int) decimal.Decimal {
	if index == 0 {
		return decimal.ZERO
	}

	cp := pgi.Indicator.Calculate(index)
	cplast := pgi.Indicator.Calculate(index - 1)
	return cp.Div(cplast).Sub(decimal.ONE)
}
