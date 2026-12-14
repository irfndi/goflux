package indicators

import (
	"sync"

	"github.com/irfndi/goflux/pkg/decimal"
)

// StreamingIndicator is an interface for indicators that can be updated with new values in real-time
type StreamingIndicator interface {
	Indicator
	Next(val decimal.Decimal) decimal.Decimal
}

// StreamingSMA is a streaming version of SMA
type StreamingSMA struct {
	mu        sync.Mutex
	window    int
	values    []decimal.Decimal // ring buffer, len == window once initialized
	head      int               // slot of the oldest value when full
	count     int
	sum       decimal.Decimal
	windowDec decimal.Decimal
}

func NewStreamingSMA(window int) *StreamingSMA {
	if window <= 0 {
		window = 1
	}
	return &StreamingSMA{
		window:    window,
		values:    make([]decimal.Decimal, window),
		sum:       decimal.ZERO,
		windowDec: decimal.NewFromInt(int64(window)),
	}
}

func (s *StreamingSMA) Calculate(index int) decimal.Decimal {
	s.mu.Lock()
	defer s.mu.Unlock()
	// Not really applicable for streaming but we implement it for compatibility
	return decimal.ZERO
}

func (s *StreamingSMA) Next(val decimal.Decimal) decimal.Decimal {
	s.mu.Lock()
	defer s.mu.Unlock()

	if len(s.values) == 0 {
		if s.window <= 0 {
			s.window = 1
		}
		s.values = make([]decimal.Decimal, s.window)
		s.windowDec = decimal.NewFromInt(int64(s.window))
	}

	if s.count == s.window {
		s.sum = s.sum.Sub(s.values[s.head])
		s.values[s.head] = val
		s.head++
		if s.head == s.window {
			s.head = 0
		}
	} else {
		slot := s.head + s.count
		if slot >= s.window {
			slot -= s.window
		}
		s.values[slot] = val
		s.count++
	}
	s.sum = s.sum.Add(val)

	if s.count == s.window {
		return s.sum.Div(s.windowDec)
	}
	return s.sum.Div(decimal.NewFromInt(int64(s.count)))
}

// StreamingEMA is a streaming version of EMA
type StreamingEMA struct {
	mu            sync.Mutex
	window        int
	alpha         decimal.Decimal
	oneMinusAlpha decimal.Decimal
	lastValue     decimal.Decimal
	isFirst       bool
}

func NewStreamingEMA(window int) *StreamingEMA {
	if window <= 0 {
		window = 1
	}
	alpha := decimal.New(2).Div(decimal.New(float64(window + 1)))
	return &StreamingEMA{
		window:        window,
		alpha:         alpha,
		oneMinusAlpha: decimal.ONE.Sub(alpha),
		isFirst:       true,
	}
}

func (s *StreamingEMA) Calculate(index int) decimal.Decimal {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.lastValue
}

func (s *StreamingEMA) Next(val decimal.Decimal) decimal.Decimal {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.oneMinusAlpha.IsZero() {
		s.oneMinusAlpha = decimal.ONE.Sub(s.alpha)
	}

	if s.isFirst {
		s.lastValue = val
		s.isFirst = false
		return val
	}

	// EMA = alpha * val + (1 - alpha) * lastValue
	s.lastValue = val.Mul(s.alpha).Add(s.lastValue.Mul(s.oneMinusAlpha))
	return s.lastValue
}
