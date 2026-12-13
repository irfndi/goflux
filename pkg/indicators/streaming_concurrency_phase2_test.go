package indicators_test

import (
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/irfndi/goflux/pkg/decimal"
	"github.com/irfndi/goflux/pkg/indicators"
)

// Single writer feeds Next while multiple readers call Calculate concurrently.
// Run with -race: go test -race -run Streaming ./pkg/indicators/
func TestPhase2StreamingSMAConcurrentReadWrite(t *testing.T) {
	sma := indicators.NewStreamingSMA(10)
	var wg sync.WaitGroup
	stop := make(chan struct{})

	for r := 0; r < 4; r++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
					_ = sma.Calculate(0)
				}
			}
		}()
	}

	for i := 0; i < 5000; i++ {
		sma.Next(decimal.New(float64(i)))
	}
	close(stop)
	wg.Wait()

	// Stateful result must equal the sequential feed of the last window
	// (4991..5000 after pushing 5000 on top of the 0..4999 feed).
	assert.Equal(t, "4995.50", sma.Next(decimal.New(5000)).FormattedString(2))
}

func TestPhase2StreamingEMAConcurrentReadWrite(t *testing.T) {
	ema := indicators.NewStreamingEMA(9)
	var wg sync.WaitGroup
	stop := make(chan struct{})

	for r := 0; r < 4; r++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
					_ = ema.Calculate(0)
				}
			}
		}()
	}

	for i := 0; i < 5000; i++ {
		ema.Next(decimal.New(float64(i)))
	}
	close(stop)
	wg.Wait()

	got := ema.Calculate(0)
	assert.False(t, got.IsZero(), "last EMA value should be readable after concurrent feeds")
}

func TestPhase2StreamingMixedConcurrentHammer(t *testing.T) {
	sma := indicators.NewStreamingSMA(50)
	ema := indicators.NewStreamingEMA(14)

	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(base int) {
			defer wg.Done()
			for i := 0; i < 2000; i++ {
				v := decimal.New(float64(base*100000 + i))
				_ = sma.Next(v)
				_ = sma.Calculate(i)
				_ = ema.Next(v)
				_ = ema.Calculate(i)
			}
		}(g)
	}
	wg.Wait()

	// After the hammer, both indicators must still produce finite, sane state:
	// one more deterministic step must not panic and SMA must stay in range.
	got := sma.Next(decimal.New(12345))
	assert.False(t, got.IsNegative(), "SMA after hammer should be non-negative for non-negative inputs")
	_ = ema.Next(decimal.New(12345))
}
