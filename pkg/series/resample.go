package series

import (
	"time"
)

// Resample converts a TimeSeries from its current duration to a higher duration.
// For example, from 1 minute candles to 5 minute candles.
func Resample(s *TimeSeries, newDuration time.Duration) *TimeSeries {
	resampled := NewTimeSeries()
	n := s.Length()
	if n == 0 {
		return resampled
	}
	// Presize the output slice: buckets are at most one per input
	// candle, and roughly n/ratio when upsampling by a constant ratio.
	capacity := n
	if newDuration > 0 && n > 0 {
		if orig := s.Candles[0].Period.Length(); orig > 0 && newDuration > orig {
			capacity = n/int(newDuration/orig) + 2
			if capacity > n {
				capacity = n
			}
		}
	}
	resampled.Candles = make([]*Candle, 0, capacity)

	// Group candles by their period
	var currentHA *Candle
	var currentPeriod TimePeriod

	// resampled is not published yet, so append directly. The ordering
	// check replicates AddCandle (out-of-order buckets are dropped).
	appendResampled := func(c *Candle) {
		if len(resampled.Candles) == 0 || c.Period.Since(resampled.Candles[len(resampled.Candles)-1].Period) >= 0 {
			resampled.Candles = append(resampled.Candles, c)
		}
	}

	for _, candle := range s.Candles {
		start := candle.Period.Start
		// Fast path: if the candle's start falls inside the current
		// bucket interval, its Truncate(newDuration) is that bucket's
		// start (Truncate buckets partition absolute time), so skip
		// recomputing it. The Unix() guard keeps pre-year-1 times on
		// the original Truncate path, and non-positive durations fall
		// through to Truncate (which returns the time unchanged).
		sameBucket := currentHA != nil && newDuration > 0 &&
			!start.Before(currentPeriod.Start) && start.Before(currentPeriod.End) &&
			start.Unix() >= -62135596800
		if !sameBucket {
			periodStart := start.Truncate(newDuration)
			if currentHA == nil || !periodStart.Equal(currentPeriod.Start) {
				// Save previous
				if currentHA != nil {
					appendResampled(currentHA)
				}

				// New candle
				currentPeriod = NewTimePeriod(periodStart, newDuration)
				currentHA = NewCandle(currentPeriod)
				currentHA.OpenPrice = candle.OpenPrice
				currentHA.MaxPrice = candle.MaxPrice
				currentHA.MinPrice = candle.MinPrice
				currentHA.ClosePrice = candle.ClosePrice
				currentHA.Volume = candle.Volume
				currentHA.TradeCount = candle.TradeCount
				continue
			}
			// Truncate landed on the current bucket (e.g. times
			// before year 1 on the guarded path): update below.
		}
		// Update current
		if candle.MaxPrice.GT(currentHA.MaxPrice) {
			currentHA.MaxPrice = candle.MaxPrice
		}
		if candle.MinPrice.LT(currentHA.MinPrice) {
			currentHA.MinPrice = candle.MinPrice
		}
		currentHA.ClosePrice = candle.ClosePrice
		currentHA.Volume = currentHA.Volume.Add(candle.Volume)
		currentHA.TradeCount += candle.TradeCount
	}

	if currentHA != nil {
		appendResampled(currentHA)
	}

	return resampled
}
