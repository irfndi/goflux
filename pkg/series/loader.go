package series

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/irfndi/goflux/pkg/decimal"
)

// CSVConfig describes how to parse a CSV file into a TimeSeries
type CSVConfig struct {
	TimeFormat  string
	TimeIndex   int
	OpenIndex   int
	HighIndex   int
	LowIndex    int
	CloseIndex  int
	VolumeIndex int
	HasHeader   bool
}

// NewCSVConfig returns a default CSVConfig with standard indices
func NewCSVConfig() CSVConfig {
	return CSVConfig{
		TimeFormat:  time.RFC3339,
		TimeIndex:   0,
		OpenIndex:   1,
		HighIndex:   2,
		LowIndex:    3,
		CloseIndex:  4,
		VolumeIndex: 5,
		HasHeader:   true,
	}
}

// LoadCSV parses CSV data from an io.Reader and returns a TimeSeries
func LoadCSV(reader io.Reader, config CSVConfig) (*TimeSeries, error) {
	if err := config.validate(); err != nil {
		return nil, err
	}

	csvReader := csv.NewReader(reader)
	// Records are parsed into candles immediately and never retained, so
	// the record slice can be reused across rows.
	csvReader.ReuseRecord = true
	if config.HasHeader {
		_, err := csvReader.Read() // Skip header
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

		// Calculate duration if possible, otherwise assume 1 min or similar?
		// Better to let user specify or infer from first two candles.
		// For now, we'll use a fixed duration of 0 and let users use resample or fix it later.
		// Actually, NewTimePeriod needs a duration.

		candle := NewCandle(NewTimePeriod(t, 0)) // Initial duration 0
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

	fixDurations(ts)
	return ts, nil
}

// fixDurations sets each candle's period end from the first interval
// (1 minute for a single candle), matching historic loader behavior.
// Callers pass a still-private series, so candles are indexed directly.
func fixDurations(ts *TimeSeries) {
	if len(ts.Candles) >= 2 {
		d := ts.Candles[1].Period.Start.Sub(ts.Candles[0].Period.Start)
		for _, candle := range ts.Candles {
			candle.Period.End = candle.Period.Start.Add(d)
		}
	} else if len(ts.Candles) == 1 {
		ts.Candles[0].Period.End = ts.Candles[0].Period.Start.Add(time.Minute)
	}
}

// JSONCandle represents a single candle in JSON format
type JSONCandle struct {
	Time   string  `json:"time"`
	Open   float64 `json:"open"`
	High   float64 `json:"high"`
	Low    float64 `json:"low"`
	Close  float64 `json:"close"`
	Volume float64 `json:"volume"`
}

// LoadJSON parses JSON data from an io.Reader and returns a TimeSeries.
//
// Two shapes are accepted:
//
//   - legacy: a JSON array of JSONCandle objects. Times are parsed with
//     timeFormat.
//   - compact (v2, written by WriteJSONCompact): a single object with rows
//     of raw numbers and timestamps stored once. timeFormat is ignored and
//     timestamps are reconstructed in UTC.
func LoadJSON(reader io.Reader, timeFormat string) (*TimeSeries, error) {
	data, err := io.ReadAll(reader)
	if err != nil {
		return nil, fmt.Errorf("error decoding JSON: %w", err)
	}
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return nil, fmt.Errorf("error decoding JSON: %w", io.EOF)
	}

	switch trimmed[0] {
	case '[':
		return loadJSONLegacy(trimmed, timeFormat)
	case '{':
		return loadJSONCompact(trimmed)
	default:
		return nil, fmt.Errorf("error decoding JSON: unexpected leading byte %q", trimmed[0])
	}
}

func loadJSONLegacy(data []byte, timeFormat string) (*TimeSeries, error) {
	var jsonCandles []JSONCandle
	decoder := json.NewDecoder(bytes.NewReader(data))
	if err := decoder.Decode(&jsonCandles); err != nil {
		return nil, fmt.Errorf("error decoding JSON: %w", err)
	}

	ts := NewTimeSeries()
	for _, jc := range jsonCandles {
		t, err := time.Parse(timeFormat, jc.Time)
		if err != nil {
			return nil, fmt.Errorf("error parsing time %s: %w", jc.Time, err)
		}

		candle := NewCandle(NewTimePeriod(t, 0))
		candle.OpenPrice = decimal.New(jc.Open)
		candle.MaxPrice = decimal.New(jc.High)
		candle.MinPrice = decimal.New(jc.Low)
		candle.ClosePrice = decimal.New(jc.Close)
		candle.Volume = decimal.New(jc.Volume)

		if err := ts.AddCandleErr(candle); err != nil {
			return nil, fmt.Errorf("error adding JSON candle %q: %w", jc.Time, err)
		}
	}

	fixDurations(ts)
	return ts, nil
}

// compactSeriesJSON is the v2 opt-in format written by WriteJSONCompact:
//
//	{"v":2,"t":1672531200,"d":60000000000,"c":[[open,high,low,close,volume],...]}
//
// "t" is the first candle's unix seconds, "n" its nanosecond fraction
// (omitted when zero), "d" the uniform interval in nanoseconds (omitted
// when there are fewer than 2 candles). Irregular spacing replaces
// "t"/"d" with "ts" (unix seconds per candle) plus optional "ns"
// (nanosecond fractions). A row's trailing zero volume is omitted, so
// rows hold 4 or 5 numbers. Values are raw JSON numbers preserved at
// full decimal precision (no float64 round-trip, no quoting).
type compactSeriesJSON struct {
	V       int                 `json:"v"`
	T       *int64              `json:"t"`
	N       int64               `json:"n"`
	D       int64               `json:"d"`
	TS      []int64             `json:"ts"`
	NS      []int64             `json:"ns"`
	Candles [][]json.RawMessage `json:"c"`
}

func loadJSONCompact(data []byte) (*TimeSeries, error) {
	var compact compactSeriesJSON
	decoder := json.NewDecoder(bytes.NewReader(data))
	if err := decoder.Decode(&compact); err != nil {
		return nil, fmt.Errorf("error decoding JSON: %w", err)
	}
	if compact.V != 2 {
		return nil, fmt.Errorf("error decoding JSON: unsupported compact series version %d", compact.V)
	}
	if compact.Candles == nil {
		compact.Candles = [][]json.RawMessage{}
	}

	times, err := compactTimes(&compact, len(compact.Candles))
	if err != nil {
		return nil, err
	}

	ts := NewTimeSeries()
	for i, row := range compact.Candles {
		if len(row) < 4 || len(row) > 5 {
			return nil, fmt.Errorf("error decoding JSON candle %d: compact row has %d fields, want 4 or 5", i, len(row))
		}
		values := make([]decimal.Decimal, 5)
		for j := range values {
			values[j] = decimal.ZERO
		}
		for j, raw := range row {
			value, err := parseCompactDecimal(raw)
			if err != nil {
				return nil, fmt.Errorf("error decoding JSON candle %d field %d: %w", i, j, err)
			}
			values[j] = value
		}

		candle := NewCandle(NewTimePeriod(times[i], 0))
		candle.OpenPrice = values[0]
		candle.MaxPrice = values[1]
		candle.MinPrice = values[2]
		candle.ClosePrice = values[3]
		candle.Volume = values[4]
		if err := ts.AddCandleErr(candle); err != nil {
			return nil, fmt.Errorf("error adding JSON candle %q: %w", times[i].Format(time.RFC3339), err)
		}
	}

	fixDurations(ts)
	return ts, nil
}

func compactTimes(compact *compactSeriesJSON, count int) ([]time.Time, error) {
	times := make([]time.Time, count)
	if count == 0 {
		return times, nil
	}
	switch {
	case compact.TS != nil:
		if len(compact.TS) != count {
			return nil, fmt.Errorf("error decoding JSON: %d timestamps for %d candles", len(compact.TS), count)
		}
		if compact.NS != nil && len(compact.NS) != count {
			return nil, fmt.Errorf("error decoding JSON: %d nanosecond fractions for %d candles", len(compact.NS), count)
		}
		for i := range times {
			var nsec int64
			if compact.NS != nil {
				nsec = compact.NS[i]
			}
			times[i] = time.Unix(compact.TS[i], nsec).UTC()
		}
	case compact.T != nil:
		start := time.Unix(*compact.T, compact.N).UTC()
		for i := range times {
			times[i] = start.Add(time.Duration(compact.D) * time.Duration(i))
		}
	default:
		return nil, fmt.Errorf("error decoding JSON: compact series has no timestamps")
	}
	return times, nil
}

func parseCompactDecimal(raw json.RawMessage) (decimal.Decimal, error) {
	s := strings.TrimSpace(string(raw))
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		s = s[1 : len(s)-1]
	}
	return decimal.NewFromStringWithError(s)
}

// WriteJSONCompact writes ts in the compact v2 JSON format described on
// compactSeriesJSON. It is opt-in: LoadJSON continues to read the legacy
// array-of-objects shape, and existing files are unaffected. On a
// canonical 1,000-candle minute series this is under half the bytes of
// the legacy shape (101.4 bytes/candle). Values are emitted at full
// decimal precision as raw numbers; timestamps are normalised to UTC.
func WriteJSONCompact(ts *TimeSeries, writer io.Writer) error {
	if ts == nil {
		return fmt.Errorf("time series cannot be nil")
	}
	candles := ts.CandlesSnapshot()
	for i, candle := range candles {
		if candle == nil {
			return fmt.Errorf("candle %d is nil", i)
		}
		for _, value := range []decimal.Decimal{candle.OpenPrice, candle.MaxPrice, candle.MinPrice, candle.ClosePrice, candle.Volume} {
			if _, err := compactDecimalToken(value); err != nil {
				return err
			}
		}
	}

	var buf bytes.Buffer
	buf.WriteString(`{"v":2`)
	switch {
	case len(candles) == 0:
	case uniformSpacing(candles):
		first := candles[0].Period.Start
		fmt.Fprintf(&buf, `,"t":%d`, first.Unix())
		if nsec := int64(first.Nanosecond()); nsec != 0 {
			fmt.Fprintf(&buf, `,"n":%d`, nsec)
		}
		if len(candles) >= 2 {
			fmt.Fprintf(&buf, `,"d":%d`, int64(candles[1].Period.Start.Sub(first)))
		}
	default:
		buf.WriteString(`,"ts":[`)
		hasFraction := false
		for i, candle := range candles {
			if i > 0 {
				buf.WriteByte(',')
			}
			fmt.Fprintf(&buf, "%d", candle.Period.Start.Unix())
			if candle.Period.Start.Nanosecond() != 0 {
				hasFraction = true
			}
		}
		buf.WriteByte(']')
		if hasFraction {
			buf.WriteString(`,"ns":[`)
			for i, candle := range candles {
				if i > 0 {
					buf.WriteByte(',')
				}
				fmt.Fprintf(&buf, "%d", candle.Period.Start.Nanosecond())
			}
			buf.WriteByte(']')
		}
	}

	buf.WriteString(`,"c":[`)
	for i, candle := range candles {
		if i > 0 {
			buf.WriteByte(',')
		}
		values := []decimal.Decimal{candle.OpenPrice, candle.MaxPrice, candle.MinPrice, candle.ClosePrice}
		if !candle.Volume.IsZero() {
			values = append(values, candle.Volume)
		}
		buf.WriteByte('[')
		for j, value := range values {
			if j > 0 {
				buf.WriteByte(',')
			}
			token, _ := compactDecimalToken(value) // validated above
			buf.WriteString(token)
		}
		buf.WriteByte(']')
	}
	buf.WriteString("]}\n")

	_, err := writer.Write(buf.Bytes())
	return err
}

// MarshalJSONCompact returns WriteJSONCompact's output as bytes.
func MarshalJSONCompact(ts *TimeSeries) ([]byte, error) {
	var buf bytes.Buffer
	if err := WriteJSONCompact(ts, &buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func uniformSpacing(candles []*Candle) bool {
	if len(candles) < 2 {
		return true
	}
	d := candles[1].Period.Start.Sub(candles[0].Period.Start)
	for i := 2; i < len(candles); i++ {
		if candles[i].Period.Start.Sub(candles[i-1].Period.Start) != d {
			return false
		}
	}
	return true
}

// compactDecimalToken renders d as a raw JSON number, rejecting the
// non-finite tokens (+Inf/-Inf/NaN) big.Float text can produce, which
// are not valid JSON numbers.
func compactDecimalToken(d decimal.Decimal) (string, error) {
	s := d.String()
	// 'f' text for a finite value is digits, '.' and '-' only; the
	// non-finite forms (+Inf/-Inf/NaN) contain letters.
	if s == "" || strings.ContainsAny(s, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ") {
		return "", fmt.Errorf("decimal value %q cannot be encoded as a JSON number", s)
	}
	return s, nil
}

func (config CSVConfig) validate() error {
	if config.TimeFormat == "" {
		return fmt.Errorf("CSV time format cannot be empty")
	}
	for name, index := range map[string]int{
		"time": config.TimeIndex, "open": config.OpenIndex, "high": config.HighIndex,
		"low": config.LowIndex, "close": config.CloseIndex,
	} {
		if index < 0 {
			return fmt.Errorf("CSV %s index cannot be negative: %d", name, index)
		}
	}
	if config.VolumeIndex < -1 {
		return fmt.Errorf("CSV volume index cannot be less than -1: %d", config.VolumeIndex)
	}
	return nil
}

func (config CSVConfig) maxIndex() int {
	maxIndex := config.TimeIndex
	for _, index := range []int{config.OpenIndex, config.HighIndex, config.LowIndex, config.CloseIndex} {
		if index > maxIndex {
			maxIndex = index
		}
	}
	return maxIndex
}
