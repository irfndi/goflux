package analysis

import (
	"io"
	"strings"
	"time"

	"github.com/irfndi/goflux/pkg/decimal"
	"github.com/irfndi/goflux/pkg/series"
	"github.com/irfndi/goflux/pkg/trading"
)

// Analysis is an interface that describes a methodology for taking a trading.TradingRecord as input,
// and giving back some float value that describes it's performance with respect to that methodology.
type Analysis interface {
	Analyze(*trading.TradingRecord) float64
}

// TotalProfitAnalysis analyzes the trading record for total profit.
type TotalProfitAnalysis struct{}

// Analyze analyzes the trading record for total profit.
func (tps TotalProfitAnalysis) Analyze(record *trading.TradingRecord) float64 {
	totalProfit := decimal.New(0)
	for _, trade := range record.Trades {
		if trade.IsClosed() {

			costBasis := trade.CostBasis()
			exitValue := trade.ExitValue()

			if trade.IsLong() {
				totalProfit = totalProfit.Add(exitValue.Sub(costBasis))
			} else if trade.IsShort() {
				totalProfit = totalProfit.Sub(exitValue.Sub(costBasis))
			}

		}
	}

	return totalProfit.Float()
}

// PercentGainAnalysis analyzes the trading record for the percentage profit gained relative to start
type PercentGainAnalysis struct{}

// Analyze analyzes the trading record for the percentage profit gained relative to start
func (pga PercentGainAnalysis) Analyze(record *trading.TradingRecord) float64 {
	if len(record.Trades) > 0 && record.Trades[0].IsClosed() {
		return (record.Trades[len(record.Trades)-1].ExitValue().Div(record.Trades[0].CostBasis())).Sub(decimal.New(1)).Float()
	}

	return 0
}

// NumTradesAnalysis analyzes the trading record for the number of trades executed
type NumTradesAnalysis string

// Analyze analyzes the trading record for the number of trades executed
func (nta NumTradesAnalysis) Analyze(record *trading.TradingRecord) float64 {
	return float64(len(record.Trades))
}

// LogTradesAnalysis is a wrapper around an io.Writer, which logs every trade executed to that writer
type LogTradesAnalysis struct {
	io.Writer
}

// Analyze logs trades to provided io.Writer
func (lta LogTradesAnalysis) Analyze(record *trading.TradingRecord) float64 {
	// Build each trade's three lines in a reused strings.Builder and write
	// them in one call: the emitted bytes are identical to the previous
	// per-line fmt.Fprintf calls, without their per-call formatting
	// allocations.
	var sb strings.Builder
	for _, trade := range record.Trades {
		if !trade.IsClosed() {
			continue
		}
		entry := trade.EntranceOrder()
		exit := trade.ExitOrder()

		entrySide := "buy"
		if entry.Side == trading.SELL {
			entrySide = "sell"
		}
		exitSide := "sell"
		if exit.Side == trading.BUY {
			exitSide = "buy"
		}

		sb.Reset()
		sb.WriteString(entry.ExecutionTime.UTC().Format(time.RFC822))
		sb.WriteString(" - enter with ")
		sb.WriteString(entrySide)
		sb.WriteByte(' ')
		sb.WriteString(entry.Security)
		sb.WriteString(" (")
		sb.WriteString(entry.Amount.String())
		sb.WriteString(" @ $")
		sb.WriteString(entry.Price.String())
		sb.WriteString(")\n")

		sb.WriteString(exit.ExecutionTime.UTC().Format(time.RFC822))
		sb.WriteString(" - exit with ")
		sb.WriteString(exitSide)
		sb.WriteByte(' ')
		sb.WriteString(exit.Security)
		sb.WriteString(" (")
		sb.WriteString(exit.Amount.String())
		sb.WriteString(" @ $")
		sb.WriteString(exit.Price.String())
		sb.WriteString(")\n")

		var profit decimal.Decimal
		if trade.IsLong() {
			profit = trade.ExitValue().Sub(trade.CostBasis())
		} else if trade.IsShort() {
			profit = trade.CostBasis().Sub(trade.ExitValue())
		}
		sb.WriteString("Profit: $")
		sb.WriteString(profit.String())
		sb.WriteByte('\n')

		_, _ = io.WriteString(lta.Writer, sb.String())
	}
	return 0.0
}

// PeriodProfitAnalysis analyzes the trading record for the average profit based on the time period provided.
// i.e., if the trading record spans a year of trading, and PeriodProfitAnalysis wraps one month, Analyze will return
// the total profit for the whole time period divided by 12.
type PeriodProfitAnalysis struct {
	Period time.Duration
}

// Analyze returns the average profit for the trading record based on the given duration
func (ppa PeriodProfitAnalysis) Analyze(record *trading.TradingRecord) float64 {
	if len(record.Trades) == 0 || ppa.Period <= 0 {
		return 0
	}

	var tp TotalProfitAnalysis
	totalProfit := tp.Analyze(record)

	var lastClosed *trading.Position
	for i := len(record.Trades) - 1; i >= 0; i-- {
		if record.Trades[i].IsClosed() {
			lastClosed = record.Trades[i]
			break
		}
	}
	if lastClosed == nil {
		return 0
	}

	span := lastClosed.ExitOrder().ExecutionTime.Sub(record.Trades[0].EntranceOrder().ExecutionTime)
	periods := span / ppa.Period
	if periods <= 0 {
		return 0
	}
	return totalProfit / float64(periods)
}

// ProfitableTradesAnalysis analyzes the trading record for the number of profitable trades
type ProfitableTradesAnalysis struct{}

// Analyze returns the number of profitable trades in a trading record
func (pta ProfitableTradesAnalysis) Analyze(record *trading.TradingRecord) float64 {
	var profitableTrades int
	for _, trade := range record.Trades {
		if trade.IsClosed() {
			costBasis := trade.CostBasis()
			exitValue := trade.ExitValue()

			// Profit > 0 without materializing the difference: long profit
			// is exit-cost, short profit is cost-exit.
			if trade.IsLong() {
				if exitValue.GT(costBasis) {
					profitableTrades++
				}
			} else if trade.IsShort() {
				if costBasis.GT(exitValue) {
					profitableTrades++
				}
			}
		}
	}

	return float64(profitableTrades)
}

// AverageProfitAnalysis returns the average profit for the trading record. Average profit is represented as the total
// profit divided by the number of trades executed.
type AverageProfitAnalysis struct{}

// Analyze returns the average profit of the trading record
func (apa AverageProfitAnalysis) Analyze(record *trading.TradingRecord) float64 {
	if len(record.Trades) == 0 {
		return 0
	}

	var tp TotalProfitAnalysis
	totalProft := tp.Analyze(record)

	return totalProft / float64(len(record.Trades))
}

// BuyAndHoldAnalysis returns the profit based on a hypothetical where a purchase order was made on the first period available
// and held until the date on the last trade of the trading record. It's useful for comparing the performance of your strategy
// against a simple long position.
type BuyAndHoldAnalysis struct {
	TimeSeries    *series.TimeSeries
	StartingMoney float64
}

// Analyze returns the profit based on a simple buy and hold strategy
func (baha BuyAndHoldAnalysis) Analyze(record *trading.TradingRecord) float64 {
	if len(record.Trades) == 0 {
		return 0
	}

	// Same arithmetic the previous Position-based computation performed
	// (amount bought at the first close, sold at the last close), without
	// constructing the intermediate orders and position.
	firstClose := baha.TimeSeries.Candles[0].ClosePrice
	lastClose := baha.TimeSeries.Candles[len(baha.TimeSeries.Candles)-1].ClosePrice
	amount := decimal.New(baha.StartingMoney).Div(firstClose)

	return amount.Mul(lastClose).Sub(amount.Mul(firstClose)).Float()
}
