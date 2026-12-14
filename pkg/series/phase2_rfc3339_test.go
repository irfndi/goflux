package series

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func assertSameInstant(t *testing.T, s string, got, want time.Time) {
	t.Helper()
	if !got.Equal(want) {
		t.Errorf("%q: instant mismatch got %v want %v", s, got, want)
		return
	}
	if got.Nanosecond() != want.Nanosecond() {
		t.Errorf("%q: nanosecond mismatch got %d want %d", s, got.Nanosecond(), want.Nanosecond())
	}
	gName, gOff := got.Zone()
	wName, wOff := want.Zone()
	if gName != wName || gOff != wOff {
		t.Errorf("%q: zone mismatch got (%q,%d) want (%q,%d)", s, gName, gOff, wName, wOff)
	}
	if got.Location().String() != want.Location().String() {
		t.Errorf("%q: location mismatch got %q want %q", s, got.Location().String(), want.Location().String())
	}
	const layout = "2006-01-02T15:04:05.999999999Z07:00"
	if got.Format(layout) != want.Format(layout) {
		t.Errorf("%q: formatted mismatch got %s want %s", s, got.Format(layout), want.Format(layout))
	}
}

// parseViaLoaderPath mirrors the loader: fast path first, time.Parse fallback.
func parseViaLoaderPath(s string) (time.Time, error) {
	if ft, ok := parseRFC3339Fast(s); ok {
		return ft, nil
	}
	return time.Parse(time.RFC3339, s)
}

func rfc3339Corpus() []string {
	corpus := []string{
		"2023-01-01T00:00:00Z",
		"2023-01-01T00:00:00+00:00",
		"2023-01-01T00:00:00-00:00",
		"2023-01-01T00:00:00+07:00",
		"2023-01-01T00:00:00-05:30",
		"2023-01-01T00:00:00+05:45",
		"2023-01-01T00:00:00+14:00",
		"2023-01-01T23:59:59-12:00",
		"2023-01-01T00:00:00+23:59",
		"2023-01-01T00:00:00-23:59",
		"2024-02-29T12:34:56.123456789Z",
		"2000-02-29T00:00:00Z",
		"1900-02-28T00:00:00Z",
		"0000-02-29T00:00:00Z",
		"0000-01-01T00:00:00Z",
		"9999-12-31T23:59:59Z",
		"9999-12-31T23:59:59-23:59",
		"0001-01-01T00:00:00+23:59",
		"2023-04-30T23:59:59Z",
		"2023-01-31T00:00:00Z",
		"2023-06-15T12:34:56.1Z",
		"2023-06-15T12:34:56.12Z",
		"2023-06-15T12:34:56.123Z",
		"2023-06-15T12:34:56.1234Z",
		"2023-06-15T12:34:56.12345Z",
		"2023-06-15T12:34:56.123456Z",
		"2023-06-15T12:34:56.1234567Z",
		"2023-06-15T12:34:56.12345678Z",
		"2023-06-15T12:34:56.123456789Z",
		"2023-06-15T12:34:56.1234567890Z",
		"2023-06-15T12:34:56.123456789012345Z",
		"2023-06-15T12:34:56.9999999999Z",
		"2023-06-15T12:34:56.000000001Z",
		"2023-06-15T12:34:56.000Z",
		"2023-06-15T12:34:56,123Z",
		"2023-06-15T12:34:56,1234567895+05:30",
		"2023-06-15T12:34:56.5-05:30",
		// Accepted by time.Parse only via its generic fallback
		// (loader must delegate and still accept these).
		"2023-01-01T00:00:00+24:00",
		"2023-01-01T00:00:00-24:00",
		"2023-01-01T00:00:00+00:60",
		"2023-01-01T0:00:00Z",
	}
	return corpus
}

func rfc3339InvalidCorpus() []string {
	return []string{
		"",
		"2023",
		"2023-01-01",
		"2023-01-01T00:00:00",
		"2023-01-01t00:00:00Z",
		"2023-01-01T00:00:00z",
		"2023-01-01 00:00:00Z",
		"2023/01/01T00:00:00Z",
		"2023-01-01T00-00-00Z",
		"2023-13-01T00:00:00Z",
		"2023-00-01T00:00:00Z",
		"2023-01-00T00:00:00Z",
		"2023-01-32T00:00:00Z",
		"2023-02-29T00:00:00Z",
		"1900-02-29T00:00:00Z",
		"2100-02-29T00:00:00Z",
		"2023-04-31T00:00:00Z",
		"2023-06-31T00:00:00Z",
		"2023-01-01T24:00:00Z",
		"2023-01-01T23:60:00Z",
		"2023-01-01T23:59:60Z",
		"2023-01-01T23:59:99Z",
		"2023-01-01T00:00:00+0700",
		"2023-01-01T00:00:00+07",
		"2023-01-01T00:00:00+7:00",
		"2023-01-01T00:00:00+07:0",
		"2023-01-01T00:00:00+07:00:30",
		"2023-01-01T00:00:00.123456789+07:00:30",
		"2023-01-01T00:00:00.Z",
		"2023-01-01T00:00:00.+07:00",
		"2023-01-01T00:00:00.12aZ",
		"2023-01-01T00:00:00Z ",
		" 2023-01-01T00:00:00Z",
		"2023-01-01T00:00:00ZZ",
		"2023-01-01T00:00:00UTC",
		"2023-1-01T00:00:00Z",
		"2023-01-1T00:00:00Z",
		"23-01-01T00:00:00Z",
		"02023-01-01T00:00:00Z",
		"abcd-01-01T00:00:00Z",
		"2023-0a-01T00:00:00Z",
		"2023-01-01T00:00:0aZ",
		"2023-01-01T00:00:00+0a:00",
		"99999-01-01T00:00:00Z",
		"-202-01-01T00:00:00Z",
	}
}

// rfc3339VersionDependentOffsets are accepted by time.Parse's generic
// fallback on Go <= 1.22 (no zone-offset range validation) and rejected
// since Go 1.23 (hr > 24 / mm > 60 are range errors). The fast parser
// delegates all of them (hr > 23 or mm > 59), so loader behavior matches
// the running stdlib on every version; assert agreement, not validity.
func rfc3339VersionDependentOffsets() []string {
	return []string{
		"2023-01-01T00:00:00+24:61",
		"2023-01-01T00:00:00+25:00",
		"2023-01-01T00:00:00+99:00",
		"2023-01-01T00:00:00+99:99",
		"2023-01-01T00:00:00+00:61",
		"2023-01-01T00:00:00-24:61",
		"2023-01-01T00:00:00-99:00",
	}
}

func TestParseRFC3339FastEquivalenceCurated(t *testing.T) {
	for _, s := range rfc3339Corpus() {
		want, wantErr := time.Parse(time.RFC3339, s)
		if wantErr != nil {
			t.Fatalf("corpus entry %q should be valid, got %v", s, wantErr)
		}
		got, err := parseViaLoaderPath(s)
		if err != nil {
			t.Errorf("%q: loader path error %v, want %v", s, err, want)
			continue
		}
		assertSameInstant(t, s, got, want)
	}
	for _, s := range rfc3339InvalidCorpus() {
		if _, err := time.Parse(time.RFC3339, s); err == nil {
			t.Fatalf("invalid corpus entry %q is actually valid", s)
		}
		if ft, ok := parseRFC3339Fast(s); ok {
			t.Errorf("%q: fast path accepted invalid input as %v", s, ft)
		}
		if _, err := parseViaLoaderPath(s); err == nil {
			t.Errorf("%q: loader path accepted invalid input", s)
		}
	}
	for _, s := range rfc3339VersionDependentOffsets() {
		if ft, ok := parseRFC3339Fast(s); ok {
			t.Errorf("%q: fast path handled out-of-range offset as %v; expected delegation", s, ft)
		}
		want, wantErr := time.Parse(time.RFC3339, s)
		got, gotErr := parseViaLoaderPath(s)
		if (wantErr == nil) != (gotErr == nil) {
			t.Errorf("%q: version-dependent offset validity mismatch stdlibErr=%v loaderErr=%v", s, wantErr, gotErr)
			continue
		}
		if wantErr == nil {
			assertSameInstant(t, s, got, want)
		}
	}
}

func TestParseRFC3339FastHandledSubset(t *testing.T) {
	// Canonical forms must take the fast path (otherwise the loader
	// optimization would not deliver).
	handled := []string{
		"2023-01-01T00:00:00Z",
		"2023-01-01T00:00:00+00:00",
		"2023-06-15T12:34:56.123456789-05:30",
		"2023-06-15T12:34:56,5Z",
		"2024-02-29T23:59:59+23:59",
		"0000-02-29T00:00:00Z",
	}
	for _, s := range handled {
		if _, ok := parseRFC3339Fast(s); ok {
			continue
		}
		// Delegation is correct iff the suffix offset matches the local
		// offset at this instant (the local-match case always delegates).
		want, err := time.Parse(time.RFC3339, s)
		if err != nil {
			t.Fatalf("handled candidate %q does not parse: %v", s, err)
		}
		_, wantOff := want.Zone()
		_, localOff := want.In(time.Local).Zone()
		if wantOff != localOff {
			t.Errorf("%q: expected fast path to handle (offset %d != local %d)", s, wantOff, localOff)
		}
	}
	// Generic-only forms must delegate rather than be mishandled.
	delegated := []string{
		"2023-01-01T00:00:00+24:00",
		"2023-01-01T00:00:00+00:60",
		"2023-01-01T0:00:00Z",
	}
	for _, s := range delegated {
		if _, ok := parseRFC3339Fast(s); ok {
			t.Errorf("%q: expected fast path to delegate to time.Parse", s)
		}
	}
}

func TestParseRFC3339FastEquivalenceGenerated(t *testing.T) {
	offsets := []string{
		"Z", "+00:00", "-00:00", "+07:00", "-05:30", "+05:45", "+14:00",
		"-12:00", "+23:59", "-23:59", "+01:00", "-01:00", "+09:30", "-03:30",
		"+24:00", "+00:60",
	}
	fractions := []string{
		"", ".1", ".12", ".123", ".1234", ".12345", ".123456",
		".1234567", ".12345678", ".123456789", ".1234567899",
		".000000001", ".9999999999", ",25", ",123456789012",
	}
	daysIn := [12]int{31, 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31}
	seed := uint64(0xC0FFEE)
	next := func(n int) int {
		seed = seed*6364136223846793005 + 1442695040888963407
		return int((seed >> 33) % uint64(n))
	}
	years := []int{0, 1, 4, 100, 400, 1900, 2000, 2023, 2024, 2100, 9999}
	for i := 0; i < 4000; i++ {
		year := years[next(len(years))]
		month := 1 + next(12)
		limit := daysIn[month-1]
		if month == 2 && year%4 == 0 && (year%100 != 0 || year%400 == 0) {
			limit = 29
		}
		day := 1 + next(limit)
		s := fmt.Sprintf("%04d-%02d-%02dT%02d:%02d:%02d%s%s",
			year, month, day, next(24), next(60), next(60),
			fractions[next(len(fractions))], offsets[next(len(offsets))])
		want, err := time.Parse(time.RFC3339, s)
		if err != nil {
			t.Fatalf("generated %q should be valid: %v", s, err)
		}
		got, err := parseViaLoaderPath(s)
		if err != nil {
			t.Errorf("%q: loader path error %v", s, err)
			continue
		}
		assertSameInstant(t, s, got, want)
	}
}

func TestParseRFC3339FastInvalidMutations(t *testing.T) {
	valid := []string{
		"2023-01-01T00:00:00Z",
		"2024-02-29T12:34:56.123456789+07:00",
		"2023-06-15T12:34:56.5-05:30",
	}
	replacements := []byte{' ', 'a', '/', ':', '-', '+', '.', ',', 'Z', '9', '0'}
	for _, base := range valid {
		for i := 0; i < len(base); i++ {
			for _, r := range replacements {
				if base[i] == r {
					continue
				}
				mut := []byte(base)
				mut[i] = r
				s := string(mut)
				want, wantErr := time.Parse(time.RFC3339, s)
				got, gotErr := parseViaLoaderPath(s)
				if (wantErr == nil) != (gotErr == nil) {
					t.Errorf("mutation %q (of %q): validity mismatch parseErr=%v loaderErr=%v", s, base, wantErr, gotErr)
					continue
				}
				if wantErr == nil {
					assertSameInstant(t, s, got, want)
				}
			}
		}
		// Truncations and extensions must agree on validity too.
		for i := 0; i < len(base); i++ {
			s := base[:i]
			want, wantErr := time.Parse(time.RFC3339, s)
			got, gotErr := parseViaLoaderPath(s)
			if (wantErr == nil) != (gotErr == nil) {
				t.Errorf("truncation %q: validity mismatch parseErr=%v loaderErr=%v", s, wantErr, gotErr)
				continue
			}
			if wantErr == nil {
				assertSameInstant(t, s, got, want)
			}
		}
		for _, extra := range []string{"Z", "0", " ", ":00", ".5"} {
			s := base + extra
			want, wantErr := time.Parse(time.RFC3339, s)
			got, gotErr := parseViaLoaderPath(s)
			if (wantErr == nil) != (gotErr == nil) {
				t.Errorf("extension %q: validity mismatch parseErr=%v loaderErr=%v", s, wantErr, gotErr)
				continue
			}
			if wantErr == nil {
				assertSameInstant(t, s, got, want)
			}
		}
	}
}

func TestParseRFC3339FastYearSweep(t *testing.T) {
	// Exhaustive year range for the days-from-civil conversion used
	// by the fast path, including leap-day boundaries.
	for year := 0; year <= 9999; year++ {
		dates := [][2]int{{1, 1}, {2, 28}, {3, 1}, {12, 31}}
		if year%4 == 0 && (year%100 != 0 || year%400 == 0) {
			dates = append(dates, [2]int{2, 29})
		}
		for _, md := range dates {
			for _, suffix := range []string{"Z", "+07:00", "-23:59"} {
				s := fmt.Sprintf("%04d-%02d-%02dT23:59:59%s", year, md[0], md[1], suffix)
				want, err := time.Parse(time.RFC3339, s)
				if err != nil {
					t.Fatalf("sweep %q should be valid: %v", s, err)
				}
				got, ok := parseRFC3339Fast(s)
				if !ok {
					// Offsets matching time.Local at the instant
					// delegate to time.Parse (stdlib local-match
					// behavior differs across Go versions); the
					// loader path must still produce the stdlib result.
					viaLoader, err := parseViaLoaderPath(s)
					if err != nil {
						t.Fatalf("sweep %q: fast path rejected and loader path errored: %v", s, err)
					}
					assertSameInstant(t, s, viaLoader, want)
					continue
				}
				assertSameInstant(t, s, got, want)
			}
		}
	}
}

func TestParseRFC3339FastLocalZoneMatch(t *testing.T) {
	// When the numeric offset equals time.Local's offset at the
	// instant, stdlib local-match behavior differs across Go versions
	// (unnamed fixed zone pre-1.23, time.Local from 1.23). The fast
	// path delegates that case to time.Parse; the loader path must
	// reproduce whatever the running stdlib returns.
	base := time.Date(2023, 6, 15, 12, 34, 56, 0, time.Local)
	_, off := base.Zone()
	if off%60 != 0 {
		t.Skipf("local offset %d has a seconds component, cannot express as hh:mm", off)
	}
	sign := "+"
	v := off
	if v < 0 {
		sign = "-"
		v = -v
	}
	suffix := fmt.Sprintf("%s%02d:%02d", sign, v/3600, (v%3600)/60)
	s := "2023-06-15T12:34:56" + suffix
	want, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t.Fatalf("parse %q: %v", s, err)
	}
	if _, ok := parseRFC3339Fast(s); ok {
		t.Fatalf("fast path handled local-match %q; expected delegation to time.Parse", s)
	}
	got, err := parseViaLoaderPath(s)
	if err != nil {
		t.Fatalf("loader path %q: %v", s, err)
	}
	assertSameInstant(t, s, got, want)
	if want.Location() == time.Local && got.Location() != time.Local {
		t.Errorf("%q: expected Local location like time.Parse, got %q", s, got.Location())
	}
}

func TestLoadCSVFastPathTimesAndErrors(t *testing.T) {
	config := NewCSVConfig()
	// Absolute instants increase even though wall clocks/offsets differ.
	times := []string{
		"2023-01-01T00:00:00Z",
		"2023-01-01T08:01:00.1234567895+07:00",
		"2023-01-01T00:02:00,5-05:30",
		"2023-01-02T10:03:00+24:00",
	}
	var b strings.Builder
	b.WriteString("time,open,high,low,close,volume\n")
	for _, ts := range times {
		field := ts
		if strings.Contains(field, ",") {
			field = fmt.Sprintf("%q", field)
		}
		fmt.Fprintf(&b, "%s,100,105,95,102,1000\n", field)
	}
	ts, err := LoadCSV(strings.NewReader(b.String()), config)
	if err != nil {
		t.Fatalf("LoadCSV: %v", err)
	}
	if ts.Length() != len(times) {
		t.Fatalf("length got %d want %d", ts.Length(), len(times))
	}
	for i, s := range times {
		want, err := time.Parse(time.RFC3339, s)
		if err != nil {
			t.Fatalf("parse %q: %v", s, err)
		}
		assertSameInstant(t, s, ts.Candles[i].Period.Start, want)
	}

	// Invalid timestamps: error text must embed the exact
	// time.Parse error, just like the pre-fast-path loader.
	for _, bad := range rfc3339InvalidCorpus() {
		data := "time,open,high,low,close,volume\n" + bad + ",100,105,95,102,1000\n"
		_, err := LoadCSV(strings.NewReader(data), config)
		if err == nil {
			t.Errorf("timestamp %q: expected error", bad)
			continue
		}
		_, parseErr := time.Parse(time.RFC3339, bad)
		wantText := fmt.Sprintf("error parsing time on row 2: %v", parseErr)
		if err.Error() != wantText {
			t.Errorf("timestamp %q: error got %q want %q", bad, err.Error(), wantText)
		}
	}
}

func TestLoadCSVFastPathOutOfOrder(t *testing.T) {
	config := NewCSVConfig()
	data := "time,open,high,low,close\n" +
		"2023-01-01T00:01:00Z,100,105,95,102\n" +
		"2023-01-01T00:00:00Z,100,105,95,102\n"
	_, err := LoadCSV(strings.NewReader(data), config)
	if err == nil {
		t.Fatal("expected out-of-order error")
	}
	if !strings.Contains(err.Error(), "error adding CSV row 3:") || !strings.Contains(err.Error(), "is not after last candle period") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestLoadCSVConcurrentOffsetTimes(t *testing.T) {
	// Exercises the shared fixed-zone cache concurrently (run with
	// -race): every goroutine must observe identical instants.
	config := NewCSVConfig()
	data := "time,open,high,low,close,volume\n" +
		"2023-01-01T08:00:00+08:00,100,105,95,102,1000\n" +
		"2023-01-01T02:01:00+01:00,102,107,101,105,1100\n" +
		"2023-01-01T00:02:00Z,105,110,104,108,1200\n"
	want := []time.Time{
		time.Date(2023, 1, 1, 0, 0, 0, 0, time.UTC),
		time.Date(2023, 1, 1, 1, 1, 0, 0, time.UTC),
		time.Date(2023, 1, 1, 0, 2, 0, 0, time.UTC),
	}
	// want[1] wall clock is 02:01+01:00 = 01:01Z; keep instants ordered.
	want[2] = time.Date(2023, 1, 1, 2, 2, 0, 0, time.UTC)
	data = strings.Replace(data, "2023-01-01T00:02:00Z", "2023-01-01T02:02:00Z", 1)
	errCh := make(chan error, 8)
	for g := 0; g < 8; g++ {
		go func() {
			for i := 0; i < 50; i++ {
				ts, err := LoadCSV(strings.NewReader(data), config)
				if err != nil {
					errCh <- err
					return
				}
				for j, w := range want {
					if !ts.Candles[j].Period.Start.Equal(w) {
						errCh <- fmt.Errorf("candle %d got %v want %v", j, ts.Candles[j].Period.Start, w)
						return
					}
				}
			}
			errCh <- nil
		}()
	}
	for g := 0; g < 8; g++ {
		if err := <-errCh; err != nil {
			t.Fatal(err)
		}
	}
}

func TestLoadCSVNonRFC3339FormatUnchanged(t *testing.T) {
	config := NewCSVConfig()
	config.TimeFormat = "2006-01-02 15:04:05"
	data := "time,open,high,low,close\n" +
		"2023-01-01 00:00:00,100,105,95,102\n" +
		"2023-01-01 00:01:00,100,105,95,102\n"
	ts, err := LoadCSV(strings.NewReader(data), config)
	if err != nil {
		t.Fatalf("LoadCSV: %v", err)
	}
	want, _ := time.Parse("2006-01-02 15:04:05", "2023-01-01 00:00:00")
	if !ts.Candles[0].Period.Start.Equal(want) {
		t.Fatalf("got %v want %v", ts.Candles[0].Period.Start, want)
	}
}
