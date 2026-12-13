package series_test

import (
	"bytes"
	"math"
	"testing"
	"time"

	"github.com/irfndi/goflux/pkg/series"
)

// Bug caught by FuzzLoadCSV: the CSV loader panicking (index out of range,
// nil deref) or returning a corrupt series on malformed/adversarial CSV,
// instead of returning an error. Both header modes are exercised.
func FuzzLoadCSV(f *testing.F) {
	f.Add([]byte("time,open,high,low,close,volume\n" +
		"2023-01-01T00:00:00Z,100,105,95,102,1000\n" +
		"2023-01-01T00:01:00Z,102,107,101,105,1100\n"))
	f.Add([]byte(""))
	f.Add([]byte("time,open,high,low,close,volume\n"))
	f.Add([]byte("2023-01-01T00:00:00Z,100,105,95,102,1000\n"))
	f.Add([]byte("a,b,c\n1,2\n"))
	f.Add([]byte("time,open,high,low,close\n2023-01-01T00:01:00Z,100,105,95,102\n2023-01-01T00:00:00Z,100,105,95,102\n"))
	f.Add([]byte("time,open,high,low,close\n2023-13-45T99:99:99Z,100,105,95,102\n"))
	f.Add([]byte{0x00, 0xff, 0xfe, '\n', 0x00, ',', 0x01})
	f.Add([]byte("time,open,high,low,close,volume\n2023-01-01T00:00:00Z,1e999999999,105,95,102,1000\n"))
	f.Add([]byte("time,open,high,low,close,volume\n\"2023-01-01T00:00:00Z\",\"100\",\"105\",\"95\",\"102\",\"1000\"\n"))

	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 65536 {
			t.Skip("input too large")
		}
		config := series.NewCSVConfig()
		if ts, err := series.LoadCSV(bytes.NewReader(data), config); err == nil {
			assertLoaderInvariants(t, ts)
		}
		noHeader := series.NewCSVConfig()
		noHeader.HasHeader = false
		if ts, err := series.LoadCSV(bytes.NewReader(data), noHeader); err == nil {
			assertLoaderInvariants(t, ts)
		}
	})
}

// Bug caught by FuzzLoadJSON: the JSON loader panicking or returning a
// corrupt series on truncated/mistyped/adversarial JSON, instead of
// returning an error.
func FuzzLoadJSON(f *testing.F) {
	f.Add([]byte(`[{"time":"2023-01-01T00:00:00Z","open":100,"high":105,"low":95,"close":102,"volume":1000}]`))
	f.Add([]byte(`[]`))
	f.Add([]byte(`null`))
	f.Add([]byte(`{}`))
	f.Add([]byte(`[`))
	f.Add([]byte(`[{"time":"not-a-time","open":1,"high":1,"low":1,"close":1,"volume":1}]`))
	f.Add([]byte(`[{"time":"2023-01-01T00:00:00Z","open":"100","high":105,"low":95,"close":102,"volume":1000}]`))
	f.Add([]byte(`[{"time":"2023-01-01T00:00:00Z","open":1e999999999,"high":1,"low":1,"close":1,"volume":1}]`))
	f.Add([]byte{0xff, 0x00, '{', '"'})
	f.Add([]byte(`[{"time":"2023-01-01T00:01:00Z","open":1,"high":1,"low":1,"close":1,"volume":1},{"time":"2023-01-01T00:00:00Z","open":1,"high":1,"low":1,"close":1,"volume":1}]`))

	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 65536 {
			t.Skip("input too large")
		}
		if ts, err := series.LoadJSON(bytes.NewReader(data), time.RFC3339); err == nil {
			assertLoaderInvariants(t, ts)
		}
		if ts, err := series.LoadJSON(bytes.NewReader(data), series.SimpleDateFormatV2); err == nil {
			assertLoaderInvariants(t, ts)
		}
	})
}

// Bug caught by FuzzLoadCSVAdversarialConfig: CSVConfig validation letting
// a negative or out-of-range column index (or an empty/odd time layout)
// through to a panic in the row parser, instead of a validation error.
func FuzzLoadCSVAdversarialConfig(f *testing.F) {
	valid := []byte("time,open,high,low,close,volume\n2023-01-01T00:00:00Z,100,105,95,102,1000\n")
	f.Add(valid, int64(0))
	f.Add(valid, int64(-1))
	f.Add(valid, int64(math.MaxInt64))
	f.Add(valid, int64(math.MinInt64))
	f.Add([]byte(""), int64(7))

	formats := []string{time.RFC3339, "2006-01-02", "2006-01-02 15:04:05", ""}

	f.Fuzz(func(t *testing.T, data []byte, seed int64) {
		if len(data) > 65536 {
			t.Skip("input too large")
		}
		clamp := func(v int64) int {
			x := v % 13
			if x < 0 {
				x += 13
			}
			return int(x) - 3 // -3..9: covers negative, sentinel, valid and OOB
		}
		formatIdx := seed % int64(len(formats))
		if formatIdx < 0 {
			formatIdx += int64(len(formats))
		}
		config := series.CSVConfig{
			TimeFormat:  formats[formatIdx],
			TimeIndex:   clamp(seed),
			OpenIndex:   clamp(seed >> 3),
			HighIndex:   clamp(seed >> 6),
			LowIndex:    clamp(seed >> 9),
			CloseIndex:  clamp(seed >> 12),
			VolumeIndex: clamp(seed >> 15),
			HasHeader:   seed&1 == 0,
		}
		if ts, err := series.LoadCSV(bytes.NewReader(data), config); err == nil {
			assertLoaderInvariants(t, ts)
		}
	})
}

func assertLoaderInvariants(t *testing.T, ts *series.TimeSeries) {
	t.Helper()
	if ts == nil {
		t.Fatal("loader returned nil series with nil error")
	}
	if ts.Length() != len(ts.Candles) {
		t.Fatalf("Length()=%d but len(Candles)=%d", ts.Length(), len(ts.Candles))
	}
	for i, candle := range ts.Candles {
		if candle == nil {
			t.Fatalf("candle %d is nil", i)
		}
		if i > 0 && candle.Period.Start.Before(ts.Candles[i-1].Period.Start) {
			t.Fatalf("candles out of order at %d: %v before %v", i, candle.Period.Start, ts.Candles[i-1].Period.Start)
		}
		if candle.Period.Length() < 0 {
			t.Fatalf("candle %d has negative period length %v", i, candle.Period.Length())
		}
		// Reading every price as float64 must not panic (values may be
		// +-Inf after parsing huge exponents; that alone is not a failure).
		_ = candle.OpenPrice.Float()
		_ = candle.MaxPrice.Float()
		_ = candle.MinPrice.Float()
		_ = candle.ClosePrice.Float()
		_ = candle.Volume.Float()
	}
}
