package trading_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/irfndi/goflux/pkg/decimal"
	"github.com/irfndi/goflux/pkg/trading"
)

func TestPositionNewRule(t *testing.T) {
	t.Run("returns true when position new", func(t *testing.T) {
		record := trading.NewTradingRecord()
		rule := trading.PositionNewRule{}

		assert.True(t, rule.IsSatisfied(0, record))
	})

	t.Run("returns false when position open", func(t *testing.T) {
		record := trading.NewTradingRecord()

		record.Operate(trading.Order{
			Side:   trading.BUY,
			Amount: decimal.ONE,
			Price:  decimal.ONE,
		})

		rule := trading.PositionNewRule{}

		assert.False(t, rule.IsSatisfied(0, record))
	})
}

func TestPositionOpenRule(t *testing.T) {
	t.Run("returns false when position new", func(t *testing.T) {
		record := trading.NewTradingRecord()

		rule := trading.PositionOpenRule{}

		assert.False(t, rule.IsSatisfied(0, record))
	})

	t.Run("returns true when position open", func(t *testing.T) {
		record := trading.NewTradingRecord()

		record.Operate(trading.Order{
			Side:   trading.BUY,
			Amount: decimal.ONE,
			Price:  decimal.ONE,
		})

		rule := trading.PositionOpenRule{}

		assert.True(t, rule.IsSatisfied(0, record))
	})
}

func TestPositionCostBasis(t *testing.T) {
	position := &trading.Position{}

	assert.Equal(t, decimal.ZERO, position.CostBasis())

	entryOrder := trading.Order{
		Side:   trading.BUY,
		Amount: decimal.New(10),
		Price:  decimal.New(100),
	}
	position.Enter(entryOrder)

	assert.Equal(t, decimal.New(1000), position.CostBasis())
}

func TestPositionExitValue(t *testing.T) {
	position := &trading.Position{}

	assert.Equal(t, decimal.ZERO, position.ExitValue())

	entryOrder := trading.Order{
		Side:   trading.BUY,
		Amount: decimal.New(10),
		Price:  decimal.New(100),
	}
	position.Enter(entryOrder)

	assert.Equal(t, decimal.ZERO, position.ExitValue())

	exitOrder := trading.Order{
		Side:   trading.SELL,
		Amount: decimal.New(10),
		Price:  decimal.New(110),
	}
	position.Exit(exitOrder)

	assert.Equal(t, decimal.New(1100), position.ExitValue())
}
