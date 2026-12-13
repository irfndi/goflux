package indicators

import (
	"sync"

	"github.com/irfndi/goflux/pkg/decimal"
	"github.com/irfndi/goflux/pkg/series"
)

// mfiIndicator maintains rolling positive/negative money-flow sums over the
// window, so sequential scans cost O(1) amortized time per bar instead of
// O(window). Backward-by-one steps use pushFront; any other jump reloads
// the window directly.
type mfiIndicator struct {
	Indicator
	series *series.TimeSeries
	high   Indicator
	low    Indicator
	close  Indicator
	volume Indicator
	window int

	mu        sync.Mutex
	winPos    *slidingWindow
	winNeg    *slidingWindow
	lastIndex int
	has       bool
	lastValue decimal.Decimal
}

func NewMFIIndicator(s *series.TimeSeries, window int) Indicator {
	return &mfiIndicator{
		series: s,
		high:   NewHighPriceIndicator(s),
		low:    NewLowPriceIndicator(s),
		close:  NewClosePriceIndicator(s),
		volume: NewVolumeIndicator(s),
		window: window,
	}
}

// flowsAt returns the (positive, negative) money flow attributed to idx.
func (mfi *mfiIndicator) flowsAt(idx int) (positive, negative decimal.Decimal) {
	typicalPrice := mfi.calculateTypicalPrice(idx)
	prevTypicalPrice := mfi.calculateTypicalPrice(idx - 1)
	volume := mfi.volume.Calculate(idx)

	rawMoneyFlow := typicalPrice.Mul(volume)

	if typicalPrice.GT(prevTypicalPrice) {
		positive = rawMoneyFlow
	} else if typicalPrice.LT(prevTypicalPrice) {
		negative = rawMoneyFlow
	}
	return positive, negative
}

func (mfi *mfiIndicator) pushFlowsBack(idx int) {
	pos, neg := mfi.flowsAt(idx)
	mfi.winPos.pushBack(pos)
	mfi.winNeg.pushBack(neg)
}

func (mfi *mfiIndicator) pushFlowsFront(idx int) {
	pos, neg := mfi.flowsAt(idx)
	mfi.winPos.pushFront(pos)
	mfi.winNeg.pushFront(neg)
}

func (mfi *mfiIndicator) Calculate(index int) decimal.Decimal {
	if index < mfi.window {
		return decimal.ZERO
	}
	if mfi.window < 1 {
		// Degenerate window: the historical loop summed nothing, which
		// falls into the both-flows-zero branch below.
		return decimal.New(50)
	}

	mfi.mu.Lock()
	defer mfi.mu.Unlock()

	if mfi.has && index == mfi.lastIndex {
		return mfi.lastValue
	}
	if mfi.winPos == nil {
		mfi.winPos = newSlidingWindow(mfi.window)
		mfi.winNeg = newSlidingWindow(mfi.window)
	}

	switch {
	case mfi.has && index == mfi.lastIndex+1:
		mfi.pushFlowsBack(index)
	case mfi.has && index == mfi.lastIndex-1 && mfi.winPos.count == mfi.window:
		mfi.pushFlowsFront(index - mfi.window + 1)
	default:
		mfi.winPos.reset()
		mfi.winNeg.reset()
		for i := index - mfi.window + 1; i <= index; i++ {
			mfi.pushFlowsBack(i)
		}
	}

	mfi.lastIndex = index
	mfi.has = true
	mfi.lastValue = mfi.value()
	return mfi.lastValue
}

func (mfi *mfiIndicator) value() decimal.Decimal {
	positiveFlow := mfi.winPos.sum
	negativeFlow := mfi.winNeg.sum

	if negativeFlow.Zero() {
		if positiveFlow.Zero() {
			return decimal.New(50)
		}
		return decimal.New(100)
	}

	moneyFlowRatio := positiveFlow.Div(negativeFlow)
	return decimal.New(100).Sub(decimal.New(100).Div(moneyFlowRatio.Add(decimal.ONE)))
}

func (mfi *mfiIndicator) calculateTypicalPrice(index int) decimal.Decimal {
	high := mfi.high.Calculate(index)
	low := mfi.low.Calculate(index)
	close := mfi.close.Calculate(index)

	return high.Add(low).Add(close).Div(decimal.New(3))
}
