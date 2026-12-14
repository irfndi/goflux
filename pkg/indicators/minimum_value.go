package indicators

import (
	"math"

	"github.com/irfndi/goflux/pkg/decimal"
)

// NewMinimumValueIndicator returns a derivative Indicator which returns the minimum value
// present in a given window. Use a window value of -1 to include all values in the
// underlying indicator.
func NewMinimumValueIndicator(ind Indicator, window int) Indicator {
	return &minimumValueIndicator{
		indicator: ind,
		window:    window,
		ext:       newSlidingExtremum(false, window),
		initVal:   decimal.New(math.Inf(1)),
	}
}

type minimumValueIndicator = slidingExtremumIndicator
