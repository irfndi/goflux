package series

import (
	"encoding/csv"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/irfndi/goflux/pkg/decimal"
)

// referenceLoadCSV is the pre-fast-scanner loader logic (encoding/csv,
// time.Parse, AddCandleErr) used as an oracle for scanner equivalence.
func referenceLoadCSV(reader io.Reader, config CSVConfig) (*TimeSeries, error) {
	csvReader := csv.NewReader(reader)
	csvReader.ReuseRecord = true
	if config.HasHeader {
		_, err := csvReader.Read()
		if err != nil {
			return nil, fmt.Errorf("error reading CSV header: %w", err)
		}
	}
	ts := NewTimeSeries()
	rowNumber := 1
	if config.HasHeader {
		rowNumber++
	}
	for {
		record, err := csvReader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("error reading CSV record on row %d: %w", rowNumber, err)
		}
		if required := config.maxIndex(); required >= len(record) {
			return nil, fmt.Errorf("CSV row %d has %d fields; index %d is out of range", rowNumber, len(record), required)
		}
		t, err := time.Parse(config.TimeFormat, record[config.TimeIndex])
		if err != nil {
			return nil, fmt.Errorf("error parsing time on row %d: %w", rowNumber, err)
		}
		candle := NewCandle(NewTimePeriod(t, 0))
		var parseDecimal = func(label string, index int) (decimal.Decimal, error) {
			value, parseErr := decimal.NewFromStringWithError(record[index])
			if parseErr != nil {
				return decimal.ZERO, fmt.Errorf("error parsing %s on row %d: %w", label, rowNumber, parseErr)
			}
			return value, nil
		}
		if candle.OpenPrice, err = parseDecimal("open", config.OpenIndex); err != nil {
			return nil, err
		}
		if candle.MaxPrice, err = parseDecimal("high", config.HighIndex); err != nil {
			return nil, err
		}
		if candle.MinPrice, err = parseDecimal("low", config.LowIndex); err != nil {
			return nil, err
		}
		if candle.ClosePrice, err = parseDecimal("close", config.CloseIndex); err != nil {
			return nil, err
		}
		if config.VolumeIndex >= 0 && config.VolumeIndex < len(record) {
			if candle.Volume, err = parseDecimal("volume", config.VolumeIndex); err != nil {
				return nil, err
			}
		}
		if err := ts.AddCandleErr(candle); err != nil {
			return nil, fmt.Errorf("error adding CSV row %d: %w", rowNumber, err)
		}
		rowNumber++
	}
	if len(ts.Candles) >= 2 {
		d := ts.Candles[1].Period.Start.Sub(ts.Candles[0].Period.Start)
		for _, candle := range ts.Candles {
			candle.Period.End = candle.Period.Start.Add(d)
		}
	} else if len(ts.Candles) == 1 {
		ts.Candles[0].Period.End = ts.Candles[0].Period.Start.Add(time.Minute)
	}
	return ts, nil
}

func compareLoadCSV(t *testing.T, name, data string, config CSVConfig) {
	t.Helper()
	got, gotErr := LoadCSV(strings.NewReader(data), config)
	want, wantErr := referenceLoadCSV(strings.NewReader(data), config)
	if (gotErr == nil) != (wantErr == nil) {
		t.Fatalf("%s: error mismatch got %v want %v", name, gotErr, wantErr)
	}
	if gotErr != nil {
		if gotErr.Error() != wantErr.Error() {
			t.Fatalf("%s: error text got %q want %q", name, gotErr.Error(), wantErr.Error())
		}
		return
	}
	if got.Length() != want.Length() {
		t.Fatalf("%s: length got %d want %d", name, got.Length(), want.Length())
	}
	for i := range want.Candles {
		g, w := got.Candles[i], want.Candles[i]
		if !g.Period.Start.Equal(w.Period.Start) || !g.Period.End.Equal(w.Period.End) {
			t.Fatalf("%s candle %d: period got %v want %v", name, i, g.Period, w.Period)
		}
		if g.OpenPrice.String() != w.OpenPrice.String() || g.MaxPrice.String() != w.MaxPrice.String() ||
			g.MinPrice.String() != w.MinPrice.String() || g.ClosePrice.String() != w.ClosePrice.String() ||
			g.Volume.String() != w.Volume.String() {
			t.Fatalf("%s candle %d: prices got %+v want %+v", name, i, g, w)
		}
	}
}

func TestLoadCSVFastScannerEquivalence(t *testing.T) {
	def := NewCSVConfig()
	noHeader := NewCSVConfig()
	noHeader.HasHeader = false
	noVol := NewCSVConfig()
	noVol.VolumeIndex = -1
	reordered := CSVConfig{TimeFormat: time.RFC3339, TimeIndex: 1, OpenIndex: 2, HighIndex: 3, LowIndex: 4, CloseIndex: 5, VolumeIndex: 0, HasHeader: true}

	cases := []struct {
		name   string
		data   string
		config CSVConfig
	}{
		{"basic", "time,open,high,low,close,volume\n2023-01-01T00:00:00Z,100,105,95,102,1000\n2023-01-01T00:01:00Z,102,107,101,105,1100\n", def},
		{"crlf", "time,open,high,low,close,volume\r\n2023-01-01T00:00:00Z,100,105,95,102,1000\r\n2023-01-01T00:01:00Z,102,107,101,105,1100\r\n", def},
		{"mixed endings", "time,open,high,low,close,volume\r\n2023-01-01T00:00:00Z,100,105,95,102,1000\n2023-01-01T00:01:00Z,102,107,101,105,1100\r\n", def},
		{"blank lines", "\ntime,open,high,low,close,volume\n\n2023-01-01T00:00:00Z,100,105,95,102,1000\n\n\n2023-01-01T00:01:00Z,102,107,101,105,1100\n\n", def},
		{"no final newline", "time,open,high,low,close,volume\n2023-01-01T00:00:00Z,100,105,95,102,1000", def},
		{"trailing CR at EOF", "time,open,high,low,close,volume\n2023-01-01T00:00:00Z,100,105,95,102,1000\r", def},
		{"field count mismatch after blank", "time,open,high,low,close,volume\n2023-01-01T00:00:00Z,100,105,95,102,1000\n\n2023-01-01T00:01:00Z,102,107\n", def},
		{"extra fields", "time,open,high,low,close,volume\n2023-01-01T00:00:00Z,100,105,95,102,1000,999\n", def},
		{"whitespace line", "time,open,high,low,close,volume\n2023-01-01T00:00:00Z,100,105,95,102,1000\n   \n2023-01-01T00:01:00Z,102,107,101,105,1100\n", def},
		{"header only", "time,open,high,low,close,volume\n", def},
		{"empty with header", "", def},
		{"blank only with header", "\n\n\n", def},
		{"empty no header", "", noHeader},
		{"blank only no header", "\n\r\n\n", noHeader},
		{"single row no header", "2023-01-01T00:00:00Z,100,105,95,102,1000\n", noHeader},
		{"short header sets count", "time,open,high\n2023-01-01T00:00:00Z,100,105\n", def},
		{"no volume index", "time,open,high,low,close\n2023-01-01T00:00:00Z,100,105,95,102\n", noVol},
		{"reordered columns", "volume,time,open,high,low,close\n1000,2023-01-01T00:00:00Z,100,105,95,102\n", reordered},
		{"bad decimal after blanks", "time,open,high,low,close,volume\n\n2023-01-01T00:00:00Z,100,105,95,102,1000\n\n2023-01-01T00:01:00Z,not-a-number,107,101,105,1100\n", def},
		{"bad time after blanks", "time,open,high,low,close,volume\n\n2023-01-01T00:00:00Z,100,105,95,102,1000\n\nbogus,102,107,101,105,1100\n", def},
		{"out of order after blanks", "time,open,high,low,close,volume\n\n2023-01-01T00:01:00Z,100,105,95,102,1000\n\n2023-01-01T00:00:00Z,102,107,101,105,1100\n", def},
		{"trailing comma empty volume", "time,open,high,low,close,volume\n2023-01-01T00:00:00Z,100,105,95,102,\n", def},
		{"trailing comma extra field", "time,open,high,low,close,volume,\n2023-01-01T00:00:00Z,100,105,95,102,1000,\n", def},
		{"quoted fields fallback", "time,open,high,low,close,volume\n\"2023-01-01T00:00:00Z\",\"100\",\"105\",\"95\",\"102\",\"1000\"\n", def},
		{"quoted comma fraction fallback", "time,open,high,low,close,volume\n\"2023-01-01T00:00:00,5Z\",100,105,95,102,1000\n", def},
		{"bare quote fallback", "time,open,high,low,close,volume\n2023-01-01T00:00:00Z,10\"0,105,95,102,1000\n", def},
		{"unterminated quote fallback", "time,open,high,low,close,volume\n\"2023-01-01T00:00:00Z,100,105,95,102,1000\n", def},
		{"multiline quoted fallback", "time,open,high,low,close,volume\n2023-01-01T00:00:00Z,\"10\n0\",105,95,102,1000\n", def},
		{"decimal formats", "time,open,high,low,close,volume\n2023-01-01T00:00:00Z,100.50,105.25,95.125,102.75,1e3\n2023-01-01T00:01:00Z,-5,+7,.5,102.,0\n", def},
		{"spaces in fields", "time,open,high,low,close,volume\n2023-01-01T00:00:00Z, 100,105,95,102,1000\n", def},
		{"offset and fraction times", "time,open,high,low,close,volume\n2023-01-01T08:00:00.123+08:00,100,105,95,102,1000\n2023-01-01T01:01:00-01:00,102,107,101,105,1100\n", def},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			compareLoadCSV(t, tc.name, tc.data, tc.config)
		})
	}
}

func TestLoadCSVFastScannerGenerated(t *testing.T) {
	var b strings.Builder
	b.WriteString("time,open,high,low,close,volume\r\n")
	base := time.Date(2023, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < 2000; i++ {
		if i%97 == 0 {
			b.WriteString("\r\n")
		}
		ts := base.Add(time.Duration(i) * time.Minute).Format(time.RFC3339)
		fmt.Fprintf(&b, "%s,%d.5,%d,%d,%d,%d\r\n", ts, 100+i%50, 110, 90, 105, 1000+i)
	}
	compareLoadCSV(t, "generated crlf blanks", b.String(), NewCSVConfig())
}
