package trading_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/irfndi/goflux/pkg/decimal"
	"github.com/irfndi/goflux/pkg/trading"
)

func TestDrawdownProtectionRule(t *testing.T) {
	t.Run("returns false when no trades and position is new", func(t *testing.T) {
		record := trading.NewTradingRecord()
		rule := trading.NewDrawdownProtectionRule(0.1)

		assert.False(t, rule.IsSatisfied(0, record))
	})

	t.Run("triggers when drawdown exceeds threshold", func(t *testing.T) {
		record := trading.NewTradingRecord()

		// Create losing trades to simulate drawdown
		record.Operate(trading.Order{
			Side:   trading.BUY,
			Amount: decimal.New(100),
			Price:  decimal.New(100),
		})
		record.Operate(trading.Order{
			Side:   trading.SELL,
			Amount: decimal.New(100),
			Price:  decimal.New(95), // 5% loss
		})

		rule := trading.NewDrawdownProtectionRule(0.03) // 3% threshold

		assert.True(t, rule.IsSatisfied(0, record))
	})
}

func TestMaxLossRule(t *testing.T) {
	t.Run("returns false when no trades", func(t *testing.T) {
		record := trading.NewTradingRecord()
		rule := trading.NewMaxLossRule(0.1)

		assert.False(t, rule.IsSatisfied(0, record))
	})

	t.Run("triggers when max loss exceeded", func(t *testing.T) {
		record := trading.NewTradingRecord()

		// Create losing trades
		record.Operate(trading.Order{
			Side:   trading.BUY,
			Amount: decimal.New(100),
			Price:  decimal.New(100),
		})
		record.Operate(trading.Order{
			Side:   trading.SELL,
			Amount: decimal.New(100),
			Price:  decimal.New(90), // 10% loss
		})

		rule := trading.NewMaxLossRule(0.05) // 5% threshold

		assert.True(t, rule.IsSatisfied(0, record))
	})
}

func TestDailyLossLimitRule(t *testing.T) {
	t.Run("returns false when no trades", func(t *testing.T) {
		record := trading.NewTradingRecord()
		rule := trading.NewDailyLossLimitRule(1000)

		assert.False(t, rule.IsSatisfied(0, record))
	})

	t.Run("triggers when daily loss limit exceeded", func(t *testing.T) {
		record := trading.NewTradingRecord()

		// Create losing trades
		record.Operate(trading.Order{
			Side:   trading.BUY,
			Amount: decimal.New(100),
			Price:  decimal.New(100),
		})
		record.Operate(trading.Order{
			Side:   trading.SELL,
			Amount: decimal.New(100),
			Price:  decimal.New(90), // $1000 loss
		})

		rule := trading.NewDailyLossLimitRule(500) // $500 limit

		assert.True(t, rule.IsSatisfied(0, record))
	})
}

func TestDailyLossLimitRuleUsesLatestTradingDay(t *testing.T) {
	record := trading.NewTradingRecord()
	dayOne := time.Date(2026, time.January, 1, 12, 0, 0, 0, time.UTC)
	dayTwo := dayOne.Add(24 * time.Hour)

	record.Operate(trading.Order{
		Side:          trading.BUY,
		Amount:        decimal.ONE,
		Price:         decimal.New(100),
		ExecutionTime: dayOne,
	})
	record.Operate(trading.Order{
		Side:          trading.SELL,
		Amount:        decimal.ONE,
		Price:         decimal.New(90),
		ExecutionTime: dayOne.Add(time.Hour),
	})
	record.Operate(trading.Order{
		Side:          trading.BUY,
		Amount:        decimal.ONE,
		Price:         decimal.New(100),
		ExecutionTime: dayTwo,
	})
	record.Operate(trading.Order{
		Side:          trading.SELL,
		Amount:        decimal.ONE,
		Price:         decimal.New(90),
		ExecutionTime: dayTwo.Add(time.Hour),
	})

	rule := trading.NewDailyLossLimitRule(15)
	assert.False(t, rule.IsSatisfied(0, record), "losses from prior trading days must not count")
}

func TestConsecutiveLossRule(t *testing.T) {
	t.Run("returns false when no trades", func(t *testing.T) {
		record := trading.NewTradingRecord()
		rule := trading.NewConsecutiveLossRule(3)

		assert.False(t, rule.IsSatisfied(0, record))
	})

}

func TestPositionSizeRiskRule(t *testing.T) {
	t.Run("returns false when position is new", func(t *testing.T) {
		record := trading.NewTradingRecord()
		rule := trading.NewPositionSizeRiskRule(10000)

		assert.False(t, rule.IsSatisfied(0, record))
	})

	t.Run("triggers when position size exceeds limit", func(t *testing.T) {
		record := trading.NewTradingRecord()

		record.Operate(trading.Order{
			Side:   trading.BUY,
			Amount: decimal.New(200),
			Price:  decimal.New(100), // $20,000 position
		})

		rule := trading.NewPositionSizeRiskRule(10000) // $10,000 limit

		assert.True(t, rule.IsSatisfied(0, record))
	})
}

func TestPortfolioExposureRule(t *testing.T) {
	t.Run("returns false when no exposure", func(t *testing.T) {
		record := trading.NewTradingRecord()
		rule := trading.NewPortfolioExposureRule(0.5)

		assert.False(t, rule.IsSatisfied(0, record))
	})

}
