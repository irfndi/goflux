package indicators

import (
	"sync"

	"github.com/irfndi/goflux/pkg/decimal"
	"github.com/irfndi/goflux/pkg/series"
)

// vortexIndicator maintains rolling sums of true range and +/- vortex
// movement over the period window, so sequential scans are O(1) amortized
// per index instead of O(period) indicator calls per index.
type vortexIndicator struct {
	Indicator
	series *series.TimeSeries
	high   Indicator
	low    Indicator
	close  Indicator
	period int

	mu         sync.Mutex
	winTR      *slidingWindow
	winPlusVM  *slidingWindow
	winMinusVM *slidingWindow
	lastIndex  int
	has        bool
	lastValue  decimal.Decimal
}

func NewVortexIndicator(s *series.TimeSeries, period int) Indicator {
	return &vortexIndicator{
		series: s,
		high:   NewHighPriceIndicator(s),
		low:    NewLowPriceIndicator(s),
		close:  NewClosePriceIndicator(s),
		period: period,
	}
}

// tripleAt computes (true range, +VM, -VM) at idx. ok is false when the
// candle at idx (or its predecessor) is missing.
func (v *vortexIndicator) tripleAt(idx int) (tr, plusVM, minusVM decimal.Decimal, ok bool) {
	candle, prev := v.series.GetCandlePair(idx)
	if candle == nil || prev == nil {
		return decimal.ZERO, decimal.ZERO, decimal.ZERO, false
	}
	high := candle.MaxPrice
	low := candle.MinPrice
	prevClose := prev.ClosePrice

	tr = high.Sub(low)
	if d := high.Sub(prevClose).Abs(); d.GT(tr) {
		tr = d
	}
	if d := low.Sub(prevClose).Abs(); d.GT(tr) {
		tr = d
	}
	plusVM = high.Sub(prev.MinPrice).Abs()
	minusVM = prev.MaxPrice.Sub(low).Abs()
	return tr, plusVM, minusVM, true
}

func (v *vortexIndicator) pushTriple(idx int) {
	tr, plusVM, minusVM, ok := v.tripleAt(idx)
	if !ok {
		tr, plusVM, minusVM = decimal.ZERO, decimal.ZERO, decimal.ZERO
	}
	v.winTR.pushBack(tr)
	v.winPlusVM.pushBack(plusVM)
	v.winMinusVM.pushBack(minusVM)
}

func (v *vortexIndicator) pushTripleFront(idx int) {
	tr, plusVM, minusVM, ok := v.tripleAt(idx)
	if !ok {
		tr, plusVM, minusVM = decimal.ZERO, decimal.ZERO, decimal.ZERO
	}
	v.winTR.pushFront(tr)
	v.winPlusVM.pushFront(plusVM)
	v.winMinusVM.pushFront(minusVM)
}

func (v *vortexIndicator) Calculate(index int) decimal.Decimal {
	if v == nil || v.series == nil || v.period < 1 || index < v.period {
		return decimal.ZERO
	}

	v.mu.Lock()
	defer v.mu.Unlock()

	if v.has && index == v.lastIndex {
		return v.lastValue
	}
	if v.winTR == nil {
		v.winTR = newSlidingWindow(v.period)
		v.winPlusVM = newSlidingWindow(v.period)
		v.winMinusVM = newSlidingWindow(v.period)
	}

	switch {
	case v.has && index == v.lastIndex+1:
		v.pushTriple(index)
	case v.has && index == v.lastIndex-1 && v.winTR.count == v.period:
		v.pushTripleFront(index - v.period + 1)
	default:
		v.winTR.reset()
		v.winPlusVM.reset()
		v.winMinusVM.reset()
		for i := index - v.period + 1; i <= index; i++ {
			v.pushTriple(i)
		}
	}

	v.lastIndex = index
	v.has = true

	trueRange := v.winTR.sum
	if trueRange.Zero() {
		v.lastValue = decimal.ZERO
		return v.lastValue
	}
	v.lastValue = v.winPlusVM.sum.Div(trueRange).Sub(v.winMinusVM.sum.Div(trueRange))
	return v.lastValue
}
