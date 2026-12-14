package indicators_test

import (
	"math"
	"math/rand"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/irfndi/goflux/pkg/decimal"
	"github.com/irfndi/goflux/pkg/indicators"
	"github.com/irfndi/goflux/pkg/testutils"
)

func phase2FloatSMA(values []float64, window, index int) float64 {
	if index < window-1 {
		return 0
	}
	sum := 0.0
	for i := index; i > index-window; i-- {
		sum += values[i]
	}
	return sum / float64(window)
}

type phase2MyFloat float64

func TestPhase2GenericSMAMatchesNaive(t *testing.T) {
	rng := rand.New(rand.NewSource(5))
	values := make([]float64, 500)
	for i := range values {
		values[i] = rng.Float64()*100 + float64(i%17)
	}
	add := func(a, b float64) float64 { return a + b }
	div := func(a float64, b float64) float64 { return a / b }

	for _, window := range []int{1, 3, 14, 100} {
		fi := indicators.NewFloatIndicator(values)
		sma := indicators.NewGenericSMA[float64](fi, window, 0, add, div)
		// sequential
		for i := 0; i < len(values); i++ {
			got := sma.Calculate(i)
			want := phase2FloatSMA(values, window, i)
			assert.InDelta(t, want, got, 1e-9, "seq window=%d i=%d", window, i)
		}
		// descending (backward-by-one and jumps)
		for i := len(values) - 1; i >= 0; i-- {
			got := sma.Calculate(i)
			want := phase2FloatSMA(values, window, i)
			assert.InDelta(t, want, got, 1e-9, "desc window=%d i=%d", window, i)
		}
		// shuffled
		idx := make([]int, len(values))
		for i := range idx {
			idx[i] = i
		}
		rand.New(rand.NewSource(3)).Shuffle(len(idx), func(a, b int) { idx[a], idx[b] = idx[b], idx[a] })
		for _, i := range idx {
			got := sma.Calculate(i)
			want := phase2FloatSMA(values, window, i)
			assert.InDelta(t, want, got, 1e-7, "shuffled window=%d i=%d", window, i)
		}
		// repeats
		assert.Equal(t, sma.Calculate(200), sma.Calculate(200))
		// gap then sequential resumes
		for i := 300; i < 400; i++ {
			assert.InDelta(t, phase2FloatSMA(values, window, i), sma.Calculate(i), 1e-7, "gap window=%d i=%d", window, i)
		}
	}
}

func TestPhase2GenericSMAIntAndDecimal(t *testing.T) {
	values := []int{10, 20, 30, 40, 50, 60, 70, 80}
	fi := indicators.NewFloatIndicator(func() []float64 {
		out := make([]float64, len(values))
		for i, v := range values {
			out[i] = float64(v)
		}
		return out
	}())
	_ = fi
	// int64-backed generic indicator via FloatIndicator is float; for int types use a
	// small local indicator implementation through GenericSMA's interface.
	intSMA := indicators.NewGenericSMA[int](phase2IntIndicator{values: values}, 3, 0,
		func(a, b int) int { return a + b },
		func(a int, b float64) int { return int(float64(a) / b) })
	for i := 0; i < len(values); i++ {
		want := 0
		if i >= 2 {
			want = (values[i] + values[i-1] + values[i-2]) / 3
		}
		assert.Equal(t, want, intSMA.Calculate(i), "int i=%d", i)
	}
	for i := len(values) - 1; i >= 0; i-- {
		want := 0
		if i >= 2 {
			want = (values[i] + values[i-1] + values[i-2]) / 3
		}
		assert.Equal(t, want, intSMA.Calculate(i), "int desc i=%d", i)
	}

	decValues := []decimal.Decimal{
		decimal.New(10), decimal.New(20), decimal.New(30), decimal.New(40), decimal.New(55),
	}
	decSMA := indicators.NewGenericSMA[decimal.Decimal](&phase2DecIndicator{values: decValues}, 2, decimal.ZERO,
		func(a, b decimal.Decimal) decimal.Decimal { return a.Add(b) },
		func(a decimal.Decimal, b float64) decimal.Decimal { return a.Div(decimal.New(b)) })
	for i := 0; i < len(decValues); i++ {
		want := decimal.ZERO
		if i >= 1 {
			want = decValues[i].Add(decValues[i-1]).Div(decimal.New(2))
		}
		assert.Equal(t, 0, want.Cmp(decSMA.Calculate(i)), "decimal i=%d", i)
	}
	for i := len(decValues) - 1; i >= 0; i-- {
		want := decimal.ZERO
		if i >= 1 {
			want = decValues[i].Add(decValues[i-1]).Div(decimal.New(2))
		}
		assert.Equal(t, 0, want.Cmp(decSMA.Calculate(i)), "decimal desc i=%d", i)
	}
}

type phase2IntIndicator struct{ values []int }

func (p phase2IntIndicator) Calculate(index int) int {
	if index < 0 || index >= len(p.values) {
		return 0
	}
	return p.values[index]
}

type phase2DecIndicator struct{ values []decimal.Decimal }

func (p *phase2DecIndicator) Calculate(index int) decimal.Decimal {
	if index < 0 || index >= len(p.values) {
		return decimal.ZERO
	}
	return p.values[index]
}

func TestPhase2GenericSMADefinedFloatType(t *testing.T) {
	raw := []phase2MyFloat{3, 6, 9, 12, 15, 18}
	sma := indicators.NewGenericSMA[phase2MyFloat](&phase2MyFloatIndicator{values: raw}, 3, 0,
		func(a, b phase2MyFloat) phase2MyFloat { return a + b },
		func(a phase2MyFloat, b float64) phase2MyFloat { return a / phase2MyFloat(b) })
	for i := 0; i < len(raw); i++ {
		want := phase2MyFloat(0)
		if i >= 2 {
			want = (raw[i] + raw[i-1] + raw[i-2]) / 3
		}
		assert.Equal(t, want, sma.Calculate(i), "i=%d", i)
	}
}

type phase2MyFloatIndicator struct{ values []phase2MyFloat }

func (p *phase2MyFloatIndicator) Calculate(index int) phase2MyFloat {
	if index < 0 || index >= len(p.values) {
		return 0
	}
	return p.values[index]
}

func TestPhase2StreamingMatchesNaive(t *testing.T) {
	rng := rand.New(rand.NewSource(8))
	for _, window := range []int{1, 3, 20, 200} {
		sma := indicators.NewStreamingSMA(window)
		var history []decimal.Decimal
		for i := 0; i < 5000; i++ {
			v := decimal.New(math.Round((rng.Float64()*1000))*1 + float64(i%13))
			got := sma.Next(v)
			history = append(history, v)
			start := 0
			if len(history) > window {
				start = len(history) - window
			}
			sum := decimal.ZERO
			for _, h := range history[start:] {
				sum = sum.Add(h)
			}
			want := sum.Div(decimal.New(float64(len(history) - start)))
			require.Equal(t, 0, want.Cmp(got), "window=%d i=%d", window, i)
		}
	}

	ema := indicators.NewStreamingEMA(9)
	var last decimal.Decimal
	for i := 0; i < 1000; i++ {
		v := decimal.New(float64(i%97) + 10)
		got := ema.Next(v)
		if i == 0 {
			last = v
		} else {
			alpha := decimal.New(2).Div(decimal.New(10))
			last = v.Mul(alpha).Add(last.Mul(decimal.ONE.Sub(alpha)))
		}
		require.Equal(t, 0, last.Cmp(got), "ema i=%d", i)
	}
}

func TestPhase2BatchCalculateMatchesLoop(t *testing.T) {
	ts := testutils.MockTimeSeriesFl(100, 101, 102, 103, 104, 105, 106, 107, 108, 109, 110, 111)
	indices := []int{11, 5, 0, 7, 7, 2, 11, 3}
	for _, makeInd := range []func() indicators.Indicator{
		func() indicators.Indicator {
			return indicators.NewEMAIndicator(indicators.NewClosePriceIndicator(ts), 3)
		},
		func() indicators.Indicator {
			return indicators.NewSimpleMovingAverage(indicators.NewClosePriceIndicator(ts), 4)
		},
		func() indicators.Indicator {
			c := indicators.NewClosePriceIndicator(ts)
			return indicators.NewRelativeStrengthIndexIndicator(c, 3)
		},
	} {
		batch := indicators.BatchCalculate(makeInd(), indices)
		loopInd := makeInd()
		for i, idx := range indices {
			require.Equal(t, 0, batch[i].Cmp(loopInd.Calculate(idx)), "idx=%d", idx)
		}
	}
}
