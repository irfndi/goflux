package series

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"sync/atomic"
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

	// For inputs up to maxFastCSVBytes we materialize the data so unquoted
	// CSV can use the fast scanner below. Larger inputs stream through
	// encoding/csv instead, bounding memory regardless of input size.
	// Any '"' in buffered data (quoted fields, bare-quote errors,
	// multiline quoted records) delegates to encoding/csv over the
	// buffered bytes, preserving its semantics and errors exactly.
	const maxFastCSVBytes = 32 << 20
	var nextRecord func() ([]string, error)
	if lr, ok := reader.(interface{ Len() int }); ok && lr.Len() > maxFastCSVBytes {
		csvReader := csv.NewReader(reader)
		csvReader.ReuseRecord = true
		nextRecord = csvReader.Read
	}
	if nextRecord == nil {
		var input bytes.Buffer
		if lr, ok := reader.(interface{ Len() int }); ok {
			if hint := lr.Len(); hint > 0 {
				if hint > maxFastCSVBytes {
					hint = maxFastCSVBytes
				}
				input.Grow(hint)
			}
		}
		_, readErr := input.ReadFrom(io.LimitReader(reader, maxFastCSVBytes+1))
		data := input.Bytes()
		if readErr != nil {
			if config.HasHeader {
				return nil, fmt.Errorf("error reading CSV header: %w", readErr)
			}
			return nil, fmt.Errorf("error reading CSV record on row 1: %w", readErr)
		}
		if len(data) > maxFastCSVBytes {
			csvReader := csv.NewReader(io.MultiReader(bytes.NewReader(data), reader))
			csvReader.ReuseRecord = true
			nextRecord = csvReader.Read
		} else if bytes.IndexByte(data, '"') >= 0 {
			csvReader := csv.NewReader(bytes.NewReader(data))
			csvReader.ReuseRecord = true
			nextRecord = csvReader.Read
		} else {
			source := &fastCSVSource{data: string(data)}
			nextRecord = source.readRecord
		}
	}
	if config.HasHeader {
		if _, err := nextRecord(); err != nil { // Skip header
			return nil, fmt.Errorf("error reading CSV header: %w", err)
		}
	}

	ts := NewTimeSeries()
	rowNumber := 1
	if config.HasHeader {
		rowNumber++
	}
	requiredFields := config.maxIndex() + 1
	useFastTime := config.TimeFormat == time.RFC3339
	for {
		record, err := nextRecord()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("error reading CSV record on row %d: %w", rowNumber, err)
		}
		if requiredFields > len(record) {
			return nil, fmt.Errorf("CSV row %d has %d fields; index %d is out of range", rowNumber, len(record), requiredFields-1)
		}

		timeValue := record[config.TimeIndex]
		var t time.Time
		if useFastTime {
			if ft, ok := parseRFC3339Fast(timeValue); ok {
				t = ft
			} else {
				// Anything outside the strict fast-path subset (comma
				// fractional seconds are handled inside the fast path,
				// offset hours of 24, single-digit hours, malformed
				// strings, ...) is delegated to time.Parse so that
				// acceptance and error values match the standard
				// library exactly.
				var parseErr error
				t, parseErr = time.Parse(config.TimeFormat, timeValue)
				if parseErr != nil {
					return nil, fmt.Errorf("error parsing time on row %d: %w", rowNumber, parseErr)
				}
			}
		} else {
			var parseErr error
			t, parseErr = time.Parse(config.TimeFormat, timeValue)
			if parseErr != nil {
				return nil, fmt.Errorf("error parsing time on row %d: %w", rowNumber, parseErr)
			}
		}

		// Period End initially equals Start (duration fixed up below);
		// constructing it directly avoids a no-op Start.Add(0) per row.
		candle := NewCandle(TimePeriod{Start: t, End: t})
		if candle.OpenPrice, err = parseCSVDecimal("open", record[config.OpenIndex], rowNumber); err != nil {
			return nil, err
		}
		if candle.MaxPrice, err = parseCSVDecimal("high", record[config.HighIndex], rowNumber); err != nil {
			return nil, err
		}
		if candle.MinPrice, err = parseCSVDecimal("low", record[config.LowIndex], rowNumber); err != nil {
			return nil, err
		}
		if candle.ClosePrice, err = parseCSVDecimal("close", record[config.CloseIndex], rowNumber); err != nil {
			return nil, err
		}
		if config.VolumeIndex >= 0 && config.VolumeIndex < len(record) {
			if candle.Volume, err = parseCSVDecimal("volume", record[config.VolumeIndex], rowNumber); err != nil {
				return nil, err
			}
		}

		// ts is not published yet, so append directly instead of taking
		// AddCandleErr's lock per row. The ordering rule and error text
		// replicate AddCandleErr exactly.
		if n := len(ts.Candles); n > 0 {
			last := ts.Candles[n-1]
			if candle.Period.Since(last.Period) < 0 {
				return nil, fmt.Errorf("error adding CSV row %d: %w", rowNumber,
					fmt.Errorf("candle period (%v) is not after last candle period (%v)", candle.Period, last.Period))
			}
		}
		ts.Candles = append(ts.Candles, candle)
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

// fastCSVSource scans unquoted CSV records (no '"' anywhere in the
// input; LoadCSV delegates quoted inputs to encoding/csv). It
// replicates the encoding/csv behaviors LoadCSV relies on: records
// split on '\n' with a trailing '\r' dropped (covering "\r\n" and a
// trailing '\r' at EOF), empty lines skipped, and the first record
// fixing the expected field count with csv.ErrFieldCount errors
// (physical 1-based line numbers) thereafter. The returned slice is
// reused across calls, like csv.Reader with ReuseRecord.
type fastCSVSource struct {
	data     string
	pos      int
	line     int // count of physical lines consumed so far
	expected int
	fields   []string
}

func (s *fastCSVSource) readRecord() ([]string, error) {
	for s.pos < len(s.data) {
		recLine := s.line + 1
		rest := s.data[s.pos:]
		var line string
		if i := strings.IndexByte(rest, '\n'); i >= 0 {
			line = rest[:i]
			s.pos += i + 1
		} else {
			line = rest
			s.pos = len(s.data)
		}
		s.line++
		line = strings.TrimSuffix(line, "\r")
		if line == "" {
			continue // Skip empty lines, like encoding/csv.
		}
		s.fields = s.fields[:0]
		start := 0
		for {
			i := strings.IndexByte(line[start:], ',')
			if i < 0 {
				s.fields = append(s.fields, line[start:])
				break
			}
			s.fields = append(s.fields, line[start:start+i])
			start += i + 1
		}
		if s.expected == 0 {
			s.expected = len(s.fields)
		} else if len(s.fields) != s.expected {
			return s.fields, &csv.ParseError{
				StartLine: recLine,
				Line:      recLine,
				Column:    1,
				Err:       csv.ErrFieldCount,
			}
		}
		return s.fields, nil
	}
	return nil, io.EOF
}

func parseCSVDecimal(label, value string, rowNumber int) (decimal.Decimal, error) {
	parsed, err := decimal.NewFromStringWithError(value)
	if err != nil {
		return decimal.ZERO, fmt.Errorf("error parsing %s on row %d: %w", label, rowNumber, err)
	}
	return parsed, nil
}

// parseRFC3339Fast parses the strict RFC3339 subset accepted by
// time.Parse's internal fast path (two-digit fields, '.' or ','
// fractional seconds truncated to nanoseconds beyond nine digits,
// 'Z' or a ±hh:mm offset with hour <= 23 and minute <= 59), without
// allocating. It returns ok=false for anything outside that subset;
// callers must fall back to time.Parse, which produces the canonical
// result or error for those inputs (e.g. offset "+24:00", "+00:60",
// single-digit hours, malformed strings, and any numeric offset that
// matches time.Local at the parsed instant — stdlib's local-zone match
// behavior changed in Go 1.23, so that case always delegates).
func parseRFC3339Fast(s string) (time.Time, bool) {
	if len(s) < len("2006-01-02T15:04:05Z") {
		return time.Time{}, false
	}
	if s[4] != '-' || s[7] != '-' || s[10] != 'T' || s[13] != ':' || s[16] != ':' {
		return time.Time{}, false
	}
	d0 := s[0] - '0'
	d1 := s[1] - '0'
	d2 := s[2] - '0'
	d3 := s[3] - '0'
	if d0 > 9 || d1 > 9 || d2 > 9 || d3 > 9 {
		return time.Time{}, false
	}
	year := int(d0)*1000 + int(d1)*100 + int(d2)*10 + int(d3)

	month, ok := twoDigitAt(s, 5)
	if !ok || month < 1 || month > 12 {
		return time.Time{}, false
	}
	day, ok := twoDigitAt(s, 8)
	if !ok || day < 1 {
		return time.Time{}, false
	}
	limit := daysInMonthFast[month-1]
	if month == 2 && year%4 == 0 && (year%100 != 0 || year%400 == 0) {
		limit = 29
	}
	if day > limit {
		return time.Time{}, false
	}
	hour, ok := twoDigitAt(s, 11)
	if !ok || hour > 23 {
		return time.Time{}, false
	}
	minute, ok := twoDigitAt(s, 14)
	if !ok || minute > 59 {
		return time.Time{}, false
	}
	sec, ok := twoDigitAt(s, 17)
	if !ok || sec > 59 {
		return time.Time{}, false
	}

	i := 19
	nsec := 0
	if i < len(s) && (s[i] == '.' || s[i] == ',') {
		if i+1 >= len(s) || s[i+1]-'0' > 9 {
			return time.Time{}, false
		}
		j := i + 1
		digits := 0
		for j < len(s) {
			d := s[j] - '0'
			if d > 9 {
				break
			}
			if digits < 9 {
				nsec = nsec*10 + int(d)
			}
			digits++
			j++
		}
		if digits < 9 {
			nsec *= pow10Fast[9-digits]
		}
		i = j
	}

	unixSec := daysFromCivilFast(year, month, day)*86400 +
		int64(hour)*3600 + int64(minute)*60 + int64(sec)

	rest := s[i:]
	if len(rest) == 1 && rest[0] == 'Z' {
		return time.Unix(unixSec, int64(nsec)).UTC(), true
	}
	if len(rest) != len("-07:00") || (rest[0] != '+' && rest[0] != '-') || rest[3] != ':' {
		return time.Time{}, false
	}
	offHour, ok := twoDigitAt(rest, 1)
	if !ok || offHour > 23 {
		return time.Time{}, false
	}
	offMin, ok := twoDigitAt(rest, 4)
	if !ok || offMin > 59 {
		return time.Time{}, false
	}
	zoneOffset := (offHour*60 + offMin) * 60
	if rest[0] == '-' {
		zoneOffset = -zoneOffset
	}
	t := time.Unix(unixSec-int64(zoneOffset), int64(nsec))
	// t is already in time.Local (time.Unix semantics). When the parsed
	// offset matches the local offset at this instant, delegate to
	// time.Parse: Go versions differ on whether the result is Local or
	// an unnamed fixed zone, and only the stdlib of the running version
	// can match itself. Non-matching offsets behave identically across
	// versions (unnamed fixed zone) and stay on the fast path.
	if _, localOffset := t.Zone(); localOffset == zoneOffset {
		return time.Time{}, false
	}
	return t.In(fixedZoneForOffset(zoneOffset)), true
}

// daysFromCivilFast returns days since 1970-01-01 for a valid
// proleptic Gregorian date (Hinnant's algorithm). Callers must have
// validated month/day ranges, including leap years.
func daysFromCivilFast(y, m, d int) int64 {
	yy := y
	if m <= 2 {
		yy--
	}
	era := yy / 400
	if yy%400 != 0 && yy < 0 {
		era--
	}
	yoe := yy - era*400
	mp := m - 3
	if m <= 2 {
		mp = m + 9
	}
	doy := (153*mp+2)/5 + d - 1
	doe := yoe*365 + yoe/4 - yoe/100 + doy
	return int64(era)*146097 + int64(doe) - 719468
}

// fixedZoneCache shares one immutable *time.Location per distinct
// numeric offset (minutes in [-1439, 1439]) instead of allocating a
// new FixedZone per parsed timestamp like time.Parse does. Location
// values are safe to share (time.UTC/time.Local are shared likewise)
// and Zone()/String() results are unchanged.
var fixedZoneCache [2879]atomic.Pointer[time.Location]

func fixedZoneForOffset(zoneOffset int) *time.Location {
	idx := zoneOffset/60 + 1439
	if idx < 0 || idx >= len(fixedZoneCache) {
		return time.FixedZone("", zoneOffset)
	}
	if loc := fixedZoneCache[idx].Load(); loc != nil {
		return loc
	}
	loc := time.FixedZone("", zoneOffset)
	if fixedZoneCache[idx].CompareAndSwap(nil, loc) {
		return loc
	}
	return fixedZoneCache[idx].Load()
}

var daysInMonthFast = [12]int{31, 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31}

var pow10Fast = [10]int{1, 10, 100, 1000, 10000, 100000, 1000000, 10000000, 100000000, 1000000000}

func twoDigitAt(s string, i int) (int, bool) {
	d1 := s[i] - '0'
	d2 := s[i+1] - '0'
	if d1 > 9 || d2 > 9 {
		return 0, false
	}
	return int(d1)*10 + int(d2), true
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
	ts.Candles = make([]*Candle, 0, len(jsonCandles))
	useFastTime := timeFormat == time.RFC3339
	for _, jc := range jsonCandles {
		var t time.Time
		if useFastTime {
			if ft, ok := parseRFC3339Fast(jc.Time); ok {
				t = ft
			} else {
				var parseErr error
				t, parseErr = time.Parse(timeFormat, jc.Time)
				if parseErr != nil {
					return nil, fmt.Errorf("error parsing time %s: %w", jc.Time, parseErr)
				}
			}
		} else {
			var parseErr error
			t, parseErr = time.Parse(timeFormat, jc.Time)
			if parseErr != nil {
				return nil, fmt.Errorf("error parsing time %s: %w", jc.Time, parseErr)
			}
		}

		candle := NewCandle(TimePeriod{Start: t, End: t})
		candle.OpenPrice = decimal.New(jc.Open)
		candle.MaxPrice = decimal.New(jc.High)
		candle.MinPrice = decimal.New(jc.Low)
		candle.ClosePrice = decimal.New(jc.Close)
		candle.Volume = decimal.New(jc.Volume)

		// ts is not published yet; replicate AddCandleErr's ordering
		// rule and error text without taking its lock per candle.
		if n := len(ts.Candles); n > 0 {
			last := ts.Candles[n-1]
			if candle.Period.Since(last.Period) < 0 {
				return nil, fmt.Errorf("error adding JSON candle %q: %w", jc.Time,
					fmt.Errorf("candle period (%v) is not after last candle period (%v)", candle.Period, last.Period))
			}
		}
		ts.Candles = append(ts.Candles, candle)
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
