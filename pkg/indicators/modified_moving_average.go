package indicators

import (
	"github.com/irfndi/goflux/pkg/decimal"
)

type modifiedMovingAverageIndicator struct {
	smoother *recursiveSmoother
}

// NewMMAIndicator returns a derivative indciator which returns the modified moving average of the underlying
// indictator. An in-depth explanation can be found here:
// https://en.wikipedia.org/wiki/Moving_average#Modified_moving_average
func NewMMAIndicator(indicator Indicator, window int) Indicator {
	window = safeWindow(window)
	return &modifiedMovingAverageIndicator{
		smoother: newRecursiveSmoother(indicator, window, decimal.New(1.0/float64(window)), true),
	}
}

func (mma *modifiedMovingAverageIndicator) Calculate(index int) decimal.Decimal {
	if mma.smoother == nil {
		return decimal.ZERO
	}
	return mma.smoother.Calculate(index)
}
