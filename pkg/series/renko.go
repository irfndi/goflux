package series

import (
	"github.com/irfndi/goflux/pkg/decimal"
)

// Renko converts a TimeSeries into a Renko chart.
// A Renko chart is a series of "bricks" of a fixed size.
// A new brick is created when the price moves by more than the brick size from the previous brick's close.
func Renko(s *TimeSeries, brickSize decimal.Decimal) *TimeSeries {
	renko := NewTimeSeries()
	if s == nil || s.Length() == 0 || !brickSize.IsPositive() {
		return renko
	}

	lastClose := s.Candles[0].ClosePrice
	currentStartTime := s.Candles[0].Period.Start
	brickDuration := s.Candles[0].Period.Length()

	// renko is not published yet, so append directly. The ordering
	// check replicates AddCandle (bricks whose period is not after
	// the last appended brick are dropped, as before).
	for _, candle := range s.Candles {
		price := candle.ClosePrice
		diff := price.Sub(lastClose)

		for diff.Abs().GTE(brickSize) {
			openPrice := lastClose
			var closePrice, maxPrice, minPrice decimal.Decimal
			if diff.IsPositive() {
				lastClose = lastClose.Add(brickSize)
				closePrice = lastClose
				maxPrice = lastClose
				minPrice = openPrice
			} else {
				lastClose = lastClose.Sub(brickSize)
				closePrice = lastClose
				maxPrice = openPrice
				minPrice = lastClose
			}
			brick := &Candle{
				Period:     NewTimePeriod(currentStartTime, brickDuration),
				OpenPrice:  openPrice,
				ClosePrice: closePrice,
				MaxPrice:   maxPrice,
				MinPrice:   minPrice,
			}
			if len(renko.Candles) == 0 || brick.Period.Since(renko.Candles[len(renko.Candles)-1].Period) >= 0 {
				renko.Candles = append(renko.Candles, brick)
			}
			currentStartTime = currentStartTime.Add(brickDuration)
			diff = price.Sub(lastClose)
		}
	}

	return renko
}
