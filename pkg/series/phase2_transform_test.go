package series

import (
	"testing"
	"time"

	"github.com/irfndi/goflux/pkg/decimal"
)

// --- Naive oracles replicating the pre-optimization implementations ---

func oracleResample(s *TimeSeries, newDuration time.Duration) *TimeSeries {
	resampled := NewTimeSeries()
	if s.Length() == 0 {
		return resampled
	}
	var currentHA *Candle
	var currentPeriod TimePeriod
	for _, candle := range s.Candles {
		periodStart := candle.Period.Start.Truncate(newDuration)
		if currentHA == nil || !periodStart.Equal(currentPeriod.Start) {
			if currentHA != nil {
				resampled.AddCandle(currentHA)
			}
			currentPeriod = NewTimePeriod(periodStart, newDuration)
			currentHA = NewCandle(currentPeriod)
			currentHA.OpenPrice = candle.OpenPrice
			currentHA.MaxPrice = candle.MaxPrice
			currentHA.MinPrice = candle.MinPrice
			currentHA.ClosePrice = candle.ClosePrice
			currentHA.Volume = candle.Volume
			currentHA.TradeCount = candle.TradeCount
		} else {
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
	}
	if currentHA != nil {
		resampled.AddCandle(currentHA)
	}
	return resampled
}

func oracleHeikinAshi(s *TimeSeries) *TimeSeries {
	haSeries := NewTimeSeries()
	if len(s.Candles) == 0 {
		return haSeries
	}
	var prevHAOpen decimal.Decimal
	var prevHAClose decimal.Decimal
	for i, candle := range s.Candles {
		haCandle := NewCandle(candle.Period)
		haClose := candle.OpenPrice.Add(candle.MaxPrice).Add(candle.MinPrice).Add(candle.ClosePrice).Div(decimal.New(4))
		haCandle.ClosePrice = haClose
		var haOpen decimal.Decimal
		if i == 0 {
			haOpen = candle.OpenPrice.Add(candle.ClosePrice).Div(decimal.New(2))
		} else {
			haOpen = prevHAOpen.Add(prevHAClose).Div(decimal.New(2))
		}
		haCandle.OpenPrice = haOpen
		haCandle.MaxPrice = candle.MaxPrice.Max(haOpen).Max(haClose)
		haCandle.MinPrice = candle.MinPrice.Min(haOpen).Min(haClose)
		haCandle.Volume = candle.Volume
		haCandle.TradeCount = candle.TradeCount
		haSeries.AddCandle(haCandle)
		prevHAOpen = haOpen
		prevHAClose = haClose
	}
	return haSeries
}

func oracleRenko(s *TimeSeries, brickSize decimal.Decimal) *TimeSeries {
	renko := NewTimeSeries()
	if s == nil || s.Length() == 0 || !brickSize.IsPositive() {
		return renko
	}
	lastClose := s.Candles[0].ClosePrice
	currentStartTime := s.Candles[0].Period.Start
	brickDuration := s.Candles[0].Period.Length()
	for _, candle := range s.Candles {
		price := candle.ClosePrice
		diff := price.Sub(lastClose)
		for diff.Abs().GTE(brickSize) {
			brick := NewCandle(NewTimePeriod(currentStartTime, brickDuration))
			brick.OpenPrice = lastClose
			if diff.IsPositive() {
				lastClose = lastClose.Add(brickSize)
				brick.ClosePrice = lastClose
				brick.MaxPrice = lastClose
				brick.MinPrice = brick.OpenPrice
			} else {
				lastClose = lastClose.Sub(brickSize)
				brick.ClosePrice = lastClose
				brick.MaxPrice = brick.OpenPrice
				brick.MinPrice = lastClose
			}
			renko.AddCandle(brick)
			currentStartTime = currentStartTime.Add(brickDuration)
			diff = price.Sub(lastClose)
		}
	}
	return renko
}

func assertSeriesEqual(t *testing.T, name string, got, want *TimeSeries) {
	t.Helper()
	if got.Length() != want.Length() {
		t.Fatalf("%s: length got %d want %d", name, got.Length(), want.Length())
	}
	for i := range want.Candles {
		g, w := got.Candles[i], want.Candles[i]
		if !g.Period.Start.Equal(w.Period.Start) || !g.Period.End.Equal(w.Period.End) {
			t.Fatalf("%s candle %d period got %v want %v", name, i, g.Period, w.Period)
		}
		if g.OpenPrice.String() != w.OpenPrice.String() || g.ClosePrice.String() != w.ClosePrice.String() ||
			g.MaxPrice.String() != w.MaxPrice.String() || g.MinPrice.String() != w.MinPrice.String() ||
			g.Volume.String() != w.Volume.String() || g.TradeCount != w.TradeCount {
			t.Fatalf("%s candle %d got %+v want %+v", name, i, g, w)
		}
	}
}

func makeTransformSeries(base time.Time, offsetsMinutes []int) *TimeSeries {
	ts := NewTimeSeries()
	for i, off := range offsetsMinutes {
		c := NewCandle(NewTimePeriod(base.Add(time.Duration(off)*time.Minute), time.Minute))
		p := float64(100 + i*3)
		c.OpenPrice = decimal.New(p)
		c.MaxPrice = decimal.New(p + 5)
		c.MinPrice = decimal.New(p - 5)
		c.ClosePrice = decimal.New(p + 2)
		c.Volume = decimal.New(float64(10 * (i + 1)))
		c.TradeCount = uint(i + 1)
		ts.Candles = append(ts.Candles, c)
	}
	return ts
}

func seq(n int) []int {
	out := make([]int, n)
	for i := range out {
		out[i] = i
	}
	return out
}

func TestResampleEquivalence(t *testing.T) {
	locs := []*time.Location{
		time.UTC,
		time.Local,
		time.FixedZone("", 5*3600+33*60),
		time.FixedZone("", -7*3600-15*60),
		time.FixedZone("", 14*3600),
	}
	for _, loc := range locs {
		base := time.Date(2023, 6, 15, 0, 0, 0, 0, loc)
		s := makeTransformSeries(base, seq(37))
		for _, d := range []time.Duration{time.Minute, 5 * time.Minute, time.Hour, 90 * time.Minute, 7 * time.Minute, 24 * time.Hour} {
			assertSeriesEqual(t, "resample "+loc.String(), Resample(s, d), oracleResample(s, d))
		}
	}
	// Monotonic-clock times (time.Now based).
	s := makeTransformSeries(time.Now().Truncate(time.Hour), seq(20))
	assertSeriesEqual(t, "resample monotonic", Resample(s, 5*time.Minute), oracleResample(s, 5*time.Minute))
	// Out-of-order candles: buckets created out of order must be
	// dropped by the AddCandle ordering rule exactly as before.
	base := time.Date(2023, 6, 15, 0, 0, 0, 0, time.UTC)
	s = makeTransformSeries(base, []int{12, 13, 2, 3, 14, 4, 22})
	assertSeriesEqual(t, "resample out-of-order", Resample(s, 5*time.Minute), oracleResample(s, 5*time.Minute))
	// Pre-1970 and year-1 boundary times (guarded Truncate path).
	s = makeTransformSeries(time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC), seq(12))
	assertSeriesEqual(t, "resample year1", Resample(s, 5*time.Minute), oracleResample(s, 5*time.Minute))
	s = makeTransformSeries(time.Date(0, 1, 1, 0, 0, 0, 0, time.UTC), seq(12))
	assertSeriesEqual(t, "resample year0", Resample(s, 5*time.Minute), oracleResample(s, 5*time.Minute))
	s = makeTransformSeries(time.Date(9999, 12, 31, 0, 0, 0, 0, time.UTC), seq(12))
	assertSeriesEqual(t, "resample year9999", Resample(s, 5*time.Minute), oracleResample(s, 5*time.Minute))
	// Empty and nil.
	assertSeriesEqual(t, "resample empty", Resample(NewTimeSeries(), time.Minute), oracleResample(NewTimeSeries(), time.Minute))
	assertSeriesEqual(t, "resample nil", Resample(nil, time.Minute), oracleResample(nil, time.Minute))
}

func TestResampleNonPositiveDuration(t *testing.T) {
	// Truncate(<=0) returns the time unchanged; Resample must match.
	s := makeTransformSeries(time.Date(2023, 6, 15, 0, 0, 0, 0, time.UTC), seq(9))
	assertSeriesEqual(t, "resample zero duration", Resample(s, 0), oracleResample(s, 0))
	assertSeriesEqual(t, "resample negative duration", Resample(s, -time.Minute), oracleResample(s, -time.Minute))
}

func TestHeikinAshiEquivalence(t *testing.T) {
	base := time.Date(2023, 6, 15, 0, 0, 0, 0, time.UTC)
	s := makeTransformSeries(base, seq(50))
	assertSeriesEqual(t, "ha sequential", NewHeikinAshiseries(s), oracleHeikinAshi(s))
	// Out-of-order periods: dropped candles still advance prev HA state.
	s = makeTransformSeries(base, []int{10, 11, 5, 12, 6, 13})
	assertSeriesEqual(t, "ha out-of-order", NewHeikinAshiseries(s), oracleHeikinAshi(s))
	assertSeriesEqual(t, "ha empty", NewHeikinAshiseries(NewTimeSeries()), oracleHeikinAshi(NewTimeSeries()))
}

func TestRenkoEquivalence(t *testing.T) {
	base := time.Date(2023, 6, 15, 0, 0, 0, 0, time.UTC)
	s := makeTransformSeries(base, seq(30))
	for _, brick := range []decimal.Decimal{decimal.New(1), decimal.New(2), decimal.New(2.5), decimal.New(100)} {
		assertSeriesEqual(t, "renko sequential", Renko(s, brick), oracleRenko(s, brick))
	}
	// Zero brick duration: all bricks share a period start.
	s2 := NewTimeSeries()
	for i, p := range []float64{100, 110, 90, 130} {
		c := NewCandle(NewTimePeriod(base.Add(time.Duration(i)*time.Minute), 0))
		c.ClosePrice = decimal.New(p)
		s2.Candles = append(s2.Candles, c)
	}
	assertSeriesEqual(t, "renko zero duration", Renko(s2, decimal.New(5)), oracleRenko(s2, decimal.New(5)))
	// Negative brick duration (End before Start).
	s3 := NewTimeSeries()
	for i, p := range []float64{100, 110, 90, 130} {
		c := NewCandle(TimePeriod{Start: base.Add(time.Duration(i) * time.Minute), End: base.Add(time.Duration(i) * time.Minute).Add(-time.Minute)})
		c.ClosePrice = decimal.New(p)
		s3.Candles = append(s3.Candles, c)
	}
	assertSeriesEqual(t, "renko negative duration", Renko(s3, decimal.New(5)), oracleRenko(s3, decimal.New(5)))
	assertSeriesEqual(t, "renko nil", Renko(nil, decimal.New(1)), oracleRenko(nil, decimal.New(1)))
}
