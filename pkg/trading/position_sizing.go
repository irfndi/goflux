package trading

import (
	"github.com/irfndi/goflux/pkg/decimal"
)

type PositionSizer interface {
	CalculateSize(config PositionSizingConfig) decimal.Decimal
}

type PositionSizingConfig struct {
	Capital      decimal.Decimal
	CurrentPrice decimal.Decimal
	StopLoss     decimal.Decimal
	RiskPerTrade decimal.Decimal
	ATR          decimal.Decimal
	Volatility   decimal.Decimal
	WinRate      decimal.Decimal
	AvgWin       decimal.Decimal
	AvgLoss      decimal.Decimal
}

func NewFixedFractionalSizer(fraction float64) PositionSizer {
	return &fixedFractionalSizer{fraction: decimal.New(fraction)}
}

type fixedFractionalSizer struct {
	fraction decimal.Decimal
}

func (ffs *fixedFractionalSizer) CalculateSize(config PositionSizingConfig) decimal.Decimal {
	if config.Capital.IsZero() {
		return decimal.ZERO
	}
	return config.Capital.Mul(ffs.fraction).Div(config.CurrentPrice)
}

func NewFixedAmountSizer(amount float64) PositionSizer {
	return &fixedAmountSizer{amount: decimal.New(amount)}
}

type fixedAmountSizer struct {
	amount decimal.Decimal
}

func (fas *fixedAmountSizer) CalculateSize(config PositionSizingConfig) decimal.Decimal {
	return fas.amount
}

func NewKellyCriterionSizer() PositionSizer {
	return &kellyCriterionSizer{}
}

type kellyCriterionSizer struct{}

// Precomputed constants: decimal.New is cheap, but these are evaluated on
// every CalculateSize call in the sizers below.
var (
	kellyMaxFraction         = decimal.New(0.5)
	volatilityRiskFraction   = decimal.New(0.01)
	volatilityMaxFraction    = decimal.New(0.2)
	riskBasedMaxFraction     = decimal.New(0.25)
	canonicalVolatilitySizer = &volatilityBasedSizer{multiplier: decimal.New(2.0)}
	canonicalRiskBasedSizer  = &riskBasedSizer{}
	canonicalFixedFractional = &fixedFractionalSizer{fraction: decimal.New(0.02)}
)

func (kcs *kellyCriterionSizer) CalculateSize(config PositionSizingConfig) decimal.Decimal {
	if config.WinRate.IsZero() {
		return decimal.ZERO
	}

	winRate := config.WinRate
	lossRate := decimal.ONE.Sub(winRate)

	avgWin := config.AvgWin
	avgLoss := config.AvgLoss
	if avgLoss.IsZero() {
		return decimal.ZERO
	}

	winLossRatio := avgWin.Div(avgLoss)

	numerator := winRate.Mul(winLossRatio).Sub(lossRate)
	kellyFraction := numerator.Div(winLossRatio)

	if kellyFraction.IsNegative() {
		return decimal.ZERO
	}

	if kellyFraction.GT(kellyMaxFraction) {
		kellyFraction = kellyMaxFraction
	}

	return kellyFraction.Mul(config.Capital).Div(config.CurrentPrice)
}

func NewVolatilityBasedSizer(multiplier float64) PositionSizer {
	return &volatilityBasedSizer{multiplier: decimal.New(multiplier)}
}

type volatilityBasedSizer struct {
	multiplier decimal.Decimal
}

func (vbs *volatilityBasedSizer) CalculateSize(config PositionSizingConfig) decimal.Decimal {
	if config.Volatility.IsZero() || config.CurrentPrice.IsZero() {
		return decimal.ZERO
	}

	atrPercent := config.ATR.Div(config.CurrentPrice)
	atrStopLoss := config.CurrentPrice.Sub(config.CurrentPrice.Mul(atrPercent.Mul(vbs.multiplier)))

	stopLoss := config.StopLoss
	if stopLoss.IsZero() {
		stopLoss = atrStopLoss
	}
	if stopLoss.IsZero() {
		return decimal.ZERO
	}

	riskAmount := config.Capital.Mul(volatilityRiskFraction)
	riskPerShare := config.CurrentPrice.Sub(stopLoss)

	if riskPerShare.IsZero() || riskPerShare.IsNegative() {
		return decimal.ZERO
	}

	size := riskAmount.Div(riskPerShare)

	maxSize := config.Capital.Mul(volatilityMaxFraction).Div(config.CurrentPrice)
	if size.GT(maxSize) {
		size = maxSize
	}

	return size
}

func NewRiskBasedSizer() PositionSizer {
	return &riskBasedSizer{}
}

type riskBasedSizer struct{}

func (rbs *riskBasedSizer) CalculateSize(config PositionSizingConfig) decimal.Decimal {
	if config.RiskPerTrade.IsZero() || config.StopLoss.IsZero() || config.CurrentPrice.IsZero() {
		return decimal.ZERO
	}

	riskAmount := config.Capital.Mul(config.RiskPerTrade)
	riskPerShare := config.CurrentPrice.Sub(config.StopLoss)

	if riskPerShare.IsZero() || riskPerShare.IsNegative() {
		return decimal.ZERO
	}

	size := riskAmount.Div(riskPerShare)

	maxSize := config.Capital.Mul(riskBasedMaxFraction).Div(config.CurrentPrice)
	if size.GT(maxSize) {
		size = maxSize
	}

	return size
}

func NewCanonicalSizer() PositionSizer {
	return &canonicalSizer{}
}

type canonicalSizer struct{}

func (cs *canonicalSizer) CalculateSize(config PositionSizingConfig) decimal.Decimal {
	// The sub-sizers are stateless, so shared package instances are safe
	// and avoid allocating three sizers per call.
	if !config.ATR.IsZero() && !config.Volatility.IsZero() {
		size := canonicalVolatilitySizer.CalculateSize(config)
		if !size.IsZero() {
			return size
		}
	}

	if !config.RiskPerTrade.IsZero() {
		size := canonicalRiskBasedSizer.CalculateSize(config)
		if !size.IsZero() {
			return size
		}
	}

	return canonicalFixedFractional.CalculateSize(config)
}
