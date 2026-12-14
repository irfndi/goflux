package trading

import (
	"sync"
	"time"

	"github.com/irfndi/goflux/pkg/decimal"
)

// tradeScanState caches the leading trades already folded into a risk
// rule's aggregate (balance/peak or total PnL), so repeated per-bar checks
// only process trades appended since the last call instead of rescanning
// the whole history. The processed prefix is revalidated by trade and
// order pointer identity on every call, so replacing, reordering or
// shortening record.Trades, switching records, or replacing a position's
// entry/exit order forces a rebuild from scratch. It assumes, as
// TradingRecord.Operate guarantees, that a closed trade recorded in
// record.Trades is not mutated in place afterwards.
type tradeFingerprint struct {
	trade *Position
	entry *Order
	exit  *Order
}

type tradeScanState struct {
	mu           sync.Mutex
	record       *TradingRecord
	capital      decimal.Decimal
	processed    int
	fingerprints []tradeFingerprint
	balance      decimal.Decimal
	peak         decimal.Decimal
	totalPL      decimal.Decimal
}

func (s *tradeScanState) resetProcessed() {
	s.processed = 0
	s.fingerprints = s.fingerprints[:0]
}

// prefixValid reports whether the first s.processed trades still match the
// fingerprints taken when they were processed. Callers hold s.mu.
func (s *tradeScanState) prefixValid(trades []*Position) bool {
	if s.processed > len(trades) || len(s.fingerprints) != s.processed {
		return false
	}
	for i := 0; i < s.processed; i++ {
		trade := trades[i]
		if trade == nil {
			return false
		}
		fp := s.fingerprints[i]
		if trade != fp.trade || trade.entryOrder != fp.entry || trade.exitOrder != fp.exit {
			return false
		}
	}
	return true
}

func (s *tradeScanState) remember(trade *Position) {
	s.fingerprints = append(s.fingerprints, tradeFingerprint{
		trade: trade,
		entry: trade.entryOrder,
		exit:  trade.exitOrder,
	})
}

type DrawdownProtectionRule struct {
	MaxDrawdownPct decimal.Decimal
	InitialCapital decimal.Decimal
	state          *tradeScanState
}

func NewDrawdownProtectionRule(maxDrawdownPct float64) Rule {
	return &DrawdownProtectionRule{
		MaxDrawdownPct: decimal.New(maxDrawdownPct),
		InitialCapital: decimal.New(10000),
		state:          &tradeScanState{},
	}
}

func NewDrawdownProtectionRuleWithCapital(maxDrawdownPct float64, initialCapital float64) Rule {
	return &DrawdownProtectionRule{
		MaxDrawdownPct: decimal.New(maxDrawdownPct),
		InitialCapital: decimal.New(initialCapital),
		state:          &tradeScanState{},
	}
}

func (dpr *DrawdownProtectionRule) IsSatisfied(index int, record *TradingRecord) bool {
	if len(record.Trades) == 0 && record.CurrentPosition().IsNew() {
		return false
	}

	peakBalance := dpr.InitialCapital
	currentBalance := dpr.InitialCapital

	if dpr.state != nil {
		st := dpr.state
		st.mu.Lock()
		defer st.mu.Unlock()
		if st.record != record || st.capital.Cmp(dpr.InitialCapital) != 0 || !st.prefixValid(record.Trades) {
			st.resetProcessed()
			st.record = record
			st.capital = dpr.InitialCapital
			st.balance = dpr.InitialCapital
			st.peak = dpr.InitialCapital
		}
		for i := st.processed; i < len(record.Trades); i++ {
			trade := record.Trades[i]
			st.remember(trade)
			st.processed++
			if trade.IsClosed() {
				st.balance = st.balance.Add(positionPnL(trade))
				if st.balance.GT(st.peak) {
					st.peak = st.balance
				}
			}
		}
		peakBalance = st.peak
		currentBalance = st.balance
	} else {
		for _, trade := range record.Trades {
			if trade.IsClosed() {
				pnl := positionPnL(trade)
				currentBalance = currentBalance.Add(pnl)
				if currentBalance.GT(peakBalance) {
					peakBalance = currentBalance
				}
			}
		}
	}

	drawdown := peakBalance.Sub(currentBalance)
	if peakBalance.IsZero() {
		return false
	}

	drawdownPct := drawdown.Div(peakBalance)
	return drawdownPct.GTE(dpr.MaxDrawdownPct)
}

type MaxLossRule struct {
	MaxLossPct     decimal.Decimal
	InitialCapital decimal.Decimal
	state          *tradeScanState
}

func NewMaxLossRule(maxLossPct float64) Rule {
	return MaxLossRule{
		MaxLossPct:     decimal.New(maxLossPct),
		InitialCapital: decimal.New(10000),
		state:          &tradeScanState{},
	}
}

func NewMaxLossRuleWithCapital(maxLossPct float64, initialCapital float64) Rule {
	return MaxLossRule{
		MaxLossPct:     decimal.New(maxLossPct),
		InitialCapital: decimal.New(initialCapital),
		state:          &tradeScanState{},
	}
}

func (mlr MaxLossRule) IsSatisfied(index int, record *TradingRecord) bool {
	if record.CurrentPosition().IsNew() && len(record.Trades) == 0 {
		return false
	}

	var totalPL decimal.Decimal
	if mlr.state != nil {
		st := mlr.state
		st.mu.Lock()
		defer st.mu.Unlock()
		if st.record != record || !st.prefixValid(record.Trades) {
			st.resetProcessed()
			st.record = record
			st.totalPL = decimal.ZERO
		}
		for i := st.processed; i < len(record.Trades); i++ {
			trade := record.Trades[i]
			st.remember(trade)
			st.processed++
			if trade.IsClosed() {
				st.totalPL = st.totalPL.Add(positionPnL(trade))
			}
		}
		totalPL = st.totalPL
	} else {
		for _, trade := range record.Trades {
			if trade.IsClosed() {
				pnl := positionPnL(trade)
				totalPL = totalPL.Add(pnl)
			}
		}
	}

	maxAllowedLoss := mlr.InitialCapital.Mul(mlr.MaxLossPct)
	currentLoss := mlr.InitialCapital.Sub(mlr.InitialCapital.Add(totalPL))

	return currentLoss.GTE(maxAllowedLoss)
}

type DailyLossLimitRule struct {
	MaxDailyLoss decimal.Decimal
	DailyPnL     decimal.Decimal
	SessionStart decimal.Decimal
}

func NewDailyLossLimitRule(maxDailyLoss float64) Rule {
	return DailyLossLimitRule{
		MaxDailyLoss: decimal.New(maxDailyLoss),
		DailyPnL:     decimal.ZERO,
		SessionStart: decimal.New(10000),
	}
}

func (dllr DailyLossLimitRule) IsSatisfied(index int, record *TradingRecord) bool {
	if record == nil || len(record.Trades) == 0 {
		return false
	}

	// Single pass maintaining the PnL of the latest-exit day seen so far:
	// a trade on a later day than every previous exit resets the running
	// sum, a trade on the current latest day adds to it, and a trade on
	// any earlier day is ignored (it can never become the latest day).
	// Zero exit times count only while no timed exit has been seen,
	// matching the two-pass semantics (all-zero exits: every closed
	// trade counts; otherwise zero-exit trades are excluded).
	var latestExit time.Time
	var sessionPL decimal.Decimal
	for _, trade := range record.Trades {
		if trade == nil || !trade.IsClosed() {
			continue
		}
		exitTime := trade.ExitOrder().ExecutionTime
		if exitTime.IsZero() {
			if latestExit.IsZero() {
				sessionPL = sessionPL.Add(positionPnL(trade))
			}
			continue
		}
		if latestExit.IsZero() || exitTime.After(latestExit) {
			if latestExit.IsZero() || !sameCalendarDay(exitTime, latestExit) {
				sessionPL = positionPnL(trade)
			} else {
				sessionPL = sessionPL.Add(positionPnL(trade))
			}
			latestExit = exitTime
			continue
		}
		if sameCalendarDay(exitTime, latestExit) {
			sessionPL = sessionPL.Add(positionPnL(trade))
		}
	}

	return sessionPL.LTE(dllr.MaxDailyLoss.Neg())
}

func sameCalendarDay(a, b time.Time) bool {
	ay, am, ad := a.Date()
	by, bm, bd := b.Date()
	return ay == by && am == bm && ad == bd
}

func positionPnL(position *Position) decimal.Decimal {
	if position == nil {
		return decimal.ZERO
	}
	if position.IsShort() {
		return position.CostBasis().Sub(position.ExitValue())
	}
	return position.ExitValue().Sub(position.CostBasis())
}

type ConsecutiveLossRule struct {
	MaxConsecutiveLosses int
}

func NewConsecutiveLossRule(maxConsecutiveLosses int) Rule {
	return &ConsecutiveLossRule{
		MaxConsecutiveLosses: maxConsecutiveLosses,
	}
}

func (clr *ConsecutiveLossRule) IsSatisfied(index int, record *TradingRecord) bool {
	if len(record.Trades) == 0 {
		return false
	}

	consecutive := 0
	for i := len(record.Trades) - 1; i >= 0; i-- {
		trade := record.Trades[i]
		if !trade.IsClosed() {
			continue
		}

		var pnl decimal.Decimal
		if trade.IsLong() {
			pnl = trade.ExitValue().Sub(trade.CostBasis())
		} else {
			pnl = trade.CostBasis().Sub(trade.ExitValue())
		}

		if pnl.LT(decimal.ZERO) {
			consecutive++
			if consecutive >= clr.MaxConsecutiveLosses {
				return true
			}
		} else {
			break
		}
	}

	return false
}

type PositionSizeRiskRule struct {
	MaxPositionSize decimal.Decimal
	CurrentSize     decimal.Decimal
}

func NewPositionSizeRiskRule(maxPositionSize float64) Rule {
	return PositionSizeRiskRule{
		MaxPositionSize: decimal.New(maxPositionSize),
		CurrentSize:     decimal.ZERO,
	}
}

func (psrr PositionSizeRiskRule) IsSatisfied(index int, record *TradingRecord) bool {
	if record.CurrentPosition().IsNew() {
		return false
	}

	psrr.CurrentSize = record.CurrentPosition().CostBasis()
	return psrr.CurrentSize.GT(psrr.MaxPositionSize)
}

type PortfolioExposureRule struct {
	MaxExposure decimal.Decimal
	TotalValue  decimal.Decimal
}

func NewPortfolioExposureRule(maxExposure float64) Rule {
	return PortfolioExposureRule{
		MaxExposure: decimal.New(maxExposure),
		TotalValue:  decimal.New(10000),
	}
}

func (per PortfolioExposureRule) IsSatisfied(index int, record *TradingRecord) bool {
	var totalExposure decimal.Decimal
	if record.CurrentPosition().IsOpen() {
		totalExposure = totalExposure.Add(record.CurrentPosition().CostBasis())
	}
	for _, trade := range record.Trades {
		if trade.IsOpen() {
			totalExposure = totalExposure.Add(trade.CostBasis())
		}
	}

	exposurePct := totalExposure.Div(per.TotalValue)
	return exposurePct.GTE(per.MaxExposure)
}

func (mlr *MaxLossRule) Reset() {
	mlr.InitialCapital = decimal.New(10000)
	if mlr.state != nil {
		mlr.state.mu.Lock()
		mlr.state.resetProcessed()
		mlr.state.record = nil
		mlr.state.totalPL = decimal.ZERO
		mlr.state.mu.Unlock()
	}
}
