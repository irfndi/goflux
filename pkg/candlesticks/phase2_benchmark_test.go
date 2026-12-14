package candlesticks

import (
	"testing"

	"github.com/irfndi/goflux/pkg/series"
)

var phase2SinkPattern Pattern

type phase2RNG struct{ state uint64 }

func (r *phase2RNG) next() float64 {
	r.state = r.state*6364136223846793005 + 1442695040888963407
	return float64(r.state>>11) / float64(uint64(1)<<53)
}

// phase2Series builds a deterministic pseudo-random walk series. Every 997th
// candle is a zero-range candle and every 5000th entry is nil, to exercise
// the degenerate paths. Prices stay within sane OHLC invariants, with
// occasional engineered doji/hammer shapes.
func phase2Series(n int) *series.TimeSeries {
	rng := &phase2RNG{state: 0x2468ace01357}
	s := series.NewTimeSeries()
	price := 100.0
	for i := 0; i < n; i++ {
		if i%5000 == 4999 {
			s.Candles = append(s.Candles, nil)
			continue
		}
		open := price
		move := (rng.next() - 0.5) * 4
		closePx := open + move
		if closePx < 1 {
			closePx = 1
		}
		high := open
		if closePx > high {
			high = closePx
		}
		high += rng.next() * 2
		low := open
		if closePx < low {
			low = closePx
		}
		low -= rng.next() * 2
		switch i % 97 {
		case 0: // doji-like
			closePx = open + (rng.next()-0.5)*0.05
			high = open + 1 + rng.next()
			low = open - 1 - rng.next()
		case 1: // hammer-like
			closePx = open + 0.3
			high = open + 0.5
			low = open - 3
		case 2: // long marubozu-like
			closePx = open + 5
			high = closePx
			low = open
		}
		if i%997 == 996 { // zero range
			high, low, closePx = open, open, open
		}
		s.AddCandle(createCandlePx(open, high, low, closePx))
		price = closePx
	}
	return s
}

func createCandlePx(open, high, low, closePx float64) *series.Candle {
	return createCandle(open, high, low, closePx)
}

// phase2GappedSeries builds candles with independent opens, so gaps between
// consecutive candles occur frequently and multi-candle patterns fire often.
func phase2GappedSeries(n int) *series.TimeSeries {
	rng := &phase2RNG{state: 0x13579bdf2468}
	s := series.NewTimeSeries()
	for i := 0; i < n; i++ {
		open := 100 + (rng.next()-0.5)*10
		closePx := open + (rng.next()-0.5)*8
		high := open
		if closePx > high {
			high = closePx
		}
		high += rng.next() * 2
		low := open
		if closePx < low {
			low = closePx
		}
		low -= rng.next() * 2
		s.AddCandle(createCandle(open, high, low, closePx))
	}
	return s
}

// phase2EngineeredSeries appends hand-built sequences that trigger specific
// multi-candle patterns (same shapes as the unit tests) into one series.
func phase2EngineeredSeries() *series.TimeSeries {
	s := series.NewTimeSeries()
	seqs := [][4]float64{
		// BullishEngulfing
		{102, 105, 98, 99}, {96, 110, 95, 108},
		// BearishEngulfing
		{95, 99, 94, 97}, {98, 102, 90, 92},
		// BullishHarami (prev bearish large, curr bullish small inside)
		{100, 103, 88, 90}, {92, 95, 91, 94.9},
		// BearishHarami
		{90, 103, 87, 100}, {98, 99, 95, 96},
		// PiercingLine
		{100, 102, 88, 90}, {85, 98, 84, 96},
		// DarkCloudCover
		{90, 102, 88, 100}, {105, 106, 92, 94},
		// BullishHaramiCross
		{100, 110, 80, 85}, {92, 93, 91, 92},
		// BearishHaramiCross
		{85, 105, 80, 100}, {93, 94, 92, 93},
		// BullishBeltHold
		{100, 110, 100, 109},
		// BearishBeltHold
		{110, 110, 100, 101},
		// TweezerBottom
		{100, 110, 95, 98}, {98, 105, 95, 102},
		// TweezerTop
		{90, 95, 85, 90}, {95, 105, 90, 90},
		// BullishAbandonedBaby
		{100, 105, 90, 92}, {85, 86, 84, 85}, {95, 110, 95, 105},
		// BearishAbandonedBaby
		{90, 100, 88, 98}, {102, 104, 101, 102}, {99, 100, 90, 92},
		// MorningStar / EveningStar shapes
		{100, 105, 90, 92}, {86, 89, 83, 85}, {95, 110, 95, 105},
		{90, 100, 88, 98}, {102, 105, 101, 103}, {97, 98, 85, 90},
		// Kickings (marubozu pairs with gap)
		{100, 110, 100, 110}, {95, 95, 85, 85},
		{110, 110, 100, 100}, {115, 125, 115, 125},
		// Hammer / InvertedHammer / Marubozu / SpinningTop / Dojis
		{105, 107, 85, 102}, {95, 122, 93, 98}, {100, 108, 100, 108},
		{100, 105, 97, 102}, {100, 102, 98, 100}, {100, 101, 95, 100},
		{100, 115, 98, 100},
	}
	for _, c := range seqs {
		s.AddCandle(createCandle(c[0], c[1], c[2], c[3]))
	}
	return s
}

func BenchmarkPhase2DetectScan(b *testing.B) {
	s := phase2Series(50000)
	pd := NewPatternDetector(s)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		var sum Pattern
		for idx := 0; idx < pd.Length(); idx++ {
			sum += pd.Detect(idx)
		}
		phase2SinkPattern = sum
	}
}

// TestPhase2GoldenPatterns pins exact pattern counts over a deterministic
// series plus engineered sequences. Expected values were captured from the
// pre-optimization code; any detection-semantics drift changes the counts.
func TestPhase2GoldenPatterns(t *testing.T) {
	for _, tc := range []struct {
		name     string
		s        *series.TimeSeries
		checksum int64
		counts   map[Pattern]int
	}{
		{"random", phase2Series(20000), 1123024093, map[Pattern]int{
			None: 10563, Doji: 1448, DragonflyDoji: 690, GravestoneDoji: 436,
			Hammer: 1105, InvertedHammer: 892, SpinningTop: 4521, Marubozu: 218,
			BullishBeltHold: 66, BearishBeltHold: 61}},
		{"gapped", phase2GappedSeries(20000), 948300075, map[Pattern]int{
			None: 13577, Doji: 552, DragonflyDoji: 190, GravestoneDoji: 184,
			Hammer: 578, InvertedHammer: 451, BullishEngulfing: 474, BearishEngulfing: 458,
			BullishHarami: 100, BearishHarami: 98, MorningStar: 80, EveningStar: 76,
			SpinningTop: 2230, Marubozu: 30, PiercingLine: 93, BullishHaramiCross: 99,
			BearishHaramiCross: 93, BullishBeltHold: 298, BearishBeltHold: 281,
			BullishAbandonedBaby: 33, BearishAbandonedBaby: 25}},
		{"engineered", phase2EngineeredSeries(), 14430, map[Pattern]int{
			None: 8, Doji: 4, DragonflyDoji: 1, GravestoneDoji: 1, Hammer: 1,
			InvertedHammer: 2, BullishEngulfing: 2, BearishEngulfing: 3,
			BullishHarami: 1, BearishHarami: 1, MorningStar: 1, EveningStar: 1,
			SpinningTop: 3, Marubozu: 3, PiercingLine: 1, BullishHaramiCross: 1,
			BearishHaramiCross: 1, BullishBeltHold: 1, BullishAbandonedBaby: 1,
			BearishAbandonedBaby: 1, BullishKicking: 1, BearishKicking: 1,
			TweezerBottom: 4, TweezerTop: 1}},
	} {
		pd := NewPatternDetector(tc.s)
		counts := map[Pattern]int{}
		var checksum int64
		for i := 0; i < pd.Length(); i++ {
			p := pd.Detect(i)
			counts[p]++
			checksum += int64(i+1) * (int64(p) + 1)
		}
		if checksum != tc.checksum {
			t.Errorf("%s: checksum got %d want %d", tc.name, checksum, tc.checksum)
		}
		if len(counts) != len(tc.counts) {
			t.Errorf("%s: counts got %v want %v", tc.name, counts, tc.counts)
			continue
		}
		for p, want := range tc.counts {
			if counts[p] != want {
				t.Errorf("%s: pattern %v got %d want %d (all: %v)", tc.name, p, counts[p], want, counts)
			}
		}
	}
}
