package indicators_test

import (
	"testing"

	"github.com/irfndi/goflux/pkg/decimal"
	"github.com/irfndi/goflux/pkg/indicators"
)

var phase2SinkFloat float64
var phase2SinkDecimal decimal.Decimal

func BenchmarkPhase2StreamingSMANext(b *testing.B) {
	sma := indicators.NewStreamingSMA(200)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		phase2SinkDecimal = sma.Next(decimal.New(float64(i%1000) + 0.5))
	}
}

func BenchmarkPhase2StreamingEMANext(b *testing.B) {
	ema := indicators.NewStreamingEMA(26)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		phase2SinkDecimal = ema.Next(decimal.New(float64(i%1000) + 0.5))
	}
}

func BenchmarkPhase2GenericSMAPerBar(b *testing.B) {
	values := make([]float64, 20000)
	for i := range values {
		values[i] = float64(i%997) + 0.25
	}
	fi := indicators.NewFloatIndicator(values)
	add := func(a, c float64) float64 { return a + c }
	div := func(a float64, c float64) float64 { return a / c }
	b.ResetTimer()
	for n := 0; n < b.N; n++ {
		sma := indicators.NewGenericSMA[float64](fi, 100, 0, add, div)
		sum := 0.0
		for i := 99; i < len(values); i++ {
			sum += sma.Calculate(i)
		}
		phase2SinkFloat = sum
	}
}

func BenchmarkPhase2GenericSMAWindow200(b *testing.B) {
	values := make([]float64, 20000)
	for i := range values {
		values[i] = float64(i%997) + 0.25
	}
	fi := indicators.NewFloatIndicator(values)
	add := func(a, c float64) float64 { return a + c }
	div := func(a float64, c float64) float64 { return a / c }
	b.ResetTimer()
	for n := 0; n < b.N; n++ {
		sma := indicators.NewGenericSMA[float64](fi, 200, 0, add, div)
		sum := 0.0
		for i := 199; i < len(values); i++ {
			sum += sma.Calculate(i)
		}
		phase2SinkFloat = sum
	}
}
