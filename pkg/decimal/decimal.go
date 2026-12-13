package decimal

import (
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"
)

// Decimal represents a high-precision decimal number.
//
// Most values take a fast path: the value is stored inline as a float64 and
// arithmetic is allocation-free float64 arithmetic (with an exactness
// fallback for integer results beyond 2^53, where big.Float takes over).
// Values that need more than float64 precision -- inputs with more than 15
// significant decimal digits, or a decimal exponent outside [-15, 15] --
// keep the original math/big.Float representation at 256-bit precision, so
// high-precision parsing, rounding of large integers, and formatted output
// behave exactly as before.
type Decimal struct {
	// val is non-nil only for big-path values. When val is nil the value is
	// f (the zero Decimal is therefore exactly 0). For big-path values f
	// caches the float64 approximation of val.
	val *big.Float
	f   float64
}

var (
	// ZERO is a Decimal with value 0
	ZERO = Decimal{}
	// ONE is a Decimal with value 1
	ONE = Decimal{f: 1}
)

// maxExactInt is 2^53: integers with magnitude up to this are exact in float64.
const maxExactInt = 1 << 53

// New creates a new Decimal from a float64
func New(f float64) Decimal {
	if math.IsNaN(f) {
		panic("Float.SetFloat64(NaN)")
	}
	return Decimal{f: f}
}

// NewFromInt creates a new Decimal from an int64
func NewFromInt(i int64) Decimal {
	if i >= -maxExactInt && i <= maxExactInt {
		return Decimal{f: float64(i)}
	}
	return fromBig(new(big.Float).SetInt64(i))
}

// NewFromString creates a new Decimal from a string.
// It panics if string is not a valid number.
func NewFromString(s string) Decimal {
	d, err := parseDecimalString(s)
	if err != nil {
		panic(fmt.Sprintf("invalid decimal string: %s", s))
	}
	return d
}

// NewFromStringWithError creates a new Decimal from a string.
// Returns error if string is not a valid number.
func NewFromStringWithError(s string) (Decimal, error) {
	return parseDecimalString(s)
}

// NewFromBigFloat creates a new Decimal from a big.Float
func NewFromBigFloat(fl *big.Float) Decimal {
	if fl == nil {
		return Decimal{}
	}
	if fl.IsInf() {
		return Decimal{f: math.Inf(fl.Sign())}
	}
	fv, _ := fl.Float64()
	// Fast path only when the float64 represents the big.Float exactly.
	if !math.IsNaN(fv) && new(big.Float).SetFloat64(fv).Cmp(fl) == 0 {
		return Decimal{f: fv}
	}
	return fromBig(new(big.Float).Copy(fl))
}

func fromBig(fl *big.Float) Decimal {
	f, _ := fl.Float64()
	// Canonicalize to the float64 fast path when the value's shortest
	// decimal text is fast-eligible. Without this, a big-path value such
	// as the prec-256 parse of ".1p0" prints as "0.1" but reparses to
	// float64(0.1), which is a different binary value — breaking the
	// String()/JSON round-trip invariant (caught by FuzzDecimalParseString)
	// and making mathematically equal parses compare unequal. Values
	// whose shortest text needs >15 significant digits or an exponent
	// outside [-15, 15] keep full big.Float precision.
	if a := math.Abs(f); a == 0 || (a >= 1e-16 && a < 1e16) {
		s := fl.Text('f', -1)
		if pf, err := strconv.ParseFloat(s, 64); err == nil && fastStringEligible(s, pf) {
			return Decimal{f: pf}
		}
	}
	return Decimal{val: fl, f: f}
}

func fastDecimal(f float64) Decimal { return Decimal{f: f} }

// bigFloat returns a *big.Float for d: the stored value for big-path
// decimals, or a freshly allocated exact conversion for fast-path decimals.
func (d Decimal) bigFloat() *big.Float {
	if d.val != nil {
		return d.val
	}
	return new(big.Float).SetPrec(256).SetFloat64(d.f)
}

// bigResult wraps a big.Float result computed at high precision.
func bigResult(fl *big.Float) Decimal { return fromBig(fl) }

// integralOverflow reports whether float64 arithmetic on integral operands
// a, b producing r may have lost integer precision (or overflowed), in
// which case the operation is redone with big.Float at 256-bit precision.
func integralOverflow(a, b, r float64) bool {
	if math.IsInf(r, 0) {
		return !math.IsInf(a, 0) && !math.IsInf(b, 0)
	}
	if math.Abs(r) < maxExactInt {
		return false
	}
	return a == math.Trunc(a) && b == math.Trunc(b)
}

// Add returns d + d2
func (d Decimal) Add(d2 Decimal) Decimal {
	if d.val == nil && d2.val == nil {
		r := d.f + d2.f
		if !(r > -maxExactInt && r < maxExactInt) && integralOverflow(d.f, d2.f, r) {
			return bigResult(new(big.Float).SetPrec(256).Add(d.bigFloat(), d2.bigFloat()))
		}
		return fastDecimal(r)
	}
	return bigResult(new(big.Float).Add(d.bigFloat(), d2.bigFloat()))
}

// Sub returns d - d2
func (d Decimal) Sub(d2 Decimal) Decimal {
	if d.val == nil && d2.val == nil {
		r := d.f - d2.f
		if !(r > -maxExactInt && r < maxExactInt) && integralOverflow(d.f, d2.f, r) {
			return bigResult(new(big.Float).SetPrec(256).Sub(d.bigFloat(), d2.bigFloat()))
		}
		return fastDecimal(r)
	}
	return bigResult(new(big.Float).Sub(d.bigFloat(), d2.bigFloat()))
}

// Mul returns d * d2
func (d Decimal) Mul(d2 Decimal) Decimal {
	if d.val == nil && d2.val == nil {
		r := d.f * d2.f
		if !(r > -maxExactInt && r < maxExactInt) && integralOverflow(d.f, d2.f, r) {
			return bigResult(new(big.Float).SetPrec(256).Mul(d.bigFloat(), d2.bigFloat()))
		}
		return fastDecimal(r)
	}
	return bigResult(new(big.Float).Mul(d.bigFloat(), d2.bigFloat()))
}

// Div returns d / d2
func (d Decimal) Div(d2 Decimal) Decimal {
	if d.val == nil && d2.val == nil {
		if d2.f == 0 {
			return ZERO
		}
		r := d.f / d2.f
		if math.IsNaN(r) {
			// Only ±Inf/±Inf reaches here (0/0 returns ZERO above).
			// big.Float.Quo panics on it; a NaN Decimal would silently
			// corrupt Cmp/Sign/EQ, so preserve the panic instead.
			panic("division of zero by zero or infinity by infinity")
		}
		if math.IsInf(r, 0) && !math.IsInf(d.f, 0) && !math.IsInf(d2.f, 0) {
			return bigResult(new(big.Float).SetPrec(256).Quo(d.bigFloat(), d2.bigFloat()))
		}
		return fastDecimal(r)
	}
	if d2.Zero() {
		return ZERO
	}
	return bigResult(new(big.Float).Quo(d.bigFloat(), d2.bigFloat()))
}

// GT returns true if d > d2
func (d Decimal) GT(d2 Decimal) bool {
	if d.val == nil && d2.val == nil {
		return d.f > d2.f
	}
	return d.Cmp(d2) > 0
}

// GTE returns true if d >= d2
func (d Decimal) GTE(d2 Decimal) bool {
	if d.val == nil && d2.val == nil {
		return d.f >= d2.f
	}
	return d.Cmp(d2) >= 0
}

// LT returns true if d < d2
func (d Decimal) LT(d2 Decimal) bool {
	if d.val == nil && d2.val == nil {
		return d.f < d2.f
	}
	return d.Cmp(d2) < 0
}

// LTE returns true if d <= d2
func (d Decimal) LTE(d2 Decimal) bool {
	if d.val == nil && d2.val == nil {
		return d.f <= d2.f
	}
	return d.Cmp(d2) <= 0
}

// EQ returns true if d == d2
func (d Decimal) EQ(d2 Decimal) bool {
	if d.val == nil && d2.val == nil {
		return d.f == d2.f
	}
	return d.Cmp(d2) == 0
}

// Zero returns true if d == 0
func (d Decimal) Zero() bool {
	return d.Sign() == 0
}

// Float returns float64 representation of d
func (d Decimal) Float() float64 {
	return d.f
}

// String returns string representation of d
func (d Decimal) String() string {
	if d.val != nil {
		return d.val.Text('f', -1)
	}
	return strconv.FormatFloat(d.f, 'f', -1, 64)
}

// FormattedString returns string representation of d with fixed precision
func (d Decimal) FormattedString(precision int) string {
	if d.val != nil {
		return d.val.Text('f', precision)
	}
	return strconv.FormatFloat(d.f, 'f', precision, 64)
}

// Abs returns absolute value of d
func (d Decimal) Abs() Decimal {
	if d.val == nil {
		return fastDecimal(math.Abs(d.f))
	}
	return bigResult(new(big.Float).Abs(d.val))
}

// Neg returns -d
func (d Decimal) Neg() Decimal {
	if d.val == nil {
		if d.f == 0 {
			return ZERO
		}
		return fastDecimal(-d.f)
	}
	return bigResult(new(big.Float).Neg(d.val))
}

// Max returns larger of d and d2
func (d Decimal) Max(d2 Decimal) Decimal {
	if d.GT(d2) {
		return d
	}
	return d2
}

// Min returns smaller of d and d2
func (d Decimal) Min(d2 Decimal) Decimal {
	if d.LT(d2) {
		return d
	}
	return d2
}

// Sqrt returns square root of d
func (d Decimal) Sqrt() Decimal {
	if d.IsNegative() {
		return ZERO
	}
	if d.val == nil {
		return fastDecimal(math.Sqrt(d.f))
	}
	return bigResult(new(big.Float).Sqrt(d.val))
}

// Pow returns d^y where y is an integer
func (d Decimal) Pow(y int) Decimal {
	if y == 0 {
		return ONE
	}

	exponent := y
	neg := exponent < 0
	if neg {
		exponent = -(exponent + 1)
	}

	result := ONE
	base := d
	for exponent > 0 {
		if exponent%2 == 1 {
			result = result.Mul(base)
		}
		base = base.Mul(base)
		exponent /= 2
	}

	if neg {
		result = result.Mul(d)
		return ONE.Div(result)
	}
	return result
}

// PowFloat returns d^y where y is a float64 using math.Pow
func (d Decimal) PowFloat(y float64) Decimal {
	f := math.Pow(d.Float(), y)
	return New(f)
}

// Cmp compares d and d2 and returns:
//
//	-1 if d <  d2
//	 0 if d == d2
//	+1 if d >  d2
func (d Decimal) Cmp(d2 Decimal) int {
	if d.val == nil && d2.val == nil {
		switch {
		case d.f < d2.f:
			return -1
		case d.f > d2.f:
			return 1
		default:
			return 0
		}
	}
	return d.bigFloat().Cmp(d2.bigFloat())
}

// Sign returns -1 if d < 0, 0 if d == 0, +1 if d > 0
func (d Decimal) Sign() int {
	if d.val != nil {
		return d.val.Sign()
	}
	switch {
	case d.f > 0:
		return 1
	case d.f < 0:
		return -1
	default:
		return 0
	}
}

// IsZero returns true if d == 0
func (d Decimal) IsZero() bool {
	return d.Sign() == 0
}

// IsNegative returns true if d < 0
func (d Decimal) IsNegative() bool {
	return d.Sign() < 0
}

// IsPositive returns true if d > 0
func (d Decimal) IsPositive() bool {
	return d.Sign() > 0
}

// isInf reports whether d is ±Inf in its actual representation. The cached
// float64 of a huge finite big-path value (e.g. 1e999) is +Inf, but the
// value itself is finite, so the representation must be consulted.
func (d Decimal) isInf() bool {
	if d.val != nil {
		return d.val.IsInf()
	}
	return math.IsInf(d.f, 0)
}

// Round returns d rounded to the nearest integer, with ties rounding away from zero
func (d Decimal) Round() Decimal {
	if d.isInf() {
		return d
	}
	if d.val == nil {
		r := math.Round(d.f)
		if r == 0 {
			return ZERO // avoid -0 (big.Int results are always +0)
		}
		return fastDecimal(r)
	}
	if d.IsZero() {
		return d
	}

	integer := new(big.Int)
	d.val.Int(integer)
	fraction := new(big.Float).SetPrec(d.val.Prec()).Sub(d.val, new(big.Float).SetPrec(d.val.Prec()).SetInt(integer))
	if new(big.Float).Abs(fraction).Cmp(new(big.Float).SetPrec(d.val.Prec()).SetFloat64(0.5)) >= 0 {
		if d.IsPositive() {
			integer.Add(integer, big.NewInt(1))
		} else {
			integer.Sub(integer, big.NewInt(1))
		}
	}

	return bigResult(new(big.Float).SetPrec(d.val.Prec()).SetInt(integer))
}

// Floor returns the greatest integer value less than or equal to d
func (d Decimal) Floor() Decimal {
	if d.isInf() {
		return d
	}
	if d.val == nil {
		r := math.Floor(d.f)
		if r == 0 {
			return ZERO // avoid -0 (big.Int results are always +0)
		}
		return fastDecimal(r)
	}
	z := new(big.Int)
	d.val.Int(z)
	result := new(big.Float).SetInt(z)

	if d.val.Cmp(result) < 0 {
		result.Sub(result, new(big.Float).SetInt64(1))
	}
	return bigResult(result)
}

// Ceil returns the least integer value greater than or equal to d
func (d Decimal) Ceil() Decimal {
	if d.isInf() {
		return d
	}
	if d.val == nil {
		r := math.Ceil(d.f)
		if r == 0 {
			return ZERO // avoid -0 (big.Int results are always +0)
		}
		return fastDecimal(r)
	}
	z := new(big.Int)
	d.val.Int(z)
	result := new(big.Float).SetInt(z)

	if d.val.Cmp(result) > 0 {
		result.Add(result, new(big.Float).SetInt64(1))
	}
	return bigResult(result)
}

// Truncate returns the integer part of d, dropping any fractional part
func (d Decimal) Truncate() Decimal {
	if d.isInf() {
		return d
	}
	if d.val == nil {
		r := math.Trunc(d.f)
		if r == 0 {
			return ZERO // avoid -0 (big.Int results are always +0)
		}
		return fastDecimal(r)
	}
	z := new(big.Int)
	d.val.Int(z)
	return bigResult(new(big.Float).SetInt(z))
}

// Frac returns the fractional part of d
func (d Decimal) Frac() Decimal {
	if d.isInf() {
		return d
	}
	if d.val == nil {
		return fastDecimal(d.f - math.Trunc(d.f))
	}
	z := new(big.Int)
	d.val.Int(z)
	result := new(big.Float).SetInt(z)
	return bigResult(new(big.Float).Sub(d.val, result))
}

// MarshalJSON implements json.Marshaler by serializing the decimal as a string.
func (d Decimal) MarshalJSON() ([]byte, error) {
	if d.val != nil {
		return []byte(`"` + d.val.Text('f', -1) + `"`), nil
	}
	buf := make([]byte, 0, 24)
	buf = append(buf, '"')
	buf = strconv.AppendFloat(buf, d.f, 'f', -1, 64)
	buf = append(buf, '"')
	return buf, nil
}

// UnmarshalJSON implements json.Unmarshaler by parsing a string or number.
func (d *Decimal) UnmarshalJSON(data []byte) error {
	str := string(data)
	if len(str) >= 2 && str[0] == '"' && str[len(str)-1] == '"' {
		str = str[1 : len(str)-1]
	}
	parsed, err := parseDecimalString(str)
	if err != nil {
		return err
	}
	*d = parsed
	return nil
}

// parseDecimalString parses s, using the float64 fast path when the string
// denotes a value float64 can faithfully round-trip (at most 15 significant
// decimal digits and a decimal exponent in [-15, 15], or an infinity), and
// the original 256-bit big.Float parse otherwise.
func parseDecimalString(s string) (Decimal, error) {
	if f, err := strconv.ParseFloat(s, 64); err == nil && fastStringEligible(s, f) {
		return fastDecimal(f), nil
	}
	val, _, err := big.ParseFloat(s, 10, 256, big.ToNearestEven)
	if err != nil {
		return Decimal{}, err
	}
	return fromBig(val), nil
}

// fastStringEligible reports whether the float64 f parsed from s may be used
// instead of the 256-bit parse while preserving observable behavior
// (round-tripping through String/FormattedString and comparisons).
func fastStringEligible(s string, f float64) bool {
	if math.IsNaN(f) {
		return false
	}
	if math.IsInf(f, 0) {
		switch strings.ToLower(s) {
		case "inf", "+inf", "-inf":
			return true
		}
		return false
	}
	// big.ParseFloat rejects underscores and hex notation that
	// strconv.ParseFloat accepts; keep those on the big path so that
	// error behavior is unchanged. decimalShape rejects them (any
	// non-digit other than '.', 'e'/'E', or a leading sign), as does its
	// exponent parse for trailing garbage.
	sigDigits, exp10, ok := decimalShape(s)
	if !ok {
		return false
	}
	if sigDigits == 0 {
		return true // zero
	}
	return sigDigits <= 15 && exp10 >= -15 && exp10 <= 15
}

// decimalShape extracts the significant-digit count and the decimal exponent
// (floor(log10(|value|))) from a decimal string. ok is false for strings
// that do not have plain decimal shape.
func decimalShape(s string) (sigDigits int, exp10 int, ok bool) {
	i := 0
	if i < len(s) && (s[i] == '+' || s[i] == '-') {
		i++
	}
	firstSigPos := -1 // position within the digit sequence (dot excluded)
	pos := 0
	lastSigPos := -1
	digitsBefore := 0 // digits before '.' (or before 'e' when there is no dot)
	seenDot := false
	expIndex := -1
mantissa:
	for ; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '.':
			seenDot = true
		case c == 'e' || c == 'E':
			expIndex = i
			break mantissa
		case c >= '0' && c <= '9':
			if !seenDot {
				digitsBefore++
			}
			if c != '0' {
				if firstSigPos < 0 {
					firstSigPos = pos
				}
				lastSigPos = pos
			}
			pos++
		default:
			return 0, 0, false
		}
	}
	exp := 0
	if expIndex >= 0 {
		v, err := strconv.Atoi(s[expIndex+1:])
		if err != nil {
			return 0, 0, false
		}
		exp = v
	}
	if firstSigPos < 0 {
		return 0, 0, true
	}
	sigDigits = lastSigPos - firstSigPos + 1
	exp10 = exp + digitsBefore - firstSigPos - 1
	return sigDigits, exp10, true
}
