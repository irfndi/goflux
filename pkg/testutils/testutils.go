package testutils

import (
	"fmt"
	"math"
	mrand "math/rand"
	"testing"
	"time"

	"github.com/irfndi/goflux/pkg/decimal"
	"github.com/irfndi/goflux/pkg/series"
)

var MockedTimeSeries = MockTimeSeriesFl(
	64.75, 63.79, 63.73,
	63.73, 63.55, 63.19,
	63.91, 63.85, 62.95,
	63.37, 61.33, 61.51)

type Indicator interface {
	Calculate(int) decimal.Decimal
}

func RandomTimeSeries(size int) *series.TimeSeries {
	vals := make([]float64, size)
	rng := mrand.New(mrand.NewSource(time.Now().UnixNano())) //nolint:gosec // Use of weak random is acceptable for test utilities
	for i := 0; i < size; i++ {
		val := rng.Float64() * 100
		if i == 0 {
			vals[i] = val
		} else if i%2 == 0 {
			vals[i] = vals[i-1] + (val / 10)
		} else {
			vals[i] = vals[i-1] - (val / 10)
		}
	}

	ts := series.NewTimeSeries()
	for i, val := range vals {
		candle := series.NewCandle(series.NewTimePeriod(time.Unix(int64(i), 0), time.Second))
		candle.OpenPrice = decimal.New(val)
		candle.ClosePrice = decimal.New(val)
		candle.MaxPrice = decimal.New(val).Add(decimal.ONE)
		candle.MinPrice = decimal.New(val).Sub(decimal.ONE)
		candle.Volume = decimal.New(val)

		ts.AddCandle(candle)
	}

	return ts
}

func MockTimeSeriesOCHL(values ...[]float64) *series.TimeSeries {
	ts := series.NewTimeSeries()
	for i, ochl := range values {
		candle := series.NewCandle(series.NewTimePeriod(time.Unix(int64(i), 0), time.Second))
		candle.OpenPrice = decimal.New(ochl[0])
		candle.ClosePrice = decimal.New(ochl[1])
		candle.MaxPrice = decimal.New(ochl[2])
		candle.MinPrice = decimal.New(ochl[3])
		candle.Volume = decimal.New(float64(i))

		ts.AddCandle(candle)
	}

	return ts
}

func MockTimeSeries(values ...string) *series.TimeSeries {
	ts := series.NewTimeSeries()
	for i, val := range values {
		candle := series.NewCandle(series.NewTimePeriod(time.Unix(int64(i), 0), time.Second))
		candle.OpenPrice = decimal.NewFromString(val)
		candle.ClosePrice = decimal.NewFromString(val)
		candle.MaxPrice = decimal.NewFromString(val).Add(decimal.ONE)
		candle.MinPrice = decimal.NewFromString(val).Sub(decimal.ONE)
		candle.Volume = decimal.NewFromString(val)

		ts.AddCandle(candle)
	}

	return ts
}

func MockTimeSeriesFl(values ...float64) *series.TimeSeries {
	strVals := make([]string, len(values))

	for i, val := range values {
		strVals[i] = fmt.Sprint(val)
	}

	return MockTimeSeries(strVals...)
}

func DecimalEquals(t *testing.T, expected float64, actual decimal.Decimal) {
	t.Helper()

	expectedStr := fmt.Sprintf("%.4f", expected)
	actualStr := fmt.Sprintf("%.4f", actual.Float())
	if expectedStr != actualStr {
		t.Fatalf("expected %s, got %s", expectedStr, actualStr)
	}
}

// Dump returns the first n indicator values as rounded float64s.
// If n <= 0, it returns up to 1000 values to prevent infinite loops.
func Dump(indicator Indicator, n int) (values []float64) {
	precision := 4.0
	m := math.Pow(10, precision)

	if n <= 0 {
		n = 1000
	}

	for index := 0; index < n; index++ {
		val := indicator.Calculate(index)
		values = append(values, math.Round(val.Float()*m)/m)
	}

	return
}

// IndicatorEquals asserts that the indicator produces exactly the expected values
// at indices 0..len(expected)-1.
func IndicatorEquals(t *testing.T, expected []float64, indicator Indicator) {
	t.Helper()

	precision := 4.0
	m := math.Pow(10, precision)

	actualValues := make([]float64, len(expected))
	for i := range expected {
		actualValues[i] = math.Round(indicator.Calculate(i).Float()*m) / m
	}
	for i := range expected {
		if actualValues[i] != expected[i] {
			t.Fatalf("indicator value at index %d: got %v, want %v (got %v, want %v)",
				i, actualValues[i], expected[i], actualValues, expected)
		}
	}
}
