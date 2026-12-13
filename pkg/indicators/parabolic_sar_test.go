package indicators

import (
	"testing"

	"github.com/irfndi/goflux/pkg/decimal"
	"github.com/irfndi/goflux/pkg/series"
)

func TestParabolicSAR(t *testing.T) {
	s := series.NewTimeSeries()

	for i := 0; i < 30; i++ {
		s.AddCandle(&series.Candle{
			OpenPrice:  decimal.New(float64(100 + i)),
			MaxPrice:   decimal.New(float64(105 + i)),
			MinPrice:   decimal.New(float64(95 + i)),
			ClosePrice: decimal.New(float64(102 + i)),
			Volume:     decimal.New(1000),
		})
	}

	psar := NewParabolicSARIndicator(s)
	result := psar.Calculate(29)

	if result.IsZero() {
		t.Errorf("ParabolicSAR() should not be zero")
	}
}

func TestParabolicSARPricesBelowSAR(t *testing.T) {
	s := series.NewTimeSeries()

	for i := 0; i < 20; i++ {
		s.AddCandle(&series.Candle{
			OpenPrice:  decimal.New(100),
			MaxPrice:   decimal.New(105),
			MinPrice:   decimal.New(95),
			ClosePrice: decimal.New(100),
			Volume:     decimal.New(1000),
		})
	}

	psar := NewParabolicSARIndicator(s)
	result := psar.Calculate(19)

	if result.LT(decimal.New(90)) {
		t.Errorf("ParabolicSAR() should be below price in downtrend, got %v", result)
	}
}
