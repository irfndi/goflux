package decimal

import (
	"encoding/json"
	"math"
	"math/big"
	"math/rand"
	"testing"
)

// bigInfDecimal returns a big-path decimal holding +Inf, constructed the way
// arithmetic produces one: a fast-path infinity combined with a big-path
// finite operand.
func bigInfDecimal(t *testing.T, sign int) Decimal {
	t.Helper()
	finite := NewFromString("123456789.123456789012345678")
	if finite.val == nil {
		t.Fatal("test setup: expected big-path finite operand")
	}
	d := New(math.Inf(sign)).Add(finite)
	if d.val == nil || !d.val.IsInf() {
		t.Fatalf("test setup: expected big-path Inf, got val=%v f=%v", d.val, d.f)
	}
	return d
}

func mustPanicPhase2(t *testing.T, name string, f func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Errorf("%s: expected panic, got none", name)
		}
	}()
	f()
}

func TestFastPathInfinityArithmetic(t *testing.T) {
	pinf := New(math.Inf(1))
	ninf := New(math.Inf(-1))
	one := New(1)
	two := New(2)

	cases := []struct {
		name string
		got  Decimal
		want Decimal
	}{
		{"+Inf + +Inf", pinf.Add(pinf), pinf},
		{"+Inf + 1", pinf.Add(one), pinf},
		{"+Inf - 1", pinf.Sub(one), pinf},
		{"-Inf + -Inf", ninf.Add(ninf), ninf},
		{"+Inf * 2", pinf.Mul(two), pinf},
		{"-Inf * -2", ninf.Mul(New(-2)), pinf},
		{"+Inf * -1", pinf.Mul(New(-1)), ninf},
		{"+Inf / 2", pinf.Div(two), pinf},
		{"-Inf / 2", ninf.Div(two), ninf},
		{"1 / +Inf", one.Div(pinf), ZERO},
		{"-1 / -Inf", New(-1).Div(ninf), ZERO},
		{"Abs(-Inf)", ninf.Abs(), pinf},
		{"Neg(+Inf)", pinf.Neg(), ninf},
		{"Sqrt(+Inf)", pinf.Sqrt(), pinf},
		{"Sqrt(-Inf) is zero (existing guard)", ninf.Sqrt(), ZERO},
		{"Max(+Inf, 1)", pinf.Max(one), pinf},
		{"Min(-Inf, 1)", ninf.Min(one), ninf},
	}
	for _, tc := range cases {
		if tc.got.Cmp(tc.want) != 0 {
			t.Errorf("%s: got %s (%v), want %s", tc.name, tc.got, tc.got.Float(), tc.want)
		}
		if math.IsNaN(tc.got.Float()) {
			t.Errorf("%s: result is NaN, Decimal must never hold NaN", tc.name)
		}
	}

	// Division by zero is zero by longstanding library policy (unchanged
	// from the all-big implementation), including 0/0 and Inf/0.
	for _, tc := range []struct {
		name string
		got  Decimal
	}{
		{"1/0", one.Div(ZERO)},
		{"0/0", ZERO.Div(ZERO)},
		{"+Inf/0", pinf.Div(ZERO)},
		{"-Inf/0", ninf.Div(ZERO)},
	} {
		if !tc.got.IsZero() {
			t.Errorf("%s: got %s, want ZERO (division-by-zero policy)", tc.name, tc.got)
		}
	}
}

func TestFastPathInfinityOpsPanicLikeBigFloat(t *testing.T) {
	// math/big.Float panics on these; the pre-fast-path implementation
	// propagated those panics. The fast path must not silently manufacture
	// a NaN Decimal (which would corrupt Cmp/Sign/EQ) instead.
	pinf := New(math.Inf(1))
	ninf := New(math.Inf(-1))

	mustPanicPhase2(t, "fast +Inf + -Inf", func() { _ = pinf.Add(ninf) })
	mustPanicPhase2(t, "fast +Inf - +Inf", func() { _ = pinf.Sub(pinf) })
	mustPanicPhase2(t, "fast +Inf * 0", func() { _ = pinf.Mul(ZERO) })
	mustPanicPhase2(t, "fast 0 * -Inf", func() { _ = ZERO.Mul(ninf) })
	mustPanicPhase2(t, "fast +Inf / +Inf", func() { _ = pinf.Div(pinf) })
	mustPanicPhase2(t, "fast -Inf / +Inf", func() { _ = ninf.Div(pinf) })
	mustPanicPhase2(t, "mixed +Inf / +Inf (big divisor)", func() { _ = pinf.Div(bigInfDecimal(t, 1)) })
	mustPanicPhase2(t, "mixed big +Inf + fast -Inf", func() { _ = bigInfDecimal(t, 1).Add(ninf) })
	mustPanicPhase2(t, "mixed big +Inf * fast 0", func() { _ = bigInfDecimal(t, 1).Mul(ZERO) })
}

func TestInfinityRoundingRepresentationInvariant(t *testing.T) {
	// The same numeric value (±Inf) must behave identically whether it is
	// stored on the fast path or the big path. Previously the big path
	// routed through big.Float.Int(Inf) == 0, so Round(+Inf) returned 1,
	// Floor returned 0, Ceil returned 1 and Truncate returned 0, while the
	// fast path returned ±Inf; Frac was ±Inf (big) vs NaN (fast).
	for _, sign := range []int{1, -1} {
		fast := New(math.Inf(sign))
		bigPath := bigInfDecimal(t, sign)
		if fast.Cmp(bigPath) != 0 {
			t.Fatalf("sign %d: fast and big ±Inf must compare equal", sign)
		}
		want := math.Inf(sign)
		for _, tc := range []struct {
			name string
			op   func(Decimal) Decimal
		}{
			{"Round", Decimal.Round},
			{"Floor", Decimal.Floor},
			{"Ceil", Decimal.Ceil},
			{"Truncate", Decimal.Truncate},
			{"Frac", Decimal.Frac},
		} {
			if got := tc.op(fast); got.Float() != want || tc.op(bigPath).Float() != want {
				t.Errorf("sign %d %s(±Inf): fast=%v big=%v, want %v in both representations",
					sign, tc.name, tc.op(fast), tc.op(bigPath), want)
			}
			if got := tc.op(bigPath); got.Cmp(fast) != 0 {
				t.Errorf("sign %d %s(±Inf): big result %s must compare equal to fast ±Inf", sign, tc.name, got)
			}
		}
	}
}

func TestHugeFiniteBigNotTreatedAsInf(t *testing.T) {
	// 1e999 overflows float64 (cached f is +Inf) but is a finite big-path
	// value; rounding/truncation must keep exact big integer semantics.
	d, err := NewFromStringWithError("1e999")
	if err != nil {
		t.Fatalf("1e999: %v", err)
	}
	if d.val == nil {
		t.Fatal("1e999: expected big-path value")
	}
	if !math.IsInf(d.Float(), 1) {
		t.Fatalf("1e999: Float() = %v, want +Inf approximation", d.Float())
	}
	if d.Sign() != 1 || d.IsZero() {
		t.Fatalf("1e999: Sign=%d IsZero=%v, want +1/false (must not look like Inf/zero)", d.Sign(), d.IsZero())
	}
	for _, tc := range []struct {
		name string
		op   func(Decimal) Decimal
	}{
		{"Round", Decimal.Round},
		{"Floor", Decimal.Floor},
		{"Ceil", Decimal.Ceil},
		{"Truncate", Decimal.Truncate},
	} {
		if got := tc.op(d); got.Cmp(d) != 0 {
			t.Errorf("1e999 %s: got %s..., want unchanged value", tc.name, got.String()[:20])
		}
	}
	if got := d.Frac(); !got.IsZero() {
		t.Errorf("1e999 Frac: got %s, want 0", got)
	}
}

func TestCmpMixedFastBig(t *testing.T) {
	bigAbove := NewFromString("9007199254740993") // 2^53+1, 16 sig digits -> big
	fast2p53 := New(9007199254740992)
	if bigAbove.val == nil {
		t.Fatal("setup: 9007199254740993 should be big-path")
	}
	if got := fast2p53.Cmp(bigAbove); got != -1 {
		t.Errorf("2^53 Cmp big(2^53+1) = %d, want -1", got)
	}
	if bigAbove.LT(fast2p53) || !bigAbove.GT(fast2p53) {
		t.Error("big(2^53+1) must be > fast 2^53")
	}

	bigHalf := NewFromString("9007199254740992.5")
	if got := bigHalf.Cmp(fast2p53); got != 1 {
		t.Errorf("big(2^53+0.5) Cmp fast 2^53 = %d, want +1", got)
	}

	big1e20 := NewFromString("1e20")
	if got := New(1e20).Cmp(big1e20); got != 0 {
		t.Errorf("fast 1e20 Cmp big 1e20 = %d, want 0 (1e20 is exact in float64)", got)
	}
	if !New(1e20).EQ(big1e20) {
		t.Error("fast 1e20 EQ big 1e20 must hold")
	}

	// Infinities across representations.
	if got := New(math.Inf(1)).Cmp(bigInfDecimal(t, 1)); got != 0 {
		t.Errorf("fast +Inf Cmp big +Inf = %d, want 0", got)
	}
	if bigInfDecimal(t, 1).LT(New(1e308)) {
		t.Error("big +Inf must not be < finite")
	}
	if !bigInfDecimal(t, -1).LT(New(-1e308)) {
		t.Error("big -Inf must be < finite")
	}
}

func TestIntegerOverflowExactnessSwitchesToBig(t *testing.T) {
	cases := []struct {
		name string
		got  Decimal
		want string
	}{
		{"2^53 + 1", NewFromInt(1 << 53).Add(ONE), "9007199254740993"},
		{"-2^53 - 1", NewFromInt(-1 << 53).Sub(ONE), "-9007199254740993"},
		{"2^53 * 2", NewFromInt(1 << 53).Mul(New(2)), "18014398509481984"},
		{"2^62 + 2^62", NewFromInt(1 << 62).Add(NewFromInt(1 << 62)), "9223372036854775808"},
	}
	for _, tc := range cases {
		if tc.got.String() != tc.want {
			t.Errorf("%s: got %s, want %s", tc.name, tc.got.String(), tc.want)
		}
	}
}

func TestPowNegativeExponentsAndEdges(t *testing.T) {
	exact := []struct {
		name string
		got  Decimal
		want string
	}{
		{"2^-3", New(2).Pow(-3), "0.125"},
		{"2^-1", New(2).Pow(-1), "0.5"},
		{"-2^-3", New(-2).Pow(-3), "-0.125"},
		{"2^10", New(2).Pow(10), "1024"},
		{"2^64 (exact via big switch)", New(2).Pow(64), "18446744073709551616"},
		{"100^0", New(100).Pow(0), "1"},
		{"0^0", ZERO.Pow(0), "1"},
		{"0^5", ZERO.Pow(5), "0"},
		{"1.5^2", New(1.5).Pow(2), "2.25"},
	}
	for _, tc := range exact {
		if tc.got.String() != tc.want {
			t.Errorf("%s: got %s, want %s", tc.name, tc.got.String(), tc.want)
		}
	}

	// 0 to a negative power goes through ONE.Div(0), which is ZERO by the
	// division-by-zero policy.
	if got := ZERO.Pow(-1); !got.IsZero() {
		t.Errorf("0^-1: got %s, want 0 (Div-by-zero policy)", got)
	}
	// ±Inf bases.
	if got := New(math.Inf(1)).Pow(-1); !got.IsZero() {
		t.Errorf("(+Inf)^-1: got %s, want 0", got)
	}
	if got := New(math.Inf(-1)).Pow(3); got.Float() != math.Inf(-1) {
		t.Errorf("(-Inf)^3: got %s, want -Inf", got)
	}
	if got := New(math.Inf(-1)).Pow(2); got.Float() != math.Inf(1) {
		t.Errorf("(-Inf)^2: got %s, want +Inf", got)
	}

	// Approximate agreement with math.Pow for assorted bases/exponents.
	for _, base := range []float64{0.5, 1.5, 2.5, 10, -1.5} {
		for _, exp := range []int{-7, -2, -1, 1, 3, 9} {
			want := math.Pow(base, float64(exp))
			got := New(base).Pow(exp).Float()
			if math.Abs(got-want) > 1e-9*math.Max(1, math.Abs(want)) {
				t.Errorf("Pow(%v,%d) = %v, want ~%v", base, exp, got, want)
			}
		}
	}

	// Big-path base squared must match a big.Float reference exactly.
	bigBase := NewFromString("9007199254740993.5")
	ref, _, err := big.ParseFloat("9007199254740993.5", 10, 256, big.ToNearestEven)
	if err != nil {
		t.Fatal(err)
	}
	wantSq := new(big.Float).Mul(ref, ref).Text('f', -1)
	if got := bigBase.Pow(2).String(); got != wantSq {
		t.Errorf("big Pow(2): got %s, want %s", got, wantSq)
	}

	// PowFloat keeps the historical New(math.Pow(...)) semantics: a NaN
	// result (negative base, fractional exponent) panics like New(NaN).
	mustPanicPhase2(t, "PowFloat(-2, 0.5)", func() { _ = New(-2).PowFloat(0.5) })
	if got := New(2).PowFloat(0.5).Float(); math.Abs(got-math.Sqrt2) > 1e-15 {
		t.Errorf("PowFloat(2,0.5) = %v, want sqrt(2)", got)
	}
}

func TestRoundFloorCeilFastVsBigReference(t *testing.T) {
	// Reference: the original all-big algorithms run on the exact big.Float
	// conversion of the same float64. Fast-path results must match.
	refRound := func(f float64) string {
		v := new(big.Float).SetPrec(256).SetFloat64(f)
		integer := new(big.Int)
		v.Int(integer)
		frac := new(big.Float).SetPrec(256).Sub(v, new(big.Float).SetPrec(256).SetInt(integer))
		if new(big.Float).SetPrec(256).Abs(frac).Cmp(new(big.Float).SetPrec(256).SetFloat64(0.5)) >= 0 {
			if v.Sign() > 0 {
				integer.Add(integer, big.NewInt(1))
			} else {
				integer.Sub(integer, big.NewInt(1))
			}
		}
		return new(big.Float).SetPrec(256).SetInt(integer).Text('f', -1)
	}
	refFloorCeil := func(f float64, ceil bool) string {
		v := new(big.Float).SetPrec(256).SetFloat64(f)
		z := new(big.Int)
		v.Int(z)
		result := new(big.Float).SetPrec(256).SetInt(z)
		if ceil && v.Cmp(result) > 0 {
			result.Add(result, new(big.Float).SetPrec(256).SetInt64(1))
		}
		if !ceil && v.Cmp(result) < 0 {
			result.Sub(result, new(big.Float).SetPrec(256).SetInt64(1))
		}
		return result.Text('f', -1)
	}

	values := []float64{0, 0.5, -0.5, 1.5, -1.5, 2.5, -2.5, 123.456, -123.456, 1e15 + 0.5, -1e15 - 0.5, 1e20, 0.1, -0.1}
	rng := rand.New(rand.NewSource(42))
	for i := 0; i < 200; i++ {
		values = append(values, rng.Float64()*2000-1000)
	}
	for i := -20; i <= 20; i++ {
		values = append(values, float64(i)+0.5) // exact .5 ties are binary-exact
	}

	for _, f := range values {
		d := New(f)
		if got, want := d.Round().String(), refRound(f); got != want {
			t.Errorf("Round(%v): got %s, want %s", f, got, want)
		}
		if got, want := d.Floor().String(), refFloorCeil(f, false); got != want {
			t.Errorf("Floor(%v): got %s, want %s", f, got, want)
		}
		if got, want := d.Ceil().String(), refFloorCeil(f, true); got != want {
			t.Errorf("Ceil(%v): got %s, want %s", f, got, want)
		}
		truncRef := func() string {
			v := new(big.Float).SetPrec(256).SetFloat64(f)
			z := new(big.Int)
			v.Int(z)
			return new(big.Float).SetPrec(256).SetInt(z).Text('f', -1)
		}()
		if got := d.Truncate().String(); got != truncRef {
			t.Errorf("Truncate(%v): got %s, want %s", f, got, truncRef)
		}
	}
}

func TestNegativeZeroFromRoundingOps(t *testing.T) {
	// math.Round/Ceil/Trunc of small negative values yield -0.0, whose
	// fast-path String() is "-0". The original big implementation built
	// these results from big.Int, which has only positive zero, so they
	// printed "0". Keep the fast path consistent with that.
	cases := []struct {
		name string
		got  Decimal
	}{
		{"Round(-0.1)", New(-0.1).Round()},
		{"Round(-0.4)", New(-0.4).Round()},
		{"Ceil(-0.5)", New(-0.5).Ceil()},
		{"Ceil(-0.1)", New(-0.1).Ceil()},
		{"Truncate(-0.9)", New(-0.9).Truncate()},
		{"Floor(-0)", New(math.Copysign(0, -1)).Floor()},
	}
	for _, tc := range cases {
		if tc.got.String() != "0" {
			t.Errorf("%s: got %q, want %q", tc.name, tc.got.String(), "0")
		}
		data, _ := tc.got.MarshalJSON()
		if string(data) != `"0"` {
			t.Errorf("%s: MarshalJSON = %s, want %q", tc.name, data, `"0"`)
		}
	}
}

func TestFormattedStringFastVsBigFloatReference(t *testing.T) {
	// For values originating as float64, strconv.FormatFloat and
	// big.Float.Text('f', p) both round the exact binary value (ties to
	// even), so they must agree at every precision.
	values := []float64{0, 2.5, 3.5, -2.5, 1.005, 2.675, 0.125, 123.456789, -123.456789, 1e20, 1e-10, 0.1}
	rng := rand.New(rand.NewSource(7))
	for i := 0; i < 50; i++ {
		values = append(values, rng.Float64()*200-100)
	}
	for _, f := range values {
		for _, p := range []int{0, 1, 2, 5, 10} {
			want := new(big.Float).SetPrec(256).SetFloat64(f).Text('f', p)
			if got := New(f).FormattedString(p); got != want {
				t.Errorf("New(%v).FormattedString(%d) = %s, want %s", f, p, got, want)
			}
		}
	}
	// Big-path values format through big.Float directly.
	bigD := NewFromString("123456789.123456789012345678")
	ref, _, _ := big.ParseFloat("123456789.123456789012345678", 10, 256, big.ToNearestEven)
	for _, p := range []int{0, 2, 10} {
		if got, want := bigD.FormattedString(p), ref.Text('f', p); got != want {
			t.Errorf("big FormattedString(%d) = %s, want %s", p, got, want)
		}
	}
}

func TestNewFromStringEligibilityBoundaries(t *testing.T) {
	fast := []string{
		"123456789012345",    // exactly 15 significant digits
		"0.123456789012345",  // 15 sig digits, exp10=-1
		"1234567890123450",   // 15 sig (trailing zero), exp10=15
		"123456789.123456",   // 15 sig digits
		"1e15",               // exp10=15
		"1e-15",              // exp10=-15
		"0.000000000000001",  // 1e-15 written out
		"1000000000000000",   // 1e15 written out, 1 sig digit
		"-0.000000000000001", // negative boundary
		"0", "0.000", "0e10", // zero is always fast
		"+123.456", ".5", "5.", // plain shapes
	}

	bigPath := []string{
		"1234567890123456",      // 16 significant digits
		"123456789012345.6",     // 16 sig digits
		"1e16",                  // exp10=16
		"1e-16",                 // exp10=-16
		"0.0000000000000001",    // 1e-16 written out
		"9007199254740991",      // 2^53-1: 16 digits exceeds the 15-digit rule
		"9007199254740993.5",    // 17 digits
		"9007199254740991.5e-1", // 17 sig digits with exponent
		"1.0000000000000001",    // 17 sig digits (trailing 1)
	}

	for _, s := range fast {
		d := NewFromString(s)
		if d.val != nil {
			t.Errorf("NewFromString(%q): expected fast path, got big path", s)
		}
	}
	for _, s := range bigPath {
		d := NewFromString(s)
		if d.val == nil {
			t.Errorf("NewFromString(%q): expected big path, got fast path", s)
		}
		// Big-path String must be exactly the 256-bit big.Float text.
		ref, _, err := big.ParseFloat(s, 10, 256, big.ToNearestEven)
		if err != nil {
			t.Fatalf("reference parse %q: %v", s, err)
		}
		if got, want := d.String(), ref.Text('f', -1); got != want {
			t.Errorf("NewFromString(%q).String() = %s, want big reference %s", s, got, want)
		}
	}
}

func TestNewFromStringInfinitySpellings(t *testing.T) {
	for _, s := range []string{"inf", "+inf", "-inf", "Inf", "+Inf", "-INF"} {
		d, err := NewFromStringWithError(s)
		if err != nil {
			t.Errorf("NewFromStringWithError(%q): unexpected error %v", s, err)
			continue
		}
		if d.val != nil {
			t.Errorf("%q: expected fast-path infinity", s)
		}
		wantInf := 1
		if s[0] == '-' {
			wantInf = -1
		}
		if !math.IsInf(d.Float(), wantInf) {
			t.Errorf("%q: Float() = %v, want Inf(%d)", s, d.Float(), wantInf)
		}
	}
}

func TestNewFromStringErrorsLikeBigParseFloat(t *testing.T) {
	// strconv.ParseFloat accepts some of these (underscores, hex floats,
	// "Infinity", "NaN"); big.ParseFloat (the original parser) rejects
	// them all, and NewFromStringWithError must keep rejecting them.
	cases := []string{
		"Infinity", "+Infinity", "-Infinity", "infinity",
		"NaN", "nan",
		"1_000", "1_000.5", "1e1_0",
		"0x1p3", "0x10",
		"abc", "", "12.34.56", "1e", "e5", ".",
		"0e9999999999999999999", // exponent overflows int64 in big parser
	}
	for _, s := range cases {
		if _, _, err := big.ParseFloat(s, 10, 256, big.ToNearestEven); err == nil {
			t.Fatalf("test premise broken: big.ParseFloat(%q) unexpectedly succeeds", s)
		}
		if _, err := NewFromStringWithError(s); err == nil {
			t.Errorf("NewFromStringWithError(%q): expected error like big.ParseFloat, got nil", s)
		}
	}
}

func TestJSONRoundTripHighPrecision(t *testing.T) {
	cases := []string{
		"123.456",
		"123456789.123456789012345678",
		"9007199254740993.5",
		"1e30",
		"1e-30",
		"0.123456789012345678901234567890",
		"-123456789.123456789012345678",
	}
	for _, s := range cases {
		orig := NewFromString(s)
		data, err := json.Marshal(orig)
		if err != nil {
			t.Fatalf("marshal %q: %v", s, err)
		}
		var back Decimal
		if err := json.Unmarshal(data, &back); err != nil {
			t.Fatalf("unmarshal %s (from %q): %v", data, s, err)
		}
		if back.Cmp(orig) != 0 {
			t.Errorf("JSON round-trip %q: Cmp = %d, want 0 (via %s)", s, back.Cmp(orig), data)
		}
		if back.String() != orig.String() {
			t.Errorf("JSON round-trip %q: String %q != %q (via %s)", s, back.String(), orig.String(), data)
		}
		// Unquoted JSON number form must parse identically.
		var backNum Decimal
		raw := orig.String()
		if err := backNum.UnmarshalJSON([]byte(raw)); err != nil {
			t.Fatalf("unquoted unmarshal %q: %v", raw, err)
		}
		if backNum.Cmp(orig) != 0 || backNum.String() != orig.String() {
			t.Errorf("unquoted round-trip %q: got %s, want %s", s, backNum, orig)
		}
	}

	// Infinity JSON round-trip in both representations.
	for name, d := range map[string]Decimal{
		"fast +Inf": New(math.Inf(1)),
		"big +Inf":  bigInfDecimal(t, 1),
		"fast -Inf": New(math.Inf(-1)),
	} {
		data, err := d.MarshalJSON()
		if err != nil {
			t.Fatalf("%s marshal: %v", name, err)
		}
		var back Decimal
		if err := back.UnmarshalJSON(data); err != nil {
			t.Fatalf("%s unmarshal %s: %v", name, data, err)
		}
		if back.Cmp(d) != 0 {
			t.Errorf("%s JSON round-trip via %s: Cmp=%d, want 0", name, data, back.Cmp(d))
		}
	}
}
