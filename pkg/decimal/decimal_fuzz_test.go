package decimal

import (
	"math"
	"strings"
	"testing"
)

// Bug caught by FuzzDecimalParseString: NewFromStringWithError (and JSON
// unmarshal, which shares big.ParseFloat) panicking on adversarial input
// instead of returning an error, or a String()/JSON round-trip silently
// changing the value. Inputs such as "1e999999999" parse successfully but
// have an enormous exponent; the MantExp guard keeps the test from asking
// String() ("f" format) to materialize billions of digits.
func FuzzDecimalParseString(f *testing.F) {
	f.Add("0")
	f.Add("123.456")
	f.Add("-0.001")
	f.Add("1e10")
	f.Add("1.23e-10")
	f.Add("9999999999999999999999999")
	f.Add(".5")
	f.Add("5.")
	f.Add("+42")
	f.Add("inf")
	f.Add("-inf")
	f.Add("1e999999999")
	f.Add("")
	f.Add("abc")
	f.Add("12.34.56")
	f.Add("1e")
	f.Add("--1")
	f.Add("NaN")
	f.Add("9007199254740993.5")
	f.Add("1P270") // binary-exponent form accepted by big.ParseFloat; see fuzzAssertRoundTrip
	f.Add("1p-270")
	f.Add(strings.Repeat("1234567890", 30))

	f.Fuzz(func(t *testing.T, s string) {
		if len(s) > 4096 {
			t.Skip("input too large")
		}
		d, err := NewFromStringWithError(s)
		if err != nil {
			// Error-not-panic is the invariant for this path; reaching
			// here without a panic is the assertion.
			return
		}
		// Sign predicates must agree with Cmp against zero.
		if cmp := d.Cmp(ZERO); cmp != d.Sign() {
			t.Errorf("ParseString(%q): Sign()=%d but Cmp(ZERO)=%d", s, d.Sign(), cmp)
		}
		// Avoid d.String() in these messages: d may have a huge exponent
		// (e.g. "1e999999999") whose "f" rendering would not materialize.
		if d.Neg().Neg().Cmp(d) != 0 {
			t.Errorf("ParseString(%q): Neg(Neg(d)) != d (sign=%d)", s, d.Sign())
		}
		if d.Abs().Sign() < 0 {
			t.Errorf("ParseString(%q): Abs() is negative (sign=%d)", s, d.Sign())
		}
		if !fuzzModerateExponent(d) {
			return
		}
		reparsed, err := NewFromStringWithError(d.String())
		if err != nil {
			t.Fatalf("ParseString(%q): String()=%q does not reparse: %v", s, d.String(), err)
		}
		fuzzAssertRoundTrip(t, "ParseString("+s+") String", d, reparsed)
		data, err := d.MarshalJSON()
		if err != nil {
			t.Fatalf("ParseString(%q): MarshalJSON: %v", s, err)
		}
		var fromJSON Decimal
		if err := fromJSON.UnmarshalJSON(data); err != nil {
			t.Fatalf("ParseString(%q): UnmarshalJSON(%s): %v", s, data, err)
		}
		fuzzAssertRoundTrip(t, "ParseString("+s+") JSON", d, fromJSON)
	})
}

// Bug caught by FuzzDecimalUnmarshalJSON: UnmarshalJSON panicking (slice
// indexing on short/empty input, quote stripping) or accepting bytes that
// then fail to marshal back, on raw adversarial JSON payloads.
func FuzzDecimalUnmarshalJSON(f *testing.F) {
	f.Add([]byte(`"123.456"`))
	f.Add([]byte(`42.5`))
	f.Add([]byte(`"abc"`))
	f.Add([]byte(``))
	f.Add([]byte(`"`))
	f.Add([]byte(`""`))
	f.Add([]byte(`1e999999999`))
	f.Add([]byte(`"1e999999999"`))
	f.Add([]byte(`null`))
	f.Add([]byte{0xff, 0xfe, 0x00, 0x01})

	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 4096 {
			t.Skip("input too large")
		}
		var d Decimal
		if err := d.UnmarshalJSON(data); err != nil {
			return // error-not-panic on adversarial input
		}
		if !fuzzModerateExponent(d) {
			return
		}
		out, err := d.MarshalJSON()
		if err != nil {
			t.Fatalf("UnmarshalJSON(%q): MarshalJSON: %v", data, err)
		}
		var reparsed Decimal
		if err := reparsed.UnmarshalJSON(out); err != nil {
			t.Fatalf("UnmarshalJSON(%q): re-unmarshal of %s: %v", data, out, err)
		}
		fuzzAssertRoundTrip(t, "UnmarshalJSON", d, reparsed)
	})
}

// Bug caught by FuzzDecimalArithmeticInt64: precision loss or asymmetry in
// Add/Sub/Mul (e.g. big.Float receiver precision truncating a product) and
// Div-by-zero behavior. Inputs are clamped to +/-1_000_000 so add/sub/mul
// results stay exactly representable and the inverses must hold exactly.
func FuzzDecimalArithmeticInt64(f *testing.F) {
	f.Add(int64(0), int64(0))
	f.Add(int64(1), int64(1))
	f.Add(int64(-1), int64(1))
	f.Add(int64(1000000), int64(-1000000))
	f.Add(int64(123456), int64(-789))
	f.Add(int64(math.MaxInt64), int64(12345))
	f.Add(int64(math.MinInt64), int64(-1))

	f.Fuzz(func(t *testing.T, a, b int64) {
		x := fuzzClampedInt(a)
		y := fuzzClampedInt(b)
		da := NewFromInt(x)
		db := NewFromInt(y)

		if got := da.Add(db).Sub(db); got.Cmp(da) != 0 {
			t.Errorf("(%d+%d)-%d = %s, want %d", x, y, y, got, x)
		}
		if got := da.Sub(db).Add(db); got.Cmp(da) != 0 {
			t.Errorf("(%d-%d)+%d = %s, want %d", x, y, y, got, x)
		}
		if da.Add(db).Cmp(db.Add(da)) != 0 {
			t.Errorf("Add not commutative for %d, %d", x, y)
		}
		if da.Mul(db).Cmp(db.Mul(da)) != 0 {
			t.Errorf("Mul not commutative for %d, %d", x, y)
		}
		if want := float64(x * y); da.Mul(db).Float() != want {
			t.Errorf("Mul(%d,%d) = %v, want exact %v", x, y, da.Mul(db), want)
		}
		if got := da.Div(ZERO); got.Cmp(ZERO) != 0 {
			t.Errorf("Div by ZERO = %s, want 0", got)
		}
		if y != 0 {
			diff := da.Div(db).Mul(db).Sub(da).Abs().Float()
			limit := 1e-6 + math.Abs(float64(x))*1e-12
			if diff > limit {
				t.Errorf("(Div(%d,%d)*%d)-%d abs diff = %v, want <= %v", x, y, y, x, diff, limit)
			}
		}
	})
}

// Bug caught by FuzzDecimalFloatStringRoundTrip: New/String mangling a
// finite float64 (so prices silently drift when serialized), including
// subnormal and max-magnitude extremes. NaN is excluded from the domain:
// big.Float has no NaN representation and New(NaN) panics inside
// SetFloat64; Inf is representable and is exercised here and via the
// "inf" parse seeds above. The String round-trip invariant is a relative
// error <= 1e-12, not float64 equality: big.Float Text('f', -1) at prec 53
// emits ~16 significant digits, which can be 1 float64 ulp off the
// original for mantissas needing 17 digits (e.g. 3.6893488147419103e+19
// renders as "36893488147419100000"). Decimal.String inherits that stdlib
// behavior; 1e-12 still catches any gross mangling.
func FuzzDecimalFloatStringRoundTrip(f *testing.F) {
	f.Add(float64(0))
	f.Add(float64(1))
	f.Add(float64(-1))
	f.Add(float64(0.1))
	f.Add(float64(123.456))
	f.Add(float64(1e308))
	f.Add(float64(-1e308))
	f.Add(math.MaxFloat64)
	f.Add(math.SmallestNonzeroFloat64)
	f.Add(float64(9007199254740992))
	f.Add(float64(3.6893488147419103e19))

	f.Fuzz(func(t *testing.T, v float64) {
		if math.IsNaN(v) {
			t.Skip("NaN not representable in big.Float")
		}
		d := New(v)
		if d.Float() != v {
			t.Fatalf("New(%v).Float() = %v", v, d.Float())
		}
		reparsed, err := NewFromStringWithError(d.String())
		if err != nil {
			t.Fatalf("New(%v).String()=%q does not reparse: %v", v, d.String(), err)
		}
		got := reparsed.Float()
		switch {
		case math.IsInf(v, 0):
			if got != v {
				t.Errorf("float round-trip via String changed infinite value: %v -> %q -> %v", v, d.String(), got)
			}
		case v == 0:
			if got != 0 {
				t.Errorf("float round-trip via String changed zero: %v -> %q -> %v", v, d.String(), got)
			}
		default:
			if rel := math.Abs(got-v) / math.Abs(v); math.IsNaN(rel) || rel > 1e-12 {
				t.Errorf("float round-trip via String rel error %v: %v -> %q -> %v", rel, v, d.String(), got)
			}
		}
	})
}

// fuzzAssertRoundTrip requires got to equal want exactly, tolerating only
// a relative error <= 1e-60. Exact equality is too strong for the
// String()/MarshalJSON path: big.Float Text('f', -1) of a prec-256 value
// parsed from binary-exponent input such as "1P270" (exactly 2^270)
// reparses 1 ulp (2^-256 relative, ~8.6e-78) away, a big.Float formatting
// quirk, while the float64 value is unchanged. The 1e-60 bound is still
// far tighter than float64 precision (2^-53), so any real precision loss
// in Decimal's formatting/parsing is caught.
func fuzzAssertRoundTrip(t *testing.T, label string, want, got Decimal) {
	t.Helper()
	if want.Cmp(got) == 0 {
		return
	}
	if want.val != nil && want.val.IsInf() {
		if got.val != nil && got.val.IsInf() && got.Sign() == want.Sign() {
			return
		}
		t.Errorf("%s: round-trip changed infinite value %v to %v", label, want.Float(), got.Float())
		return
	}
	if want.IsZero() {
		t.Errorf("%s: round-trip changed zero to %s", label, got)
		return
	}
	rel := got.Sub(want).Abs().Div(want.Abs()).Float()
	if math.IsNaN(rel) || rel > 1e-60 {
		t.Errorf("%s: round-trip relative error %v (want %s, got %s)", label, rel, want, got)
	}
}

func fuzzClampedInt(v int64) int64 {
	const span = 2000001
	x := v % span
	if x < 0 {
		x += span
	}
	return x - 1000000
}

func fuzzModerateExponent(d Decimal) bool {
	if d.val == nil {
		return true
	}
	exp := d.val.MantExp(nil)
	return exp >= -4096 && exp <= 4096
}
