package series_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/irfndi/goflux/pkg/decimal"
	"github.com/irfndi/goflux/pkg/series"
)

func TestCandle_AddTrade(t *testing.T) {
	now := time.Now()
	candle := series.NewCandle(series.TimePeriod{
		Start: now,
		End:   now.Add(time.Minute),
	})

	candle.AddTrade(decimal.New(1), decimal.New(2)) // Open
	candle.AddTrade(decimal.New(1), decimal.New(5)) // High
	candle.AddTrade(decimal.New(1), decimal.New(1)) // Low
	candle.AddTrade(decimal.New(1), decimal.New(3)) // No Diff
	candle.AddTrade(decimal.New(1), decimal.New(3)) // Close

	assert.EqualValues(t, 2, candle.OpenPrice.Float())
	assert.EqualValues(t, 5, candle.MaxPrice.Float())
	assert.EqualValues(t, 1, candle.MinPrice.Float())
	assert.EqualValues(t, 3, candle.ClosePrice.Float())
	assert.EqualValues(t, 5, candle.Volume.Float())
	assert.EqualValues(t, 5, candle.TradeCount)
}

func TestCandle_AddTradeWithZeroPrice(t *testing.T) {
	candle := series.NewCandle(series.TimePeriod{})
	candle.AddTrade(decimal.ONE, decimal.ZERO)
	candle.AddTrade(decimal.ONE, decimal.New(10))

	assert.True(t, candle.OpenPrice.IsZero())
	assert.True(t, candle.MinPrice.IsZero())
	assert.True(t, candle.MaxPrice.EQ(decimal.New(10)))
	assert.True(t, candle.ClosePrice.EQ(decimal.New(10)))
}
