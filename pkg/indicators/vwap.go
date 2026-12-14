package indicators

import (
	"sync"

	"github.com/irfndi/goflux/pkg/decimal"
	"github.com/irfndi/goflux/pkg/series"
)

type vwapIndicator struct {
	Indicator
	series       *series.TimeSeries
	typicalPrice Indicator
	volume       Indicator

	// prefixPV[i] / prefixV[i] are the cumulative sums of typical-price x
	// volume and of volume over [0, i], so Calculate is O(1) once the
	// prefix up to index has been built. (Previously the prefix was
	// re-summed from scratch on every call: O(n^2) for a full scan.)
	mu       sync.Mutex
	prefixPV []decimal.Decimal
	prefixV  []decimal.Decimal
}

// NewVWAPIndicator returns an indicator that calculates the Volume Weighted Average Price.
// This implementation is cumulative since the start of the time series.
// https://www.investopedia.com/terms/vwap.asp
func NewVWAPIndicator(s *series.TimeSeries) Indicator {
	return &vwapIndicator{
		series:       s,
		typicalPrice: NewTypicalPriceIndicator(s),
		volume:       NewVolumeIndicator(s),
		prefixPV:     make([]decimal.Decimal, 0),
		prefixV:      make([]decimal.Decimal, 0),
	}
}

func (v *vwapIndicator) Calculate(index int) decimal.Decimal {
	if v == nil || v.series == nil || index < 0 || index >= len(v.series.Candles) {
		return decimal.ZERO
	}

	v.mu.Lock()
	defer v.mu.Unlock()

	if index >= len(v.prefixPV) {
		sumPV := decimal.ZERO
		sumV := decimal.ZERO
		if n := len(v.prefixPV); n > 0 {
			sumPV = v.prefixPV[n-1]
			sumV = v.prefixV[n-1]
		}
		for i := len(v.prefixPV); i <= index; i++ {
			tp := v.typicalPrice.Calculate(i)
			vol := v.volume.Calculate(i)
			sumPV = sumPV.Add(tp.Mul(vol))
			sumV = sumV.Add(vol)
			v.prefixPV = append(v.prefixPV, sumPV)
			v.prefixV = append(v.prefixV, sumV)
		}
	}

	sumV := v.prefixV[index]
	if sumV.IsZero() {
		return decimal.ZERO
	}
	return v.prefixPV[index].Div(sumV)
}

type windowedVWAPIndicator struct {
	Indicator
	series       *series.TimeSeries
	typicalPrice Indicator
	volume       Indicator
	window       int

	mu        sync.Mutex
	winPV     *slidingWindow
	winV      *slidingWindow
	lastIndex int
	has       bool
	lastValue decimal.Decimal
}

// NewWindowedVWAPIndicator returns an indicator that calculates the VWAP over a fixed window.
func NewWindowedVWAPIndicator(s *series.TimeSeries, window int) Indicator {
	return &windowedVWAPIndicator{
		series:       s,
		typicalPrice: NewTypicalPriceIndicator(s),
		volume:       NewVolumeIndicator(s),
		window:       safeWindow(window),
	}
}

func (v *windowedVWAPIndicator) pushPair(i int) {
	tp := v.typicalPrice.Calculate(i)
	vol := v.volume.Calculate(i)
	pv := tp.Mul(vol)
	v.winPV.pushBack(pv)
	v.winV.pushBack(vol)
}

func (v *windowedVWAPIndicator) pushPairFront(i int) {
	tp := v.typicalPrice.Calculate(i)
	vol := v.volume.Calculate(i)
	pv := tp.Mul(vol)
	v.winPV.pushFront(pv)
	v.winV.pushFront(vol)
}

func (v *windowedVWAPIndicator) Calculate(index int) decimal.Decimal {
	if v == nil || v.series == nil || index < 0 || index >= len(v.series.Candles) || index < v.window-1 {
		return decimal.ZERO
	}

	v.mu.Lock()
	defer v.mu.Unlock()

	if v.has && index == v.lastIndex {
		return v.lastValue
	}
	if v.winPV == nil {
		v.winPV = newSlidingWindow(v.window)
		v.winV = newSlidingWindow(v.window)
	}

	switch {
	case v.has && index == v.lastIndex+1:
		v.pushPair(index)
	case v.has && index == v.lastIndex-1 && v.winPV.count == v.window:
		v.pushPairFront(index - v.window + 1)
	default:
		v.winPV.reset()
		v.winV.reset()
		for i := index - v.window + 1; i <= index; i++ {
			v.pushPair(i)
		}
	}

	v.lastIndex = index
	v.has = true
	if v.winV.sum.IsZero() {
		v.lastValue = decimal.ZERO
		return v.lastValue
	}
	v.lastValue = v.winPV.sum.Div(v.winV.sum)
	return v.lastValue
}
