package indicators

import (
	"sync"

	"github.com/irfndi/goflux/pkg/decimal"
	"github.com/irfndi/goflux/pkg/series"
)

// ultimateOscillatorIndicator maintains rolling sums of buying pressure and
// true range over each of the three periods, so sequential scans cost O(1)
// amortized time per bar instead of O(p1+p2+p3). Backward-by-one steps use
// pushFront (or popNewest for a still-partial window whose left edge is
// index 1, matching the historical loop that stops at idx <= 0); any other
// jump reloads the windows directly.
type ultimateOscillatorIndicator struct {
	Indicator
	series  *series.TimeSeries
	close   Indicator
	high    Indicator
	low     Indicator
	period1 int
	period2 int
	period3 int
	weight1 decimal.Decimal
	weight2 decimal.Decimal
	weight3 decimal.Decimal

	mu        sync.Mutex
	winBP1    *slidingWindow
	winTR1    *slidingWindow
	winBP2    *slidingWindow
	winTR2    *slidingWindow
	winBP3    *slidingWindow
	winTR3    *slidingWindow
	lastIndex int
	has       bool
	lastValue decimal.Decimal
}

func NewUltimateOscillatorIndicator(s *series.TimeSeries, period1, period2, period3 int) Indicator {
	uo := &ultimateOscillatorIndicator{
		series:  s,
		close:   NewClosePriceIndicator(s),
		high:    NewHighPriceIndicator(s),
		low:     NewLowPriceIndicator(s),
		period1: period1,
		period2: period2,
		period3: period3,
	}

	totalWeight := decimal.New(float64(period1 + period2 + period3))
	uo.weight1 = decimal.New(float64(period1)).Div(totalWeight)
	uo.weight2 = decimal.New(float64(period2)).Div(totalWeight)
	uo.weight3 = decimal.New(float64(period3)).Div(totalWeight)

	return uo
}

// pairAt computes (buying pressure, true range) at idx, for idx >= 1.
func (uo *ultimateOscillatorIndicator) pairAt(idx int) (bp, tr decimal.Decimal) {
	currentClose := uo.close.Calculate(idx)
	currentLow := uo.low.Calculate(idx)
	currentHigh := uo.high.Calculate(idx)
	prevClose := uo.close.Calculate(idx - 1)

	// True Low = Min(current low, previous close)
	trueLow := currentLow
	if prevClose.LT(trueLow) {
		trueLow = prevClose
	}

	// Buying Pressure = current close - true low
	bp = currentClose.Sub(trueLow)

	// True Range = Max(current high, previous close) - true low
	trueHigh := currentHigh
	if prevClose.GT(trueHigh) {
		trueHigh = prevClose
	}
	tr = trueHigh.Sub(trueLow)
	return bp, tr
}

func (uo *ultimateOscillatorIndicator) pushPairBack(winBP, winTR *slidingWindow, idx int) {
	bp, tr := uo.pairAt(idx)
	winBP.pushBack(bp)
	winTR.pushBack(tr)
}

// pushPairFront steps one window pair backward to newIndex. When the
// window's left edge is already index 1 (partial window), the target window
// shares that edge, so the newest entry is dropped instead.
func (uo *ultimateOscillatorIndicator) pushPairFront(winBP, winTR *slidingWindow, period, newIndex int) {
	desiredLeft := newIndex - period + 1
	if desiredLeft < 1 {
		desiredLeft = 1
	}
	currentLeft := uo.lastIndex - winBP.count + 1
	if currentLeft == desiredLeft {
		winBP.popNewest()
		winTR.popNewest()
		return
	}
	bp, tr := uo.pairAt(desiredLeft)
	winBP.pushFront(bp)
	winTR.pushFront(tr)
}

func (uo *ultimateOscillatorIndicator) Calculate(index int) decimal.Decimal {
	maxPeriod := uo.period3
	if index < maxPeriod {
		return decimal.ZERO
	}

	uo.mu.Lock()
	defer uo.mu.Unlock()

	if uo.has && index == uo.lastIndex {
		return uo.lastValue
	}
	if uo.winBP1 == nil {
		uo.winBP1 = newSlidingWindow(uo.period1)
		uo.winTR1 = newSlidingWindow(uo.period1)
		uo.winBP2 = newSlidingWindow(uo.period2)
		uo.winTR2 = newSlidingWindow(uo.period2)
		uo.winBP3 = newSlidingWindow(uo.period3)
		uo.winTR3 = newSlidingWindow(uo.period3)
	}

	switch {
	case uo.has && index == uo.lastIndex+1:
		if uo.period1 >= 1 {
			uo.pushPairBack(uo.winBP1, uo.winTR1, index)
		}
		if uo.period2 >= 1 {
			uo.pushPairBack(uo.winBP2, uo.winTR2, index)
		}
		if uo.period3 >= 1 {
			uo.pushPairBack(uo.winBP3, uo.winTR3, index)
		}
	case uo.has && index == uo.lastIndex-1:
		if uo.period1 >= 1 {
			uo.pushPairFront(uo.winBP1, uo.winTR1, uo.period1, index)
		}
		if uo.period2 >= 1 {
			uo.pushPairFront(uo.winBP2, uo.winTR2, uo.period2, index)
		}
		if uo.period3 >= 1 {
			uo.pushPairFront(uo.winBP3, uo.winTR3, uo.period3, index)
		}
	default:
		uo.reloadPair(uo.winBP1, uo.winTR1, uo.period1, index)
		uo.reloadPair(uo.winBP2, uo.winTR2, uo.period2, index)
		uo.reloadPair(uo.winBP3, uo.winTR3, uo.period3, index)
	}

	uo.lastIndex = index
	uo.has = true
	uo.lastValue = uo.weight1.Mul(uo.average(uo.period1, uo.winBP1, uo.winTR1, index)).
		Add(uo.weight2.Mul(uo.average(uo.period2, uo.winBP2, uo.winTR2, index))).
		Add(uo.weight3.Mul(uo.average(uo.period3, uo.winBP3, uo.winTR3, index))).
		Mul(decimal.New(100))
	return uo.lastValue
}

func (uo *ultimateOscillatorIndicator) reloadPair(winBP, winTR *slidingWindow, period, index int) {
	winBP.reset()
	winTR.reset()
	if period < 1 {
		return
	}
	start := index - period + 1
	if start < 1 {
		start = 1
	}
	for i := start; i <= index; i++ {
		uo.pushPairBack(winBP, winTR, i)
	}
}

// average mirrors the historical calculateAverage: ZERO when index < period
// or the true-range sum over the window is zero.
func (uo *ultimateOscillatorIndicator) average(period int, winBP, winTR *slidingWindow, index int) decimal.Decimal {
	if period < 1 || index < period {
		return decimal.ZERO
	}
	if winTR.sum.Zero() {
		return decimal.ZERO
	}
	return winBP.sum.Div(winTR.sum)
}
