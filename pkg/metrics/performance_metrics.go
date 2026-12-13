package metrics

import (
	"math"

	"github.com/irfndi/goflux/pkg/decimal"
)

type Trade struct {
	Profit    decimal.Decimal
	ProfitPct decimal.Decimal
	Duration  int
	IsWin     bool
}

type EquityPoint struct {
	Equity      decimal.Decimal
	Drawdown    decimal.Decimal
	DrawdownPct decimal.Decimal
}

type PerformanceMetrics struct {
	TotalTrades          int
	WinningTrades        int
	LosingTrades         int
	WinRate              decimal.Decimal
	TotalProfit          decimal.Decimal
	GrossProfit          decimal.Decimal
	GrossLoss            decimal.Decimal
	ProfitFactor         decimal.Decimal
	AverageWin           decimal.Decimal
	AverageLoss          decimal.Decimal
	AverageTrade         decimal.Decimal
	AverageWinPct        decimal.Decimal
	AverageLossPct       decimal.Decimal
	MaxConsecutiveWins   int
	MaxConsecutiveLosses int
	MaxDrawdown          decimal.Decimal
	MaxDrawdownPct       decimal.Decimal
	AvgDrawdown          decimal.Decimal
	AvgDrawdownPct       decimal.Decimal
	RecoveryFactor       decimal.Decimal
	RiskRewardRatio      decimal.Decimal
	CAGR                 decimal.Decimal
	SharpeRatio          decimal.Decimal
	SortinoRatio         decimal.Decimal
	CalmarRatio          decimal.Decimal
	SterlingRatio        decimal.Decimal
	BurkeRatio           decimal.Decimal
	Skewness             decimal.Decimal
	Kurtosis             decimal.Decimal
	FinalEquity          decimal.Decimal
	InitialEquity        decimal.Decimal
	TotalReturn          decimal.Decimal
	TotalReturnPct       decimal.Decimal
	RiskFreeRate         decimal.Decimal
	TradingDays          int
}

func NewPerformanceMetrics() *PerformanceMetrics {
	return &PerformanceMetrics{
		RiskFreeRate: decimal.New(0.02),
	}
}

func (pm *PerformanceMetrics) Calculate(trades []Trade, equityCurve []EquityPoint, initialEquity, finalEquity decimal.Decimal, tradingDays int) {
	pm.InitialEquity = initialEquity
	pm.FinalEquity = finalEquity
	pm.TradingDays = tradingDays
	pm.TotalTrades = 0
	pm.WinningTrades = 0
	pm.LosingTrades = 0
	pm.WinRate = decimal.ZERO
	pm.TotalProfit = decimal.ZERO
	pm.GrossProfit = decimal.ZERO
	pm.GrossLoss = decimal.ZERO
	pm.ProfitFactor = decimal.ZERO
	pm.AverageWin = decimal.ZERO
	pm.AverageLoss = decimal.ZERO
	pm.AverageTrade = decimal.ZERO
	pm.AverageWinPct = decimal.ZERO
	pm.AverageLossPct = decimal.ZERO
	pm.MaxConsecutiveWins = 0
	pm.MaxConsecutiveLosses = 0
	pm.MaxDrawdown = decimal.ZERO
	pm.MaxDrawdownPct = decimal.ZERO
	pm.AvgDrawdown = decimal.ZERO
	pm.AvgDrawdownPct = decimal.ZERO
	pm.RecoveryFactor = decimal.ZERO
	pm.RiskRewardRatio = decimal.ZERO
	pm.CAGR = decimal.ZERO
	pm.SharpeRatio = decimal.ZERO
	pm.SortinoRatio = decimal.ZERO
	pm.CalmarRatio = decimal.ZERO
	pm.SterlingRatio = decimal.ZERO
	pm.BurkeRatio = decimal.ZERO
	pm.Skewness = decimal.ZERO
	pm.Kurtosis = decimal.ZERO
	pm.TotalReturn = decimal.ZERO
	pm.TotalReturnPct = decimal.ZERO

	if len(trades) == 0 {
		return
	}

	pm.TotalTrades = len(trades)

	var consecutiveWins, maxConsecutiveWins int
	var consecutiveLosses, maxConsecutiveLosses int
	totalWinPct := decimal.ZERO
	totalLossPct := decimal.ZERO
	// sumProfitPct accumulates in trade order, exactly as the previous
	// mean-return loop did, so the risk-adjusted metrics can reuse it
	// instead of re-summing.
	sumProfitPct := decimal.ZERO

	for _, trade := range trades {
		sumProfitPct = sumProfitPct.Add(trade.ProfitPct)
		if trade.IsWin {
			pm.WinningTrades++
			pm.GrossProfit = pm.GrossProfit.Add(trade.Profit)
			totalWinPct = totalWinPct.Add(trade.ProfitPct)
			consecutiveWins++
			consecutiveLosses = 0
			if consecutiveWins > maxConsecutiveWins {
				maxConsecutiveWins = consecutiveWins
			}
		} else {
			pm.LosingTrades++
			pm.GrossLoss = pm.GrossLoss.Sub(trade.Profit)
			totalLossPct = totalLossPct.Add(trade.ProfitPct)
			consecutiveLosses++
			consecutiveWins = 0
			if consecutiveLosses > maxConsecutiveLosses {
				maxConsecutiveLosses = consecutiveLosses
			}
		}

		pm.TotalProfit = pm.TotalProfit.Add(trade.Profit)
	}

	pm.MaxConsecutiveWins = maxConsecutiveWins
	pm.MaxConsecutiveLosses = maxConsecutiveLosses

	if pm.WinningTrades > 0 {
		pm.AverageWin = pm.GrossProfit.Div(decimal.New(float64(pm.WinningTrades)))
		pm.AverageWinPct = totalWinPct.Div(decimal.New(float64(pm.WinningTrades)))
	}

	if pm.LosingTrades > 0 {
		pm.AverageLoss = pm.GrossLoss.Div(decimal.New(float64(pm.LosingTrades)))
		pm.AverageLossPct = totalLossPct.Div(decimal.New(float64(pm.LosingTrades)))
	}

	pm.AverageTrade = pm.TotalProfit.Div(decimal.New(float64(pm.TotalTrades)))

	if pm.WinningTrades+pm.LosingTrades > 0 {
		pm.WinRate = decimal.New(float64(pm.WinningTrades)).Div(decimal.New(float64(pm.TotalTrades)))
	}

	if !pm.GrossLoss.IsZero() {
		pm.ProfitFactor = pm.GrossProfit.Div(pm.GrossLoss)
	}

	pm.TotalReturn = finalEquity.Sub(initialEquity)
	if !initialEquity.IsZero() {
		pm.TotalReturnPct = pm.TotalReturn.Div(initialEquity)
	}

	pm.calculateDrawdownMetrics(equityCurve)
	meanReturn := sumProfitPct.Div(decimal.New(float64(pm.TotalTrades)))
	pm.calculateRiskAdjustedMetrics(trades, meanReturn)
}

func (pm *PerformanceMetrics) calculateDrawdownMetrics(equityCurve []EquityPoint) {
	maxDrawdown := decimal.ZERO
	maxDrawdownPct := decimal.ZERO
	totalDrawdown := decimal.ZERO
	totalDrawdownPct := decimal.ZERO
	peak := decimal.ZERO
	// peakAtMaxDrawdown remembers the peak in effect when maxDrawdown was
	// last raised, so MaxDrawdownPct needs one division at the end instead
	// of one per new maximum (identical operands, identical result).
	var peakAtMaxDrawdown decimal.Decimal

	for _, point := range equityCurve {
		if point.Equity.GT(peak) {
			peak = point.Equity
		} else if drawdown := peak.Sub(point.Equity); drawdown.GT(maxDrawdown) {
			// Equity at or below the peak: the only case that can raise the
			// maximum drawdown (drawdown is zero when equity equals peak,
			// which never exceeds a non-negative maximum).
			maxDrawdown = drawdown
			peakAtMaxDrawdown = peak
		}

		totalDrawdown = totalDrawdown.Add(point.Drawdown)
		totalDrawdownPct = totalDrawdownPct.Add(point.DrawdownPct)
	}

	if !maxDrawdown.IsZero() && !peakAtMaxDrawdown.IsZero() {
		maxDrawdownPct = maxDrawdown.Div(peakAtMaxDrawdown)
	}

	pm.MaxDrawdown = maxDrawdown
	pm.MaxDrawdownPct = maxDrawdownPct

	if len(equityCurve) > 0 {
		pm.AvgDrawdown = totalDrawdown.Div(decimal.New(float64(len(equityCurve))))
		pm.AvgDrawdownPct = totalDrawdownPct.Div(decimal.New(float64(len(equityCurve))))
	}

	if !maxDrawdown.IsZero() {
		pm.RecoveryFactor = pm.TotalProfit.Div(maxDrawdown)
	}

	if !pm.AverageLoss.IsZero() && pm.AverageWin.GT(pm.AverageLoss) {
		pm.RiskRewardRatio = pm.AverageWin.Div(pm.AverageLoss)
	}
}

// calculateRiskAdjustedMetrics computes Sharpe, Sortino and the higher
// moments from a single shared set of aggregates. The previous code
// recomputed the mean three times and the standard deviation twice (seven
// passes over the trades); here each accumulator still receives its terms in
// trade order, so every sum is bit-identical to the separate loops.
func (pm *PerformanceMetrics) calculateRiskAdjustedMetrics(trades []Trade, meanReturn decimal.Decimal) {
	if len(trades) == 0 || pm.TradingDays == 0 {
		return
	}

	annualizationFactor := decimal.New(252.0).Div(decimal.New(float64(pm.TradingDays)))

	cagr := pm.calculateCAGR()
	pm.CAGR = cagr

	stdDev, downsideDev := pm.tradeStdAndDownsideDev(trades, meanReturn)

	excessReturn := meanReturn.Sub(pm.RiskFreeRate.Div(decimal.New(365.0)))
	sqrtAnnualization := annualizationFactor.Sqrt()

	pm.SharpeRatio = decimal.ZERO
	if len(trades) >= 2 && !stdDev.IsZero() {
		pm.SharpeRatio = excessReturn.Div(stdDev).Mul(sqrtAnnualization)
	}

	pm.SortinoRatio = decimal.ZERO
	if len(trades) >= 2 && !downsideDev.IsZero() {
		pm.SortinoRatio = excessReturn.Div(downsideDev).Mul(sqrtAnnualization)
	}

	calmar := pm.calculateCalmarRatio(cagr)
	pm.CalmarRatio = calmar

	sterling := pm.calculateSterlingRatio(cagr)
	pm.SterlingRatio = sterling

	burke := pm.calculateBurkeRatio()
	pm.BurkeRatio = burke

	pm.calculateHigherMoments(trades, meanReturn, stdDev)
}

// tradeStdAndDownsideDev computes the sample standard deviation and the
// downside deviation of trade ProfitPcts around mean in one pass, preserving
// the per-accumulator addition order of the two original loops.
func (pm *PerformanceMetrics) tradeStdAndDownsideDev(trades []Trade, mean decimal.Decimal) (stdDev, downsideDev decimal.Decimal) {
	if len(trades) < 2 {
		return decimal.ZERO, decimal.ZERO
	}

	sumSquares := decimal.ZERO
	downsideSumSquares := decimal.ZERO
	nDownside := 0
	for _, trade := range trades {
		diff := trade.ProfitPct.Sub(mean)
		sumSquares = sumSquares.Add(diff.Mul(diff))
		if trade.ProfitPct.LT(mean) {
			downsideDiff := mean.Sub(trade.ProfitPct)
			downsideSumSquares = downsideSumSquares.Add(downsideDiff.Mul(downsideDiff))
			nDownside++
		}
	}

	stdDev = sumSquares.Div(decimal.New(float64(len(trades) - 1))).Sqrt()
	if nDownside < 2 {
		downsideDev = decimal.New(0.0001)
	} else {
		downsideDev = downsideSumSquares.Div(decimal.New(float64(nDownside - 1))).Sqrt()
	}
	return stdDev, downsideDev
}

func (pm *PerformanceMetrics) calculateHigherMoments(trades []Trade, mean, stdDev decimal.Decimal) {
	if len(trades) < 3 {
		return
	}
	if stdDev.IsZero() {
		return
	}

	sumSkewness := decimal.ZERO
	sumKurtosis := decimal.ZERO
	for _, trade := range trades {
		z := trade.ProfitPct.Sub(mean).Div(stdDev)
		// z^2, z^3 = z^2*z and z^4 = z^2*z^2 are the same multiplications
		// Pow(3)/Pow(4) performed, without Pow's exponent loop.
		z2 := z.Mul(z)
		sumSkewness = sumSkewness.Add(z2.Mul(z))
		sumKurtosis = sumKurtosis.Add(z2.Mul(z2))
	}

	n := decimal.New(float64(len(trades)))
	pm.Skewness = sumSkewness.Div(n)
	pm.Kurtosis = sumKurtosis.Div(n).Sub(decimal.New(3))
}

func (pm *PerformanceMetrics) calculateCAGR() decimal.Decimal {
	if pm.InitialEquity.IsZero() || pm.FinalEquity.LT(decimal.ZERO) {
		return decimal.ZERO
	}

	years := decimal.New(float64(pm.TradingDays)).Div(decimal.New(365.0))
	if years.IsZero() {
		return decimal.ZERO
	}

	equityRatio := pm.FinalEquity.Div(pm.InitialEquity)
	exponent := 1.0 / years.Float()
	cagr := decimal.New(math.Pow(equityRatio.Float(), exponent))

	return cagr.Sub(decimal.New(1))
}

func (pm *PerformanceMetrics) calculateCalmarRatio(cagr decimal.Decimal) decimal.Decimal {
	if pm.MaxDrawdown.IsZero() || pm.MaxDrawdownPct.IsZero() {
		return decimal.ZERO
	}

	return cagr.Div(pm.MaxDrawdownPct)
}

func (pm *PerformanceMetrics) calculateSterlingRatio(cagr decimal.Decimal) decimal.Decimal {
	if pm.AvgDrawdownPct.IsZero() {
		return decimal.ZERO
	}

	adjustedDrawdown := pm.AvgDrawdownPct.Mul(decimal.New(1.5))
	if adjustedDrawdown.IsZero() {
		return decimal.ZERO
	}

	return cagr.Div(adjustedDrawdown)
}

func (pm *PerformanceMetrics) calculateBurkeRatio() decimal.Decimal {
	if pm.MaxDrawdown.IsZero() {
		return decimal.ZERO
	}

	drawdownVariance := pm.MaxDrawdown.Pow(2)
	if drawdownVariance.IsZero() {
		return decimal.ZERO
	}

	return pm.TotalProfit.Div(drawdownVariance)
}

func (pm *PerformanceMetrics) String() string {
	return pm.formatMetrics()
}

func (pm *PerformanceMetrics) formatMetrics() string {
	result := "Performance Metrics:\n"
	result += "═══════════════════════════════════════\n"
	result += pm.formatMetric("Total Trades", pm.TotalTradeString())
	result += pm.formatMetric("Win Rate", pm.WinRateFormatted())
	result += pm.formatMetric("Profit Factor", pm.ProfitFactor.String())
	result += pm.formatMetric("Net Profit", pm.TotalProfit.String())
	result += pm.formatMetric("CAGR", pm.CAGR.String())
	result += pm.formatMetric("Sharpe Ratio", pm.SharpeRatio.String())
	result += pm.formatMetric("Sortino Ratio", pm.SortinoRatio.String())
	result += pm.formatMetric("Calmar Ratio", pm.CalmarRatio.String())
	result += pm.formatMetric("Max Drawdown", pm.MaxDrawdown.String())
	result += pm.formatMetric("Recovery Factor", pm.RecoveryFactor.String())
	result += pm.formatMetric("Average Win", pm.AverageWin.String())
	result += pm.formatMetric("Average Loss", pm.AverageLoss.String())
	result += pm.formatMetric("Total Return", pm.TotalReturnPct.String())
	return result
}

func (pm *PerformanceMetrics) formatMetric(name, value string) string {
	return name + ": " + value + "\n"
}

func (pm *PerformanceMetrics) TotalTradeString() string {
	return decimal.New(float64(pm.TotalTrades)).String()
}

func (pm *PerformanceMetrics) WinRateFormatted() string {
	return pm.WinRate.Mul(decimal.New(100)).FormattedString(2) + "%"
}
