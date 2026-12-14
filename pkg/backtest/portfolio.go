package backtest

import (
	"github.com/irfndi/goflux/pkg/decimal"
	"github.com/irfndi/goflux/pkg/indicators"
	"github.com/irfndi/goflux/pkg/series"
)

// PortfolioSimulator simulates a portfolio based on signals
type PortfolioSimulator struct {
	InitialCapital decimal.Decimal
	Fees           decimal.Decimal
	Slippage       decimal.Decimal
}

// NewPortfolioSimulator returns a new PortfolioSimulator
func NewPortfolioSimulator(initialCapital, fees, slippage float64) *PortfolioSimulator {
	return &PortfolioSimulator{
		InitialCapital: decimal.New(initialCapital),
		Fees:           decimal.New(fees),
		Slippage:       decimal.New(slippage),
	}
}

// SimulateLongOnly simulates a long-only portfolio based on buy/sell signals
func (ps *PortfolioSimulator) SimulateLongOnly(s *series.TimeSeries, signals []int) BacktestResult {
	if ps == nil || s == nil || s.Length() == 0 {
		initial := decimal.ZERO
		if ps != nil {
			initial = ps.InitialCapital
		}
		return BacktestResult{InitialCapital: initial, FinalEquity: initial}
	}
	// Implementation of vectorized-like simulation in Go
	// signals: 1 = buy, -1 = sell, 0 = neutral

	equity := ps.InitialCapital
	position := decimal.ZERO
	trades := make([]Trade, 0)
	// Read the candle slice directly (as Backtester.Run does): the series is
	// not modified concurrently during simulation, so per-bar GetCandle /
	// Length read locks are pure overhead.
	candles := s.Candles
	n := len(candles)
	equityCurve := make([]decimal.Decimal, n)
	numSignals := len(signals)

	// Hoisted constants: Decimal values are immutable, so these are identical
	// to recomputing them at every buy/sell.
	buyFactor := decimal.ONE.Add(ps.Slippage)
	sellFactor := decimal.ONE.Sub(ps.Slippage)

	entryIndex := -1
	entryPrice := decimal.ZERO
	// entryPrice*position, cached at buy time (position is fixed while open).
	entryCost := decimal.ZERO

	for i := 0; i < n; i++ {
		price := candles[i].ClosePrice
		signal := 0
		if i < numSignals {
			signal = signals[i]
		}

		if position.IsZero() && signal == indicators.SignalBuy {
			// Buy
			entryPrice = price.Mul(buyFactor)
			position = equity.Div(entryPrice)
			entryCost = entryPrice.Mul(position)
			// Apply fees
			fee := equity.Mul(ps.Fees)
			equity = equity.Sub(fee)
			entryIndex = i
		} else if position.IsPositive() && signal == indicators.SignalSell {
			// Sell
			exitPrice := price.Mul(sellFactor)
			profit := exitPrice.Sub(entryPrice).Mul(position)
			fee := exitPrice.Mul(position).Mul(ps.Fees)
			profit = profit.Sub(fee)

			trades = append(trades, Trade{
				EntryTime:     entryIndex,
				EntryPrice:    entryPrice,
				ExitTime:      i,
				ExitPrice:     exitPrice,
				Direction:     "long",
				Quantity:      position,
				Profit:        profit,
				ProfitPercent: profit.Div(entryCost),
				Duration:      i - entryIndex,
			})

			equity = equity.Add(profit)
			position = decimal.ZERO
		}

		if position.IsPositive() {
			equityCurve[i] = equity.Add(price.Sub(entryPrice).Mul(position))
		} else {
			equityCurve[i] = equity
		}
	}

	if position.IsPositive() {
		lastIndex := n - 1
		lastPrice := candles[lastIndex].ClosePrice
		exitPrice := lastPrice.Mul(sellFactor)
		profit := exitPrice.Sub(entryPrice).Mul(position)
		fee := exitPrice.Mul(position).Mul(ps.Fees)
		profit = profit.Sub(fee)
		trades = append(trades, Trade{
			EntryTime: entryIndex, EntryPrice: entryPrice,
			ExitTime: lastIndex, ExitPrice: exitPrice,
			Direction: "long", Quantity: position, Profit: profit,
			ProfitPercent: profit.Div(entryCost), Duration: lastIndex - entryIndex,
		})
		equity = equity.Add(profit)
		equityCurve[lastIndex] = equity
	}

	// Finalize results
	bt := &Backtester{series: s}
	result := bt.calculateResults(trades, equityCurve, ps.InitialCapital, equity)
	return result
}
