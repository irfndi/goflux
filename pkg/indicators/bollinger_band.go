package indicators

import (
	"strconv"

	"github.com/irfndi/goflux/pkg/decimal"
	"github.com/irfndi/goflux/pkg/telemetry"
)

type bbandIndicator struct {
	ma     Indicator
	stdev  Indicator
	muladd decimal.Decimal
}

// NewBollingerUpperBandIndicator a a derivative indicator which returns the upper bound of a bollinger band
// on the underlying indicator
func NewBollingerUpperBandIndicator(indicator Indicator, window int, sigma float64) Indicator {
	telemetry.ReportUsage("BollingerBands", map[string]string{"window": strconv.Itoa(window), "band": "upper"})
	return bbandIndicator{
		ma:     NewSimpleMovingAverage(indicator, window),
		stdev:  NewWindowedStandardDeviationIndicator(indicator, window),
		muladd: decimal.New(sigma),
	}
}

// NewBollingerLowerBandIndicator returns a a derivative indicator which returns the lower bound of a bollinger band
// on the underlying indicator
func NewBollingerLowerBandIndicator(indicator Indicator, window int, sigma float64) Indicator {
	telemetry.ReportUsage("BollingerBands", map[string]string{"window": strconv.Itoa(window), "band": "lower"})
	return bbandIndicator{
		ma:     NewSimpleMovingAverage(indicator, window),
		stdev:  NewWindowedStandardDeviationIndicator(indicator, window),
		muladd: decimal.New(-sigma),
	}
}

// NewBollingerBandsIndicator returns the upper and lower Bollinger bands
// sharing a single SMA and standard-deviation sub-indicator pair. Strategies
// that evaluate both bands on alternating bars (the common case) advance
// the shared rolling state once per bar instead of maintaining two copies.
func NewBollingerBandsIndicator(indicator Indicator, window int, sigma float64) (upper, lower Indicator) {
	telemetry.ReportUsage("BollingerBands", map[string]string{"window": strconv.Itoa(window), "band": "upper"})
	telemetry.ReportUsage("BollingerBands", map[string]string{"window": strconv.Itoa(window), "band": "lower"})
	ma := NewSimpleMovingAverage(indicator, window)
	stdev := NewWindowedStandardDeviationIndicator(indicator, window)
	return bbandIndicator{ma: ma, stdev: stdev, muladd: decimal.New(sigma)},
		bbandIndicator{ma: ma, stdev: stdev, muladd: decimal.New(-sigma)}
}

func (bbi bbandIndicator) Calculate(index int) decimal.Decimal {
	return bbi.ma.Calculate(index).Add(bbi.stdev.Calculate(index).Mul(bbi.muladd))
}
