package trading

import (
	"sync"

	"github.com/irfndi/goflux/pkg/indicators"
)

// NewCrossUpIndicatorRule returns a new rule that is satisfied when the lower indicator has crossed above the upper
// indicator.
func NewCrossUpIndicatorRule(upper, lower indicators.Indicator) Rule {
	return &crossRule{
		upper: upper,
		lower: lower,
		cmp:   1,
	}
}

// NewCrossDownIndicatorRule returns a new rule that is satisfied when the upper indicator has crossed below the lower
// indicator.
func NewCrossDownIndicatorRule(upper, lower indicators.Indicator) Rule {
	return &crossRule{
		upper: lower,
		lower: upper,
		cmp:   -1,
	}
}

// crossRule is satisfied at index i iff cmp(i) is 0 or the desired direction
// and some earlier bar had cmp 0 or the opposite direction (i.e. a cross
// happened at or before i). For the sequential access pattern used by
// backtests the rule maintains that history incrementally, making each
// check O(1) instead of rescanning backwards to the start of the current
// regime on every bar. Non-sequential accesses re-anchor with one scan and
// remain correct for arbitrary call patterns.
type crossRule struct {
	upper indicators.Indicator
	lower indicators.Indicator
	cmp   int

	mu                 sync.Mutex
	has                bool
	lastIndex          int
	lastResult         bool
	seenOppositeOrZero bool // exists j <= lastIndex with cmp(j) == 0 or cmp(j) == -cmp
}

func (cr *crossRule) comparison(index int) int {
	return cr.lower.Calculate(index).Cmp(cr.upper.Calculate(index))
}

func (cr *crossRule) IsSatisfied(index int, record *TradingRecord) bool {
	if index == 0 {
		return false
	}

	cr.mu.Lock()
	defer cr.mu.Unlock()

	if cr.has && index == cr.lastIndex {
		return cr.lastResult
	}

	if cr.has && index > cr.lastIndex {
		// Advance through the gap bar by bar. Strategy wrappers only
		// evaluate a rule while in the matching position state, so gaps
		// are routine; advancing incrementally keeps the total work over
		// a backtest O(n) instead of rescanning history per gap.
		result := false
		for j := cr.lastIndex + 1; j <= index; j++ {
			cmpNow := cr.comparison(j)
			result = (cmpNow == 0 || cmpNow == cr.cmp) && (cmpNow == 0 || cr.seenOppositeOrZero)
			if cmpNow == 0 || cmpNow == -cr.cmp {
				cr.seenOppositeOrZero = true
			}
		}
		cr.lastIndex = index
		cr.lastResult = result
		return result
	}

	// Anchor: one forward scan to establish the state at index. Scanning
	// ascending matches the sequential state of the underlying indicators,
	// so each step is O(1) amortized, and it stops at the first qualifying
	// bar.
	seenBefore := false
	for j := 0; j < index; j++ {
		cj := cr.comparison(j)
		if cj == 0 || cj == -cr.cmp {
			seenBefore = true
			break
		}
	}
	cmpNow := cr.comparison(index)
	result := (cmpNow == 0 || cmpNow == cr.cmp) && (cmpNow == 0 || seenBefore)

	cr.seenOppositeOrZero = seenBefore || cmpNow == 0 || cmpNow == -cr.cmp
	cr.has = true
	cr.lastIndex = index
	cr.lastResult = result
	return result
}
