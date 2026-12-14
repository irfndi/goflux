package indicators

import (
	"sync"

	"github.com/irfndi/goflux/pkg/decimal"
)

// varianceIndicator computes the expanding-window variance over [0, index]
// in O(1) amortized time for sequential access, maintaining rolling sum and
// sum-of-squares. (The historical implementation recomputed the whole
// history -- and rebuilt an SMA -- on every call: O(n^2) for a full scan.)
type varianceIndicator struct {
	Indicator Indicator

	mu        sync.Mutex
	lastIndex int
	has       bool
	count     int
	sum       decimal.Decimal
	sumSq     decimal.Decimal
	lastValue decimal.Decimal
}

// NewVarianceIndicator provides a way to find the variance in a base indicator, where variances is the sum of squared
// deviations from the mean at any given index in the time series.
func NewVarianceIndicator(ind Indicator) Indicator {
	return &varianceIndicator{
		Indicator: ind,
	}
}

// Calculate returns the Variance for this indicator at the given index
func (vi *varianceIndicator) Calculate(index int) decimal.Decimal {
	if index < 1 {
		return decimal.ZERO
	}

	vi.mu.Lock()
	defer vi.mu.Unlock()

	switch {
	case vi.has && index == vi.lastIndex:
		return vi.lastValue
	case vi.has && index == vi.lastIndex+1:
		v := vi.Indicator.Calculate(index)
		vi.sum = vi.sum.Add(v)
		vi.sumSq = vi.sumSq.Add(v.Mul(v))
		vi.count++
	case vi.has && index == vi.lastIndex-1:
		v := vi.Indicator.Calculate(vi.lastIndex)
		vi.sum = vi.sum.Sub(v)
		vi.sumSq = vi.sumSq.Sub(v.Mul(v))
		vi.count--
	default:
		vi.sum = decimal.ZERO
		vi.sumSq = decimal.ZERO
		vi.count = 0
		for i := 0; i <= index; i++ {
			v := vi.Indicator.Calculate(i)
			vi.sum = vi.sum.Add(v)
			vi.sumSq = vi.sumSq.Add(v.Mul(v))
			vi.count++
		}
	}

	vi.lastIndex = index
	vi.has = true
	countDec := decimal.NewFromInt(int64(vi.count))
	mean := vi.sum.Div(countDec)
	variance := vi.sumSq.Div(countDec).Sub(mean.Mul(mean))
	if variance.IsNegative() {
		variance = decimal.ZERO
	}
	vi.lastValue = variance
	return variance
}
