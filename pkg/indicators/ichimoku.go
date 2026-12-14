package indicators

import (
	"sync"

	"github.com/irfndi/goflux/pkg/decimal"
	"github.com/irfndi/goflux/pkg/series"
)

type IchimokuIndicator interface {
	Indicator
	TenkanSen(index int) decimal.Decimal
	KijunSen(index int) decimal.Decimal
	SenkouSpanA(index int) decimal.Decimal
	SenkouSpanB(index int) decimal.Decimal
	ChikouSpan(index int) decimal.Decimal
	Cloud(index int) IchimokuCloudResult
}

type ichimokuIndicator struct {
	series   *series.TimeSeries
	high     Indicator
	low      Indicator
	close    Indicator
	period9  int
	period26 int
	period52 int

	// Deque-based (highest high, lowest low) pairs per period, so all
	// three lines are O(1) amortized per index on sequential scans.
	tenkanHigh, tenkanLow Indicator
	kijunHigh, kijunLow   Indicator
	spanBHigh, spanBLow   Indicator

	mu sync.Mutex

	// served[slot] records the last index answered via the cold
	// single-shot path per period pair (0=tenkan, 1=kijun, 2=spanB), so a
	// sequential continuation switches to the deque path instead of
	// rescanning the range on every bar.
	served [3]ichimokuServed
}

type ichimokuServed struct {
	index int
	valid bool
}

// donchianCold reports whether a donchian band indicator has not yet
// computed any value (its deque holds no state). Callers must hold the
// owning composite indicator's mutex; the band instances are private to
// the composite, so this peek cannot race with external calls.
func donchianCold(ind Indicator) bool {
	switch d := ind.(type) {
	case *donchianUpperBand:
		return !d.has
	case *donchianLowerBand:
		return !d.has
	}
	return false
}

func NewIchimokuIndicator(s *series.TimeSeries) IchimokuIndicator {
	// The donchian pairs are created lazily on first sequential use
	// (see calculateHighestHighLowestLow): constructing six band
	// indicators eagerly would dominate single-shot queries.
	return &ichimokuIndicator{
		series:   s,
		high:     NewHighPriceIndicator(s),
		low:      NewLowPriceIndicator(s),
		close:    NewClosePriceIndicator(s),
		period9:  9,
		period26: 26,
		period52: 52,
	}
}

func (i *ichimokuIndicator) pairFor(slot int) (high, low Indicator) {
	switch slot {
	case 0:
		return i.tenkanHigh, i.tenkanLow
	case 1:
		return i.kijunHigh, i.kijunLow
	case 2:
		return i.spanBHigh, i.spanBLow
	}
	return nil, nil
}

func (i *ichimokuIndicator) setPair(slot int, high, low Indicator) {
	switch slot {
	case 0:
		i.tenkanHigh, i.tenkanLow = high, low
	case 1:
		i.kijunHigh, i.kijunLow = high, low
	case 2:
		i.spanBHigh, i.spanBLow = high, low
	}
}

func (i *ichimokuIndicator) Calculate(index int) decimal.Decimal {
	return i.calculateTenkanSen(index)
}

func (i *ichimokuIndicator) TenkanSen(index int) decimal.Decimal {
	return i.calculateTenkanSen(index)
}

func (i *ichimokuIndicator) KijunSen(index int) decimal.Decimal {
	return i.calculateKijunSen(index)
}

func (i *ichimokuIndicator) SenkouSpanA(index int) decimal.Decimal {
	return i.calculateSenkouSpanA(index)
}

func (i *ichimokuIndicator) SenkouSpanB(index int) decimal.Decimal {
	return i.calculateSenkouSpanB(index)
}

func (i *ichimokuIndicator) ChikouSpan(index int) decimal.Decimal {
	return i.calculateChikouSpan(index)
}

func (i *ichimokuIndicator) calculateTenkanSen(index int) decimal.Decimal {
	return i.calculateHighestHighLowestLow(index, i.period9)
}

func (i *ichimokuIndicator) calculateKijunSen(index int) decimal.Decimal {
	return i.calculateHighestHighLowestLow(index, i.period26)
}

func (i *ichimokuIndicator) calculateHighestHighLowestLow(index int, period int) decimal.Decimal {
	if i == nil || i.series == nil || index < period-1 {
		return decimal.ZERO
	}

	slot := -1
	switch period {
	case i.period9:
		slot = 0
	case i.period26:
		slot = 1
	case i.period52:
		slot = 2
	}
	if slot < 0 {
		// Non-standard period (literal-constructed indicator): legacy scan.
		highestHigh, lowestLow, ok := i.series.HighLow(index-period+1, index+1)
		if !ok {
			return decimal.ZERO
		}
		return highestHigh.Add(lowestLow).Div(decimal.New(2))
	}

	i.mu.Lock()
	defer i.mu.Unlock()

	high, low := i.pairFor(slot)
	if high == nil || low == nil {
		// Pair not created yet (lazy): a one-off query is answered by a
		// single locked range scan; a sequential continuation creates
		// the pair and warms its deques with one rebuild.
		continuation := i.served[slot].valid && index == i.served[slot].index+1
		if !continuation {
			if hh, ll, ok := i.series.HighLowRange(index+1, period, 64); ok {
				i.served[slot] = ichimokuServed{index: index, valid: true}
				return hh.Add(ll).Div(decimal.New(2))
			}
		}
		high = NewDonchianUpperBandIndicator(i.series, period)
		low = NewDonchianLowerBandIndicator(i.series, period)
		i.setPair(slot, high, low)
		i.served[slot].valid = false
		return high.Calculate(index).Add(low.Calculate(index)).Div(decimal.New(2))
	}

	// Pair exists but may still be cold (created by literal construction
	// in tests): same single-shot treatment.
	if donchianCold(high) && donchianCold(low) {
		continuation := i.served[slot].valid && index == i.served[slot].index+1
		if !continuation {
			if hh, ll, ok := i.series.HighLowRange(index+1, period, 64); ok {
				i.served[slot] = ichimokuServed{index: index, valid: true}
				return hh.Add(ll).Div(decimal.New(2))
			}
		}
	}
	i.served[slot].valid = false
	return high.Calculate(index).Add(low.Calculate(index)).Div(decimal.New(2))
}

func (i *ichimokuIndicator) calculateSenkouSpanA(index int) decimal.Decimal {
	tenkan := i.calculateTenkanSen(index)
	kijun := i.calculateKijunSen(index)

	return tenkan.Add(kijun).Div(decimal.New(2))
}

func (i *ichimokuIndicator) calculateSenkouSpanB(index int) decimal.Decimal {
	return i.calculateHighestHighLowestLow(index, i.period52)
}

func (i *ichimokuIndicator) calculateChikouSpan(index int) decimal.Decimal {
	if index < 0 {
		return decimal.ZERO
	}
	return i.close.Calculate(index)
}

type IchimokuCloudResult struct {
	TenkanSen   decimal.Decimal
	KijunSen    decimal.Decimal
	SenkouSpanA decimal.Decimal
	SenkouSpanB decimal.Decimal
	ChikouSpan  decimal.Decimal
}

func (i *ichimokuIndicator) Cloud(index int) IchimokuCloudResult {
	return IchimokuCloudResult{
		TenkanSen:   i.calculateTenkanSen(index),
		KijunSen:    i.calculateKijunSen(index),
		SenkouSpanA: i.calculateSenkouSpanA(index),
		SenkouSpanB: i.calculateSenkouSpanB(index),
		ChikouSpan:  i.calculateChikouSpan(index),
	}
}
