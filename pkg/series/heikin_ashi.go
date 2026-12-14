package series

import (
	"github.com/irfndi/goflux/pkg/decimal"
)

// NewHeikinAshiseries converts a regular TimeSeries into a Heikin Ashi TimeSeries.
// https://www.investopedia.com/trading/heikin-ashi-better-way-to-trade/
func NewHeikinAshiseries(s *TimeSeries) *TimeSeries {
	haSeries := NewTimeSeries()
	if len(s.Candles) == 0 {
		return haSeries
	}
	// Output has at most one candle per input candle; presize and
	// append directly (haSeries is not published yet). The ordering
	// check replicates AddCandle (out-of-order candles are dropped,
	// and prevHA values still advance, as before).
	haSeries.Candles = make([]*Candle, 0, len(s.Candles))

	var prevHAOpen decimal.Decimal
	var prevHAClose decimal.Decimal
	four := decimal.New(4)
	two := decimal.New(2)

	for i, candle := range s.Candles {
		// HA-Close = (Open + High + Low + Close) / 4
		haClose := candle.OpenPrice.Add(candle.MaxPrice).Add(candle.MinPrice).Add(candle.ClosePrice).Div(four)

		// HA-Open = (prev-HA-Open + prev-HA-Close) / 2
		// For the first candle, use (Open + Close) / 2
		var haOpen decimal.Decimal
		if i == 0 {
			haOpen = candle.OpenPrice.Add(candle.ClosePrice).Div(two)
		} else {
			haOpen = prevHAOpen.Add(prevHAClose).Div(two)
		}

		haCandle := &Candle{
			Period:     candle.Period,
			OpenPrice:  haOpen,
			ClosePrice: haClose,
			MaxPrice:   candle.MaxPrice.Max(haOpen).Max(haClose),
			MinPrice:   candle.MinPrice.Min(haOpen).Min(haClose),
			Volume:     candle.Volume,
			TradeCount: candle.TradeCount,
		}

		if len(haSeries.Candles) == 0 || haCandle.Period.Since(haSeries.Candles[len(haSeries.Candles)-1].Period) >= 0 {
			haSeries.Candles = append(haSeries.Candles, haCandle)
		}

		prevHAOpen = haOpen
		prevHAClose = haClose
	}

	return haSeries
}
