package series

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/irfndi/goflux/pkg/decimal"
)

var (
	benchSinkSeries  *TimeSeries
	benchSinkTime    time.Time
	benchSinkCandles []*Candle
	benchSinkCandle  *Candle
)

func makeBenchmarkCSV(rows int) string {
	var b strings.Builder
	b.WriteString("time,open,high,low,close,volume\n")
	base := time.Date(2023, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < rows; i++ {
		ts := base.Add(time.Duration(i) * time.Minute).Format(time.RFC3339)
		price := 100 + (i % 100)
		fmt.Fprintf(&b, "%s,%d,%d,%d,%d,%d\n", ts, price, price+5, price-5, price+2, 1000+i%500)
	}
	return b.String()
}

func makeBenchmarkSeries(n int) *TimeSeries {
	ts := NewTimeSeries()
	base := time.Date(2023, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < n; i++ {
		c := NewCandle(NewTimePeriod(base.Add(time.Duration(i)*time.Minute), time.Minute))
		p := float64(100 + (i % 100))
		c.OpenPrice = decimal.New(p)
		c.MaxPrice = decimal.New(p + 5)
		c.MinPrice = decimal.New(p - 5)
		c.ClosePrice = decimal.New(p + 2)
		c.Volume = decimal.New(1000)
		ts.Candles = append(ts.Candles, c)
	}
	return ts
}

func BenchmarkLoadCSV100k(b *testing.B) {
	data := makeBenchmarkCSV(100_000)
	cfg := NewCSVConfig()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ts, err := LoadCSV(strings.NewReader(data), cfg)
		if err != nil {
			b.Fatal(err)
		}
		benchSinkSeries = ts
	}
}

func BenchmarkParseRFC3339Stdlib(b *testing.B) {
	samples := []string{
		"2023-01-01T00:00:00Z",
		"2023-06-15T12:34:56.123Z",
		"2023-06-15T12:34:56+07:00",
		"2023-06-15T12:34:56.123456789-05:30",
		"2024-02-29T23:59:59+14:00",
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		t, err := time.Parse(time.RFC3339, samples[i%len(samples)])
		if err != nil {
			b.Fatal(err)
		}
		benchSinkTime = t
	}
}

func BenchmarkParseRFC3339Fast(b *testing.B) {
	samples := []string{
		"2023-01-01T00:00:00Z",
		"2023-06-15T12:34:56.123Z",
		"2023-06-15T12:34:56+07:00",
		"2023-06-15T12:34:56.123456789-05:30",
		"2024-02-29T23:59:59+14:00",
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		t, ok := parseRFC3339Fast(samples[i%len(samples)])
		if !ok {
			b.Fatal("fast path rejected valid sample")
		}
		benchSinkTime = t
	}
}

func BenchmarkParseRFC3339FastZ(b *testing.B) {
	s := "2023-06-15T12:34:56Z"
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		t, ok := parseRFC3339Fast(s)
		if !ok {
			b.Fatal("fast path rejected valid sample")
		}
		benchSinkTime = t
	}
}

func BenchmarkParseRFC3339StdlibZ(b *testing.B) {
	s := "2023-06-15T12:34:56Z"
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		t, err := time.Parse(time.RFC3339, s)
		if err != nil {
			b.Fatal(err)
		}
		benchSinkTime = t
	}
}

func BenchmarkParseRFC3339FastOffset(b *testing.B) {
	s := "2023-06-15T12:34:56.123456789-05:30"
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		t, ok := parseRFC3339Fast(s)
		if !ok {
			b.Fatal("fast path rejected valid sample")
		}
		benchSinkTime = t
	}
}

func BenchmarkParseRFC3339StdlibOffset(b *testing.B) {
	s := "2023-06-15T12:34:56.123456789-05:30"
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		t, err := time.Parse(time.RFC3339, s)
		if err != nil {
			b.Fatal(err)
		}
		benchSinkTime = t
	}
}

func BenchmarkTimeDateUTC(b *testing.B) {
	for i := 0; i < b.N; i++ {
		benchSinkTime = time.Date(2023, 6, 15, 12, 34, 56, 123456789, time.UTC)
	}
}

func BenchmarkTimeUnixUTC(b *testing.B) {
	for i := 0; i < b.N; i++ {
		benchSinkTime = time.Unix(1686832496, 123456789).UTC()
	}
}

func BenchmarkLoadCSV100kOffset(b *testing.B) {
	var sb strings.Builder
	sb.WriteString("time,open,high,low,close,volume\n")
	base := time.Date(2023, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < 100_000; i++ {
		ts := base.Add(time.Duration(i) * time.Minute).Format("2006-01-02T15:04:05+00:00")
		price := 100 + (i % 100)
		fmt.Fprintf(&sb, "%s,%d,%d,%d,%d,%d\n", ts, price, price+5, price-5, price+2, 1000+i%500)
	}
	data := sb.String()
	cfg := NewCSVConfig()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ts, err := LoadCSV(strings.NewReader(data), cfg)
		if err != nil {
			b.Fatal(err)
		}
		benchSinkSeries = ts
	}
}

func BenchmarkResample100k(b *testing.B) {
	s := makeBenchmarkSeries(100_000)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchSinkSeries = Resample(s, 5*time.Minute)
	}
}

func BenchmarkHeikinAshi100k(b *testing.B) {
	s := makeBenchmarkSeries(100_000)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchSinkSeries = NewHeikinAshiseries(s)
	}
}

func BenchmarkRenko100k(b *testing.B) {
	s := NewTimeSeries()
	base := time.Date(2023, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < 100_000; i++ {
		c := NewCandle(NewTimePeriod(base.Add(time.Duration(i)*time.Minute), time.Minute))
		p := 100.0 + float64(i) // +1 per candle, brick 2 => brick every 2 candles
		c.OpenPrice = decimal.New(p)
		c.ClosePrice = decimal.New(p)
		c.MaxPrice = decimal.New(p)
		c.MinPrice = decimal.New(p)
		s.Candles = append(s.Candles, c)
	}
	brick := decimal.New(2)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchSinkSeries = Renko(s, brick)
	}
}

func BenchmarkGetCandle100k(b *testing.B) {
	s := makeBenchmarkSeries(100_000)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchSinkCandle = s.GetCandle(i % 100_000)
	}
}

func BenchmarkCandlesSnapshot100k(b *testing.B) {
	s := makeBenchmarkSeries(100_000)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchSinkCandles = s.CandlesSnapshot()
	}
}

func BenchmarkCandleRange100k(b *testing.B) {
	s := makeBenchmarkSeries(100_000)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchSinkCandles = s.CandleRange(0, 100_000)
	}
}
