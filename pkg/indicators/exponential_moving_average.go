package indicators

import (
	"strconv"

	"github.com/irfndi/goflux/pkg/decimal"
	"github.com/irfndi/goflux/pkg/telemetry"
)

type emaIndicator struct {
	smoother *recursiveSmoother
}

// NewEMAIndicator returns a derivative indicator which returns the average of the current and preceding values in
// the given windowSize, with values closer to current index given more weight. A more in-depth explanation can be found here:
// http://www.investopedia.com/terms/e/ema.asp
func NewEMAIndicator(indicator Indicator, window int) Indicator {
	window = safeWindow(window)
	telemetry.ReportUsage("EMA", map[string]string{"window": strconv.Itoa(window)})
	alpha := decimal.New(2).Div(decimal.NewFromInt(int64(window + 1)))
	return &emaIndicator{
		smoother: newRecursiveSmoother(indicator, window, alpha, false),
	}
}

func (ema *emaIndicator) Calculate(index int) decimal.Decimal {
	if ema.smoother == nil {
		return decimal.ZERO
	}
	return ema.smoother.Calculate(index)
}

func (ema *emaIndicator) Lookback() int {
	if ema.smoother == nil {
		return 0
	}
	return ema.smoother.window - 1
}

func (ema *emaIndicator) Metadata() IndicatorMetadata {
	m, _ := GetMetadata("ema")
	return m
}
