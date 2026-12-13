package indicators

import (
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
}

func NewIchimokuIndicator(s *series.TimeSeries) IchimokuIndicator {
	ich := &ichimokuIndicator{
		series:   s,
		high:     NewHighPriceIndicator(s),
		low:      NewLowPriceIndicator(s),
		close:    NewClosePriceIndicator(s),
		period9:  9,
		period26: 26,
		period52: 52,
	}
	if s != nil {
		ich.tenkanHigh = NewDonchianUpperBandIndicator(s, 9)
		ich.tenkanLow = NewDonchianLowerBandIndicator(s, 9)
		ich.kijunHigh = NewDonchianUpperBandIndicator(s, 26)
		ich.kijunLow = NewDonchianLowerBandIndicator(s, 26)
		ich.spanBHigh = NewDonchianUpperBandIndicator(s, 52)
		ich.spanBLow = NewDonchianLowerBandIndicator(s, 52)
	}
	return ich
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

	var high, low Indicator
	switch period {
	case i.period9:
		high, low = i.tenkanHigh, i.tenkanLow
	case i.period26:
		high, low = i.kijunHigh, i.kijunLow
	case i.period52:
		high, low = i.spanBHigh, i.spanBLow
	}
	if high != nil && low != nil {
		return high.Calculate(index).Add(low.Calculate(index)).Div(decimal.New(2))
	}

	highestHigh, lowestLow, ok := i.series.HighLow(index-period+1, index+1)
	if !ok {
		return decimal.ZERO
	}

	return highestHigh.Add(lowestLow).Div(decimal.New(2))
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
