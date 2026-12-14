package indicators

import (
	"strconv"
	"sync"

	"github.com/irfndi/goflux/pkg/decimal"
	"github.com/irfndi/goflux/pkg/series"
	"github.com/irfndi/goflux/pkg/telemetry"
)

// donchianUpperBand returns the highest high over the window, maintained
// with a monotonic deque so sequential scans are O(1) amortized per index.
type donchianUpperBand struct {
	series *series.TimeSeries
	window int

	mu          sync.Mutex
	ext         slidingExtremum
	lastIndex   int
	has         bool
	lastValue   decimal.Decimal
	servedIndex int
	servedValid bool
}

// NewDonchianUpperBandIndicator returns the Donchian Channel upper band.
// Panics if window < 1.
func NewDonchianUpperBandIndicator(s *series.TimeSeries, window int) Indicator {
	if window < 1 {
		panic("goflux: Donchian Channel window must be >= 1")
	}
	telemetry.ReportUsage("DonchianUpperBand", map[string]string{"window": strconv.Itoa(window)})
	return &donchianUpperBand{
		series: s,
		window: window,
		ext:    newSlidingExtremum(true, window),
	}
}

func (d *donchianUpperBand) Calculate(index int) decimal.Decimal {
	if d.series == nil {
		return decimal.ZERO
	}
	if index < 0 || index < d.window-1 {
		return decimal.ZERO
	}

	d.mu.Lock()
	defer d.mu.Unlock()

	if d.has && index == d.lastIndex {
		return d.lastValue
	}
	if d.ext.window != d.window {
		d.ext = newSlidingExtremum(true, d.window)
		d.has = false
		d.servedValid = false
	}

	// Cold single-shot query on a fresh instance: answer via one locked
	// range scan without building deque state. A sequential continuation
	// (next index right after a cold answer) falls through to the deque
	// rebuild below, which warms up and then stays O(1) per bar.
	if !d.has {
		continuation := d.servedValid && index == d.servedIndex+1
		if !continuation {
			if highest, _, _, ok := d.series.HighLowClose(index-d.window+1, index+1); ok {
				d.servedIndex = index
				d.servedValid = true
				return highest
			}
			return decimal.ZERO
		}
	}
	d.servedValid = false

	switch {
	case d.has && index == d.lastIndex+1:
		candle := d.series.GetCandle(index)
		if candle == nil {
			return decimal.ZERO
		}
		d.ext.push(index, candle.MaxPrice)
	default:
		// Direct rebuild from one locked snapshot instead of a
		// GetCandle lock per candle in the window.
		d.ext.reset()
		start := index - d.window + 1
		candles := d.series.CandleRange(start, index+1)
		if len(candles) != d.window || candles[len(candles)-1] == nil {
			return decimal.ZERO
		}
		for j, candle := range candles {
			if candle == nil {
				continue
			}
			d.ext.push(start+j, candle.MaxPrice)
		}
	}

	value, ok := d.ext.front()
	if !ok {
		return decimal.ZERO
	}
	d.lastIndex = index
	d.has = true
	d.lastValue = value
	return value
}

// donchianLowerBand returns the lowest low over the window.
type donchianLowerBand struct {
	series *series.TimeSeries
	window int

	mu          sync.Mutex
	ext         slidingExtremum
	lastIndex   int
	has         bool
	lastValue   decimal.Decimal
	servedIndex int
	servedValid bool
}

// NewDonchianLowerBandIndicator returns the Donchian Channel lower band.
// Panics if window < 1.
func NewDonchianLowerBandIndicator(s *series.TimeSeries, window int) Indicator {
	if window < 1 {
		panic("goflux: Donchian Channel window must be >= 1")
	}
	telemetry.ReportUsage("DonchianLowerBand", map[string]string{"window": strconv.Itoa(window)})
	return &donchianLowerBand{
		series: s,
		window: window,
		ext:    newSlidingExtremum(false, window),
	}
}

func (d *donchianLowerBand) Calculate(index int) decimal.Decimal {
	if d.series == nil {
		return decimal.ZERO
	}
	if index < 0 || index < d.window-1 {
		return decimal.ZERO
	}

	d.mu.Lock()
	defer d.mu.Unlock()

	if d.has && index == d.lastIndex {
		return d.lastValue
	}
	if d.ext.window != d.window {
		d.ext = newSlidingExtremum(false, d.window)
		d.has = false
		d.servedValid = false
	}

	if !d.has {
		continuation := d.servedValid && index == d.servedIndex+1
		if !continuation {
			if _, lowest, _, ok := d.series.HighLowClose(index-d.window+1, index+1); ok {
				d.servedIndex = index
				d.servedValid = true
				return lowest
			}
			return decimal.ZERO
		}
	}
	d.servedValid = false

	switch {
	case d.has && index == d.lastIndex+1:
		candle := d.series.GetCandle(index)
		if candle == nil {
			return decimal.ZERO
		}
		d.ext.push(index, candle.MinPrice)
	default:
		d.ext.reset()
		start := index - d.window + 1
		candles := d.series.CandleRange(start, index+1)
		if len(candles) != d.window || candles[len(candles)-1] == nil {
			return decimal.ZERO
		}
		for j, candle := range candles {
			if candle == nil {
				continue
			}
			d.ext.push(start+j, candle.MinPrice)
		}
	}

	value, ok := d.ext.front()
	if !ok {
		return decimal.ZERO
	}
	d.lastIndex = index
	d.has = true
	d.lastValue = value
	return value
}

// donchianMiddleBand returns the midpoint between highest high and lowest low.
type donchianMiddleBand struct {
	upper Indicator
	lower Indicator
}

// NewDonchianMiddleBandIndicator returns the Donchian Channel middle band.
func NewDonchianMiddleBandIndicator(s *series.TimeSeries, window int) Indicator {
	return donchianMiddleBand{
		upper: NewDonchianUpperBandIndicator(s, window),
		lower: NewDonchianLowerBandIndicator(s, window),
	}
}

func (d donchianMiddleBand) Calculate(index int) decimal.Decimal {
	up := d.upper.Calculate(index)
	lo := d.lower.Calculate(index)
	return up.Add(lo).Div(decimal.New(2))
}
