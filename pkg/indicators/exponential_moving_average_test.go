package indicators

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/irfndi/goflux/pkg/testutils"
)

func TestExponentialMovingAverage(t *testing.T) {
	t.Run("Default Case", func(t *testing.T) {
		expectedValues := []float64{
			0,
			0,
			0,
			64,
			63.82,
			63.568,
			63.7048,
			63.7629,
			63.4377,
			63.4106,
			62.5784,
			62.151,
		}

		closePriceIndicator := NewClosePriceIndicator(testutils.MockedTimeSeries)
		testutils.IndicatorEquals(t, expectedValues, NewEMAIndicator(closePriceIndicator, 4))
	})

	t.Run("Backward And Repeated Access", func(t *testing.T) {
		closeIndicator := NewClosePriceIndicator(testutils.RandomTimeSeries(1001))
		ema := NewEMAIndicator(closeIndicator, 20)

		last := ema.Calculate(1000)
		// Repeated and backward queries must stay consistent with the
		// forward-computed values (checkpoint-based recomputation).
		assert.True(t, last.EQ(ema.Calculate(1000)))
		prev := ema.Calculate(999)
		seq := NewEMAIndicator(closeIndicator, 20)
		assert.True(t, prev.EQ(seq.Calculate(999)))
		assert.True(t, last.EQ(seq.Calculate(1000)))
	})
}

func BenchmarkExponetialMovingAverage(b *testing.B) {
	size := 10000
	ts := testutils.RandomTimeSeries(size)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ema := NewEMAIndicator(NewClosePriceIndicator(ts), 10)
		ema.Calculate(size - 1)
	}
}

func BenchmarkExponentialMovingAverage_Cached(b *testing.B) {
	size := 10000
	ts := testutils.RandomTimeSeries(size)
	ema := NewEMAIndicator(NewClosePriceIndicator(ts), 10)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ema.Calculate(size - 1)
	}
}
