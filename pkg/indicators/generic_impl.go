package indicators

import (
	"sync"

	"github.com/irfndi/goflux/pkg/decimal"
)

// Numeric is a constraint for types that support basic arithmetic
type Numeric interface {
	~float64 | ~int | ~int64 | decimal.Decimal
}

// maxGenericSMARingWindow bounds the indicator-value ring kept for the
// sequential fast path. Larger windows use the direct computation (plus
// same-index memoization).
const maxGenericSMARingWindow = 262144

// GenericSMA is a generic Simple Moving Average.
//
// The API provides only add and div operations -- there is no subtraction
// or negation callback -- so a rolling sum cannot be maintained for
// arbitrary custom arithmetic. For the built-in numeric types the
// sequential fast path negates the evicted value with ordinary negation
// (and for other defined numeric types with div(v, -1)), which requires
// add/div to be ordinary arithmetic, as in every in-repo use. Any
// non-sequential access (jumps, backward moves of more than one step)
// falls back to the direct add-only summation. The direct summation keeps
// the original descending accumulation order, so single random-access
// results are bit-identical to the pre-optimization implementation;
// sequential results may differ in floating-point rounding order (the
// rolling sum is periodically rebuilt from the ring with the direct
// summation order to bound drift).
type GenericSMA[T Numeric] struct {
	indicator GenericIndicator[T]
	window    int
	add       func(T, T) T
	div       func(T, float64) T
	zero      T

	mu              sync.Mutex
	builtinNeg      bool
	hasLast         bool
	lastIndex       int
	lastSum         T
	lastResult      T
	ring            []T
	ringValid       bool
	stepsSinceBuild int
	rebuildInterval int
}

func NewGenericSMA[T Numeric](indicator GenericIndicator[T], window int, zero T, add func(T, T) T, div func(T, float64) T) *GenericSMA[T] {
	s := &GenericSMA[T]{
		indicator: indicator,
		window:    window,
		add:       add,
		div:       div,
		zero:      zero,
	}
	switch any(zero).(type) {
	case float64, int, int64, decimal.Decimal:
		s.builtinNeg = true
	}
	if window > 0 && window <= maxGenericSMARingWindow {
		s.ring = make([]T, window)
		s.rebuildInterval = 4096
		if window > s.rebuildInterval {
			s.rebuildInterval = window
		}
	}
	return s
}

// neg returns -v. Callers hold s.mu.
func (s *GenericSMA[T]) neg(v T) T {
	if s.builtinNeg {
		switch x := any(v).(type) {
		case float64:
			return any(-x).(T)
		case int:
			return any(-x).(T)
		case int64:
			return any(-x).(T)
		case decimal.Decimal:
			return any(x.Neg()).(T)
		}
	}
	return s.div(v, -1)
}

func (s *GenericSMA[T]) ringSlot(index int) int {
	slot := index % s.window
	if slot < 0 {
		slot += s.window
	}
	return slot
}

// sumFromRingLocked recomputes the window sum at index from ring values in
// the original descending accumulation order, without calling the
// underlying indicator. Callers hold s.mu and ringValid must hold.
func (s *GenericSMA[T]) sumFromRingLocked(index int) T {
	sum := s.zero
	for i := index; i > index-s.window; i-- {
		sum = s.add(sum, s.ring[s.ringSlot(i)])
	}
	return sum
}

func (s *GenericSMA[T]) Calculate(index int) T {
	if index < s.window-1 {
		return s.zero
	}
	if s.window <= 0 {
		sum := s.zero
		for i := index; i > index-s.window; i-- {
			sum = s.add(sum, s.indicator.Calculate(i))
		}
		return s.div(sum, float64(s.window))
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.hasLast && index == s.lastIndex {
		return s.lastResult
	}

	if s.hasLast && s.ringValid && index == s.lastIndex+1 {
		newVal := s.indicator.Calculate(index)
		evicted := s.ring[s.ringSlot(index-s.window)]
		sum := s.add(s.add(s.lastSum, s.neg(evicted)), newVal)
		s.ring[s.ringSlot(index)] = newVal
		s.stepsSinceBuild++
		if s.stepsSinceBuild >= s.rebuildInterval {
			sum = s.sumFromRingLocked(index)
			s.stepsSinceBuild = 0
		}
		result := s.div(sum, float64(s.window))
		s.lastIndex = index
		s.lastSum = sum
		s.lastResult = result
		return result
	}

	if s.hasLast && s.ringValid && index == s.lastIndex-1 {
		dropped := s.ring[s.ringSlot(s.lastIndex)]
		added := s.indicator.Calculate(index - s.window + 1)
		sum := s.add(s.add(s.lastSum, s.neg(dropped)), added)
		s.ring[s.ringSlot(index-s.window+1)] = added
		s.stepsSinceBuild++
		if s.stepsSinceBuild >= s.rebuildInterval {
			sum = s.sumFromRingLocked(index)
			s.stepsSinceBuild = 0
		}
		result := s.div(sum, float64(s.window))
		s.lastIndex = index
		s.lastSum = sum
		s.lastResult = result
		return result
	}

	sum := s.zero
	for i := index; i > index-s.window; i-- {
		v := s.indicator.Calculate(i)
		if s.ring != nil {
			s.ring[s.ringSlot(i)] = v
		}
		sum = s.add(sum, v)
	}
	result := s.div(sum, float64(s.window))
	s.hasLast = true
	s.lastIndex = index
	s.lastSum = sum
	s.lastResult = result
	s.ringValid = s.ring != nil
	s.stepsSinceBuild = 0
	return result
}

// FloatIndicator wraps a slice of float64 as a GenericIndicator
type FloatIndicator struct {
	values []float64
}

func (fi FloatIndicator) Calculate(index int) float64 {
	if index < 0 || index >= len(fi.values) {
		return 0
	}
	return fi.values[index]
}

func NewFloatIndicator(values []float64) FloatIndicator {
	return FloatIndicator{values: values}
}
