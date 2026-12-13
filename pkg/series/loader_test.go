package series_test

import (
	"bytes"
	"encoding/json"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/irfndi/goflux/pkg/decimal"
	"github.com/irfndi/goflux/pkg/series"
)

func TestLoadCSV(t *testing.T) {
	csvData := `time,open,high,low,close,volume
2023-01-01T00:00:00Z,100,105,95,102,1000
2023-01-01T00:01:00Z,102,107,101,105,1100
2023-01-01T00:02:00Z,105,110,104,108,1200`

	reader := strings.NewReader(csvData)
	config := series.NewCSVConfig()
	config.TimeFormat = time.RFC3339

	ts, err := series.LoadCSV(reader, config)
	assert.NoError(t, err)
	assert.Equal(t, 3, ts.Length())

	assert.Equal(t, "100.00", ts.Candles[0].OpenPrice.FormattedString(2))
	assert.Equal(t, "105.00", ts.Candles[0].MaxPrice.FormattedString(2))
	assert.Equal(t, "95.00", ts.Candles[0].MinPrice.FormattedString(2))
	assert.Equal(t, "102.00", ts.Candles[0].ClosePrice.FormattedString(2))
	assert.Equal(t, "1000.00", ts.Candles[0].Volume.FormattedString(2))

	// Check duration fix
	assert.Equal(t, time.Minute, ts.Candles[0].Period.Length())
}

func TestLoadJSON(t *testing.T) {
	jsonData := `[
		{"time": "2023-01-01T00:00:00Z", "open": 100, "high": 105, "low": 95, "close": 102, "volume": 1000},
		{"time": "2023-01-01T00:01:00Z", "open": 102, "high": 107, "low": 101, "close": 105, "volume": 1100}
	]`

	reader := strings.NewReader(jsonData)
	ts, err := series.LoadJSON(reader, time.RFC3339)
	assert.NoError(t, err)
	assert.Equal(t, 2, ts.Length())

	assert.Equal(t, "100.00", ts.Candles[0].OpenPrice.FormattedString(2))
	assert.Equal(t, "105.00", ts.Candles[0].MaxPrice.FormattedString(2))
	assert.Equal(t, time.Minute, ts.Candles[0].Period.Length())
}

func TestLoadCSVRejectsMalformedRows(t *testing.T) {
	config := series.NewCSVConfig()
	config.TimeFormat = time.RFC3339

	_, err := series.LoadCSV(strings.NewReader("time,open,high,low,close\n2023-01-01T00:00:00Z,100,105"), config)
	assert.Error(t, err)

	_, err = series.LoadCSV(strings.NewReader("time,open,high,low,close\n2023-01-01T00:00:00Z,not-a-number,105,95,102"), config)
	assert.Error(t, err)
}

// canonicalSeries builds the 1,000-candle minute fixture used for the
// byte-count tests: prices 100.00..109.99 area with 101.51-style tokens.
func canonicalSeries(n int) *series.TimeSeries {
	ts := series.NewTimeSeries()
	t0 := time.Date(2023, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < n; i++ {
		open := 100 + float64(i)*0.01
		candle := series.NewCandle(series.NewTimePeriod(t0.Add(time.Duration(i)*time.Minute), time.Minute))
		candle.OpenPrice = decimal.New(open)
		candle.MaxPrice = decimal.New(open + 1.5)
		candle.MinPrice = decimal.New(open - 1.25)
		candle.ClosePrice = decimal.New(open + 0.75)
		candle.Volume = decimal.New(float64(1000 + i))
		ts.AddCandle(candle)
	}
	return ts
}

func TestJSONCompactByteCount(t *testing.T) {
	const n = 1000
	ts := canonicalSeries(n)

	legacy := make([]series.JSONCandle, 0, n)
	for _, candle := range ts.Candles {
		legacy = append(legacy, series.JSONCandle{
			Time:   candle.Period.Start.Format(time.RFC3339),
			Open:   candle.OpenPrice.Float(),
			High:   candle.MaxPrice.Float(),
			Low:    candle.MinPrice.Float(),
			Close:  candle.ClosePrice.Float(),
			Volume: candle.Volume.Float(),
		})
	}
	legacyBytes, err := json.Marshal(legacy)
	require.NoError(t, err)

	compactBytes, err := series.MarshalJSONCompact(ts)
	require.NoError(t, err)
	t.Logf("series(%d candles): legacy JSON %d bytes, compact %d bytes (%.1f%% of legacy)",
		n, len(legacyBytes), len(compactBytes), 100*float64(len(compactBytes))/float64(len(legacyBytes)))
	assert.Less(t, 2*len(compactBytes), len(legacyBytes), "compact must be under 50% of legacy")

	loaded, err := series.LoadJSON(bytes.NewReader(compactBytes), time.RFC3339)
	require.NoError(t, err)
	require.Equal(t, n, loaded.Length())
	assert.Equal(t, "100", loaded.Candles[0].OpenPrice.String())
	assert.Equal(t, "1000", loaded.Candles[0].Volume.String())
	assert.Equal(t, time.Minute, loaded.Candles[0].Period.Length())
	assert.True(t, loaded.Candles[0].Period.Start.Equal(ts.Candles[0].Period.Start))
	assert.True(t, loaded.Candles[n-1].Period.Start.Equal(ts.Candles[n-1].Period.Start))
	assert.InDelta(t, ts.Candles[n-1].ClosePrice.Float(), loaded.Candles[n-1].ClosePrice.Float(), 1e-9)
}

func TestWriteJSONCompactRoundTripFractionalAndZeroVolume(t *testing.T) {
	ts := series.NewTimeSeries()
	start := time.Date(2023, 6, 15, 12, 30, 45, 123456789, time.UTC)
	for i, volume := range []float64{0, 250.5} {
		candle := series.NewCandle(series.NewTimePeriod(start.Add(time.Duration(i)*time.Hour), time.Hour))
		candle.OpenPrice = decimal.NewFromString("123456789.123456789")
		candle.MaxPrice = decimal.New(200)
		candle.MinPrice = decimal.New(100)
		candle.ClosePrice = decimal.New(150.25)
		candle.Volume = decimal.New(volume)
		require.True(t, ts.AddCandle(candle))
	}

	compactBytes, err := series.MarshalJSONCompact(ts)
	require.NoError(t, err)
	// Full decimal precision is preserved as a raw number, and the
	// zero-volume row is trimmed to 4 fields.
	assert.Contains(t, string(compactBytes), "123456789.123456789")
	assert.NotContains(t, string(compactBytes), `"123456789`)

	loaded, err := series.LoadJSON(bytes.NewReader(compactBytes), "ignored-for-compact")
	require.NoError(t, err)
	require.Equal(t, 2, loaded.Length())
	assert.True(t, loaded.Candles[0].Period.Start.Equal(start))
	assert.Equal(t, "123456789.123456789", loaded.Candles[0].OpenPrice.String())
	assert.Equal(t, "0", loaded.Candles[0].Volume.String())
	assert.Equal(t, "250.5", loaded.Candles[1].Volume.String())
	assert.Equal(t, time.Hour, loaded.Candles[0].Period.Length())
}

func TestLoadJSONCompactIrregularTimes(t *testing.T) {
	ts := series.NewTimeSeries()
	base := time.Date(2023, 1, 1, 0, 0, 0, 500000000, time.UTC)
	for _, offset := range []time.Duration{0, time.Minute, 3 * time.Minute, 4*time.Minute + 30*time.Second} {
		candle := series.NewCandle(series.NewTimePeriod(base.Add(offset), time.Minute))
		candle.OpenPrice = decimal.New(100)
		candle.MaxPrice = decimal.New(101)
		candle.MinPrice = decimal.New(99)
		candle.ClosePrice = decimal.New(100.5)
		candle.Volume = decimal.New(10)
		require.True(t, ts.AddCandle(candle))
	}

	compactBytes, err := series.MarshalJSONCompact(ts)
	require.NoError(t, err)
	assert.Contains(t, string(compactBytes), `"ts":[`)

	loaded, err := series.LoadJSON(bytes.NewReader(compactBytes), time.RFC3339)
	require.NoError(t, err)
	require.Equal(t, 4, loaded.Length())
	for i, candle := range ts.Candles {
		assert.True(t, loaded.Candles[i].Period.Start.Equal(candle.Period.Start), "candle %d start", i)
	}
}

func TestLoadJSONCompactRejectsBadShapes(t *testing.T) {
	cases := map[string]string{
		"empty":              ``,
		"bad version":        `{"v":9,"t":1672531200,"c":[[1,2,3,4]]}`,
		"no timestamps":      `{"v":2,"c":[[1,2,3,4]]}`,
		"short row":          `{"v":2,"t":1672531200,"d":60,"c":[[1,2,3]]}`,
		"long row":           `{"v":2,"t":1672531200,"d":60,"c":[[1,2,3,4,5,6]]}`,
		"timestamp mismatch": `{"v":2,"ts":[1672531200,1672531260],"c":[[1,2,3,4]]}`,
		"garbage":            `nope`,
	}
	for name, data := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := series.LoadJSON(strings.NewReader(data), time.RFC3339)
			assert.Error(t, err)
		})
	}

	// Legacy arrays keep loading through the same entry point.
	legacy := `[{"time":"2023-01-01T00:00:00Z","open":100,"high":105,"low":95,"close":102,"volume":1000}]`
	ts, err := series.LoadJSON(strings.NewReader(legacy), time.RFC3339)
	require.NoError(t, err)
	assert.Equal(t, 1, ts.Length())

	// Empty compact series round-trips.
	emptyBytes, err := series.MarshalJSONCompact(series.NewTimeSeries())
	require.NoError(t, err)
	empty, err := series.LoadJSON(bytes.NewReader(emptyBytes), time.RFC3339)
	require.NoError(t, err)
	assert.Equal(t, 0, empty.Length())
}

func TestWriteJSONCompactRejectsNonFinite(t *testing.T) {
	ts := series.NewTimeSeries()
	candle := series.NewCandle(series.NewTimePeriod(time.Unix(1672531200, 0), time.Minute))
	candle.OpenPrice = decimal.New(math.Inf(1))
	ts.AddCandle(candle)
	_, err := series.MarshalJSONCompact(ts)
	assert.Error(t, err)
	assert.Error(t, series.WriteJSONCompact(nil, &bytes.Buffer{}))
}

func BenchmarkWriteJSONCompactBytes(b *testing.B) {
	ts := canonicalSeries(1000)
	compactBytes, err := series.MarshalJSONCompact(ts)
	require.NoError(b, err)
	b.ReportMetric(float64(len(compactBytes)), "payload-B/op")
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := series.MarshalJSONCompact(ts); err != nil {
			b.Fatal(err)
		}
	}
}

func TestLoadCSVRejectsOutOfOrderCandles(t *testing.T) {
	config := series.NewCSVConfig()
	config.TimeFormat = time.RFC3339
	data := "time,open,high,low,close\n" +
		"2023-01-01T00:01:00Z,100,105,95,102\n" +
		"2023-01-01T00:00:00Z,100,105,95,102\n"
	_, err := series.LoadCSV(strings.NewReader(data), config)
	assert.Error(t, err)
}
