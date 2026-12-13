package indicators_test

import (
	"testing"

	"github.com/irfndi/goflux/pkg/indicators"
	"github.com/irfndi/goflux/pkg/testutils"
)

func BenchmarkMACDIndicator(b *testing.B) {
	ts := testutils.RandomTimeSeries(1000)
	closePrice := indicators.NewClosePriceIndicator(ts)
	macd := indicators.NewMACDIndicator(closePrice, 12, 26)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		macd.Calculate(999)
	}
}
