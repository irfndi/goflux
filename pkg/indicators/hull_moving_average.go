package indicators

import (
	"math"
	"sync"

	"github.com/irfndi/goflux/pkg/decimal"
)

type hmaIndicator struct {
	indicator   Indicator
	window      int
	wmaHalf     Indicator
	wmaFull     Indicator
	rawHMACache []decimal.Decimal
	mu          sync.Mutex
}

// NewHMAIndicator returns a Hull Moving Average indicator.
// A window <= 0 is treated as 1.
func NewHMAIndicator(indicator Indicator, window int) Indicator {
	halfWindow := window / 2
	if halfWindow < 1 {
		halfWindow = 1
	}
	return &hmaIndicator{
		indicator:   indicator,
		window:      safeWindow(window),
		wmaHalf:     NewWMAIndicator(indicator, halfWindow),
		wmaFull:     NewWMAIndicator(indicator, safeWindow(window)),
		rawHMACache: make([]decimal.Decimal, 0),
	}
}

func (h *hmaIndicator) Calculate(index int) decimal.Decimal {
	if h == nil || index < 0 || h.indicator == nil {
		return decimal.ZERO
	}
	if index < h.window-1 {
		return decimal.ZERO
	}

	h.mu.Lock()
	defer h.mu.Unlock()

	h.fillRawHMACache(index)

	sqrtWindow := int(math.Sqrt(float64(h.window)))
	if sqrtWindow < 1 {
		sqrtWindow = 1
	}

	if index < h.window+sqrtWindow-2 {
		return h.rawHMACache[index]
	}

	numerator := decimal.ZERO
	// We need a WMA of the rawHMA.
	// Since rawHMA is a slice, we'll implement it manually here or create a FixedIndicator
	for i := 0; i < sqrtWindow; i++ {
		idx := index - i
		weight := decimal.New(float64(sqrtWindow - i))
		numerator = numerator.Add(h.rawHMACache[idx].Mul(weight))
	}
	denominator := decimal.New(float64(sqrtWindow * (sqrtWindow + 1) / 2))

	return numerator.Div(denominator)
}

// fillRawHMACache must be called with h.mu held.
func (h *hmaIndicator) fillRawHMACache(index int) {
	wmaHalf := h.wmaHalf
	wmaFull := h.wmaFull
	if wmaHalf == nil {
		halfWindow := h.window / 2
		if halfWindow < 1 {
			halfWindow = 1
		}
		wmaHalf = NewWMAIndicator(h.indicator, halfWindow)
		wmaFull = NewWMAIndicator(h.indicator, h.window)
		h.wmaHalf = wmaHalf
		h.wmaFull = wmaFull
	}

	for i := len(h.rawHMACache); i <= index; i++ {
		valHalf := wmaHalf.Calculate(i)
		valFull := wmaFull.Calculate(i)
		rawHMA := valHalf.Mul(decimal.New(2)).Sub(valFull)
		h.rawHMACache = append(h.rawHMACache, rawHMA)
	}
}
