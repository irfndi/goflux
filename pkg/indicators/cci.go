package indicators

import (
	"strconv"

	"github.com/irfndi/goflux/pkg/decimal"
	"github.com/irfndi/goflux/pkg/series"
	"github.com/irfndi/goflux/pkg/telemetry"
)

// commidityChannelIndexIndicator holds its sub-indicators as fields so
// Calculate does not rebuild them (and lose their rolling state) per call.
type commidityChannelIndexIndicator struct {
	series          *series.TimeSeries
	window          int
	typicalPrice    Indicator
	typicalPriceSMA Indicator
	meanDeviation   Indicator
	constant        decimal.Decimal
}

// NewCCIIndicator Returns a new Commodity Channel Index Indicator
// http://stockcharts.com/school/doku.php?id=chart_school:technical_indicators:commodity_channel_index_cci
func NewCCIIndicator(ts *series.TimeSeries, window int) Indicator {
	telemetry.ReportUsage("CCI", map[string]string{"window": strconv.Itoa(window)})
	typicalPrice := NewTypicalPriceIndicator(ts)
	return &commidityChannelIndexIndicator{
		series:          ts,
		window:          window,
		typicalPrice:    typicalPrice,
		typicalPriceSMA: NewSimpleMovingAverage(typicalPrice, window),
		meanDeviation:   NewMeanDeviationIndicator(NewClosePriceIndicator(ts), window),
		constant:        decimal.NewFromString("0.015"),
	}
}

func (ccii *commidityChannelIndexIndicator) Calculate(index int) decimal.Decimal {
	return ccii.typicalPrice.Calculate(index).Sub(ccii.typicalPriceSMA.Calculate(index)).Div(ccii.meanDeviation.Calculate(index).Mul(ccii.constant))
}
