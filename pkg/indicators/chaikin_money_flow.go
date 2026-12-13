package indicators

import (
	"strconv"
	"sync"

	"github.com/irfndi/goflux/pkg/decimal"
	"github.com/irfndi/goflux/pkg/series"
	"github.com/irfndi/goflux/pkg/telemetry"
)

// ChaikinMoneyFlow calculates the Chaikin Money Flow indicator.
// It measures the amount of Money Flow Volume over a given window.
// Values range between -1 and +1.
// Positive values indicate buying pressure, negative values selling pressure.
//
// The indicator maintains rolling money-flow-volume and volume sums over
// the window, so sequential scans cost O(1) amortized time per bar instead
// of O(window). Backward-by-one steps use pushFront; any other jump reloads
// the window directly.
type chaikinMoneyFlow struct {
	series *series.TimeSeries
	window int

	mu        sync.Mutex
	winMFV    *slidingWindow
	winVolume *slidingWindow
	lastIndex int
	has       bool
	lastValue decimal.Decimal
}

// NewChaikinMoneyFlowIndicator returns a Chaikin Money Flow indicator.
// The CMF is calculated as: Sum(Money Flow Volume, window) / Sum(Volume, window).
// Panics if window < 1.
func NewChaikinMoneyFlowIndicator(s *series.TimeSeries, window int) Indicator {
	if window < 1 {
		panic("goflux: Chaikin Money Flow window must be >= 1")
	}
	telemetry.ReportUsage("ChaikinMoneyFlow", map[string]string{"window": strconv.Itoa(window)})
	return &chaikinMoneyFlow{series: s, window: window}
}

// flowsAt returns (money flow volume, volume) at idx. A missing candle
// contributes zeros, matching the historical loop's skip.
func (cmf *chaikinMoneyFlow) flowsAt(idx int) (mfv, volume decimal.Decimal) {
	candle := cmf.series.GetCandle(idx)
	if candle == nil {
		return decimal.ZERO, decimal.ZERO
	}
	high := candle.MaxPrice
	low := candle.MinPrice
	close := candle.ClosePrice
	volume = candle.Volume

	highLow := high.Sub(low)
	var mfm decimal.Decimal
	if highLow.IsZero() {
		mfm = decimal.ZERO
	} else {
		mfm = close.Sub(low).Sub(high.Sub(close)).Div(highLow)
	}

	return mfm.Mul(volume), volume
}

func (cmf *chaikinMoneyFlow) pushFlowsBack(idx int) {
	mfv, volume := cmf.flowsAt(idx)
	cmf.winMFV.pushBack(mfv)
	cmf.winVolume.pushBack(volume)
}

func (cmf *chaikinMoneyFlow) pushFlowsFront(idx int) {
	mfv, volume := cmf.flowsAt(idx)
	cmf.winMFV.pushFront(mfv)
	cmf.winVolume.pushFront(volume)
}

func (cmf *chaikinMoneyFlow) Calculate(index int) decimal.Decimal {
	if cmf == nil || cmf.series == nil {
		return decimal.ZERO
	}

	length := cmf.series.Length()
	if index < 0 || index >= length {
		return decimal.ZERO
	}

	if index < cmf.window-1 {
		return decimal.ZERO
	}

	cmf.mu.Lock()
	defer cmf.mu.Unlock()

	if cmf.has && index == cmf.lastIndex {
		return cmf.lastValue
	}
	if cmf.winMFV == nil {
		cmf.winMFV = newSlidingWindow(cmf.window)
		cmf.winVolume = newSlidingWindow(cmf.window)
	}

	switch {
	case cmf.has && index == cmf.lastIndex+1:
		cmf.pushFlowsBack(index)
	case cmf.has && index == cmf.lastIndex-1 && cmf.winMFV.count == cmf.window:
		cmf.pushFlowsFront(index - cmf.window + 1)
	default:
		cmf.winMFV.reset()
		cmf.winVolume.reset()
		for i := index - cmf.window + 1; i <= index; i++ {
			cmf.pushFlowsBack(i)
		}
	}

	cmf.lastIndex = index
	cmf.has = true
	if cmf.winVolume.sum.IsZero() {
		cmf.lastValue = decimal.ZERO
	} else {
		cmf.lastValue = cmf.winMFV.sum.Div(cmf.winVolume.sum)
	}
	return cmf.lastValue
}
