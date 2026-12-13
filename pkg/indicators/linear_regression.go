package indicators

import (
	"math"
	"strconv"
	"sync"

	"github.com/irfndi/goflux/pkg/decimal"
	"github.com/irfndi/goflux/pkg/telemetry"
)

// linearRegressionBase holds the shared regression computation.
//
// When constructed through the public constructors it carries a rolling
// state (see linRegState) so sequential scans cost O(1) amortized time per
// bar instead of O(window): the sliding window maintains Σy and Σy², and a
// rolling weighted sum maintains Σx·y for x = 0..window-1 within the
// window, updated incrementally on forward/backward-by-one steps (the same
// recurrence WMA uses, adjusted for 0-based x) and recomputed exactly on
// jumps and on a drift-correction interval. Slope, intercept and forecast
// use the historical formulas on those sums; the standard error uses the
// algebraic expansion of Σ(y − ŷ)² over the same sums. A base without
// rolling state (zero value) falls back to the naive per-call computation.
type linearRegressionBase struct {
	indicator Indicator
	window    int
	state     *linRegState
}

// linRegState is the rolling state behind a linearRegressionBase. It is
// always held behind a pointer so the value-embedded bases in the wrapper
// indicators share one state (and its lock) instead of copying it.
type linRegState struct {
	mu sync.Mutex

	win      *slidingWindow
	weighted decimal.Decimal // Σ x·y over the current window, x = 0..window-1
	steps    int             // incremental weighted updates since last exact recompute

	// Regression constants for x = 0..window-1, precomputed once.
	nDec        decimal.Decimal
	nMinus1Dec  decimal.Decimal
	sumXDec     decimal.Decimal
	sumX2Dec    decimal.Decimal
	denominator decimal.Decimal

	lastIndex  int
	has        bool
	lastSlope  decimal.Decimal
	lastInter  decimal.Decimal
	lastFore   decimal.Decimal
	lastStdErr decimal.Decimal
}

func newLinearRegressionBase(indicator Indicator, window int) linearRegressionBase {
	base := linearRegressionBase{indicator: indicator, window: window}
	if window >= 2 {
		n := window
		sumX := n * (n - 1) / 2
		sumX2 := n * (n - 1) * (2*n - 1) / 6
		nDec := decimal.New(float64(n))
		sumXDec := decimal.New(float64(sumX))
		sumX2Dec := decimal.New(float64(sumX2))
		base.state = &linRegState{
			win:         newSlidingWindow(n),
			nDec:        nDec,
			nMinus1Dec:  decimal.New(float64(n - 1)),
			sumXDec:     sumXDec,
			sumX2Dec:    sumX2Dec,
			denominator: nDec.Mul(sumX2Dec).Sub(sumXDec.Mul(sumXDec)),
		}
	}
	return base
}

// recomputeWeighted rebuilds Σx·y exactly from the buffered window
// (x = 0..window-1). Must be called with the state lock held.
func (s *linRegState) recomputeWeighted() {
	s.weighted = decimal.ZERO
	weight := decimal.ZERO
	s.win.forEach(func(v decimal.Decimal) {
		s.weighted = s.weighted.Add(v.Mul(weight))
		weight = weight.Add(decimal.ONE)
	})
	s.steps = 0
}

func (s *linRegState) maybeCorrectDrift() {
	s.steps++
	if s.steps >= driftCorrectionInterval {
		s.recomputeWeighted()
	}
}

// computeRegression calculates slope, intercept, forecast and standard error
// for the window ending at index.
func (l linearRegressionBase) computeRegression(index int) (slope, intercept, forecast, stdErr decimal.Decimal) {
	if l.indicator == nil || l.window < 2 || index < l.window-1 {
		return decimal.ZERO, decimal.ZERO, decimal.ZERO, decimal.ZERO
	}
	if l.state == nil {
		return l.computeRegressionNaive(index)
	}

	s := l.state
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.has && index == s.lastIndex {
		return s.lastSlope, s.lastInter, s.lastFore, s.lastStdErr
	}

	n := l.window
	switch {
	case s.has && index == s.lastIndex+1:
		// Σx·y for the shifted window: retained terms lose one x step
		// each, the leaving term drops out, the new term enters at
		// x = n-1:  weighted' = weighted − Σy(old) + y(oldest) + (n−1)·y(new).
		v := l.indicator.Calculate(index)
		s.weighted = s.weighted.Sub(s.win.sum).Add(s.win.oldest()).Add(v.Mul(s.nMinus1Dec))
		s.win.pushBack(v)
		s.maybeCorrectDrift()
	case s.has && index == s.lastIndex-1 && s.win.count == n:
		// Inverse shift: retained terms gain one x step each, the
		// previous newest term drops out:
		// weighted' = weighted + Σy(old) − n·y(newest).
		newest := s.win.newest()
		s.weighted = s.weighted.Add(s.win.sum).Sub(newest.Mul(s.nDec))
		s.win.pushFront(l.indicator.Calculate(index - n + 1))
		s.maybeCorrectDrift()
	default:
		s.win.reset()
		s.weighted = decimal.ZERO
		s.steps = 0
		for k := 0; k < n; k++ {
			v := l.indicator.Calculate(index - n + 1 + k)
			s.win.pushBack(v)
			s.weighted = s.weighted.Add(v.Mul(decimal.New(float64(k))))
		}
	}

	sumY := s.win.sum
	sumXY := s.weighted

	slopeDec := s.nDec.Mul(sumXY).Sub(s.sumXDec.Mul(sumY)).Div(s.denominator)
	interceptDec := sumY.Sub(slopeDec.Mul(s.sumXDec)).Div(s.nDec)
	forecastDec := slopeDec.Mul(s.nMinus1Dec).Add(interceptDec)

	// Σ(y − ŷ)² expanded over the rolling sums:
	// Σy² − 2aΣy − 2bΣxy + na² + 2abΣx + b²Σx²  (a = intercept, b = slope).
	ssResidual := s.win.sumSq.
		Sub(interceptDec.Mul(sumY).Mul(decimal.New(2))).
		Sub(slopeDec.Mul(sumXY).Mul(decimal.New(2))).
		Add(s.nDec.Mul(interceptDec.Mul(interceptDec))).
		Add(slopeDec.Mul(interceptDec).Mul(s.sumXDec).Mul(decimal.New(2))).
		Add(slopeDec.Mul(slopeDec).Mul(s.sumX2Dec))
	if ssResidual.IsNegative() {
		// Rounding in the expansion can produce a tiny negative residue
		// for a near-perfect fit; the two-pass form cannot go below zero.
		ssResidual = decimal.ZERO
	}

	var stdErrDec decimal.Decimal
	if n > 2 {
		stdErrDec = ssResidual.Div(decimal.New(float64(n - 2))).Sqrt()
	} else {
		stdErrDec = decimal.ZERO
	}

	s.lastIndex = index
	s.has = true
	s.lastSlope = slopeDec
	s.lastInter = interceptDec
	s.lastFore = forecastDec
	s.lastStdErr = stdErrDec
	return slopeDec, interceptDec, forecastDec, stdErrDec
}

// computeRegressionNaive is the original per-call O(window) computation,
// kept for bases constructed without rolling state.
func (l linearRegressionBase) computeRegressionNaive(index int) (slope, intercept, forecast, stdErr decimal.Decimal) {
	n := l.window
	start := index - n + 1

	// Cache indicator values to avoid redundant Calculate calls.
	values := make([]decimal.Decimal, n)
	sumY := decimal.ZERO
	sumXY := decimal.ZERO
	for i := 0; i < n; i++ {
		v := l.indicator.Calculate(start + i)
		values[i] = v
		sumY = sumY.Add(v)
		sumXY = sumXY.Add(v.Mul(decimal.New(float64(i))))
	}

	// sumX and sumX2 are constants for x = 0..n-1.
	sumX := n * (n - 1) / 2
	sumX2 := n * (n - 1) * (2*n - 1) / 6

	sumXDec := decimal.New(float64(sumX))
	sumX2Dec := decimal.New(float64(sumX2))
	nDec := decimal.New(float64(n))

	denominator := nDec.Mul(sumX2Dec).Sub(sumXDec.Mul(sumXDec))
	if denominator.Zero() {
		return decimal.ZERO, decimal.ZERO, decimal.ZERO, decimal.ZERO
	}

	slopeDec := nDec.Mul(sumXY).Sub(sumXDec.Mul(sumY)).Div(denominator)
	interceptDec := sumY.Sub(slopeDec.Mul(sumXDec)).Div(nDec)
	forecastDec := slopeDec.Mul(decimal.New(float64(n - 1))).Add(interceptDec)

	// Standard error using cached values.
	ssResidual := decimal.ZERO
	for i := 0; i < n; i++ {
		x := decimal.New(float64(i))
		yHat := slopeDec.Mul(x).Add(interceptDec)
		residual := values[i].Sub(yHat)
		ssResidual = ssResidual.Add(residual.Mul(residual))
	}

	var stdErrDec decimal.Decimal
	if n > 2 {
		stdErrDec = ssResidual.Div(decimal.New(float64(n - 2))).Sqrt()
	} else {
		stdErrDec = decimal.ZERO
	}

	return slopeDec, interceptDec, forecastDec, stdErrDec
}

// linearRegressionIndicator returns the forecasted value (linear regression
// estimate at the current index).
type linearRegressionIndicator struct {
	linearRegressionBase
}

// NewLinearRegressionIndicator returns an Indicator that calculates the
// linear regression forecast at each index.
func NewLinearRegressionIndicator(indicator Indicator, window int) Indicator {
	if window < 2 {
		panic("goflux: Linear Regression window must be >= 2")
	}
	telemetry.ReportUsage("LinearRegression", map[string]string{"window": strconv.Itoa(window)})
	return linearRegressionIndicator{newLinearRegressionBase(indicator, window)}
}

func (l linearRegressionIndicator) Calculate(index int) decimal.Decimal {
	_, _, forecast, _ := l.computeRegression(index)
	return forecast
}

// linearRegressionSlopeIndicator returns the slope of the regression line.
type linearRegressionSlopeIndicator struct {
	linearRegressionBase
}

// NewLinearRegressionSlopeIndicator returns an Indicator for the slope.
func NewLinearRegressionSlopeIndicator(indicator Indicator, window int) Indicator {
	if window < 2 {
		panic("goflux: Linear Regression Slope window must be >= 2")
	}
	telemetry.ReportUsage("LinearRegressionSlope", map[string]string{"window": strconv.Itoa(window)})
	return linearRegressionSlopeIndicator{newLinearRegressionBase(indicator, window)}
}

func (l linearRegressionSlopeIndicator) Calculate(index int) decimal.Decimal {
	slope, _, _, _ := l.computeRegression(index)
	return slope
}

// linearRegressionInterceptIndicator returns the y-intercept of the regression line.
type linearRegressionInterceptIndicator struct {
	linearRegressionBase
}

// NewLinearRegressionInterceptIndicator returns an Indicator for the intercept.
func NewLinearRegressionInterceptIndicator(indicator Indicator, window int) Indicator {
	if window < 2 {
		panic("goflux: Linear Regression Intercept window must be >= 2")
	}
	telemetry.ReportUsage("LinearRegressionIntercept", map[string]string{"window": strconv.Itoa(window)})
	return linearRegressionInterceptIndicator{newLinearRegressionBase(indicator, window)}
}

func (l linearRegressionInterceptIndicator) Calculate(index int) decimal.Decimal {
	_, intercept, _, _ := l.computeRegression(index)
	return intercept
}

// linearRegressionAngleIndicator returns the angle of the regression line in degrees.
type linearRegressionAngleIndicator struct {
	linearRegressionBase
}

// NewLinearRegressionAngleIndicator returns an Indicator for the angle in degrees.
func NewLinearRegressionAngleIndicator(indicator Indicator, window int) Indicator {
	if window < 2 {
		panic("goflux: Linear Regression Angle window must be >= 2")
	}
	telemetry.ReportUsage("LinearRegressionAngle", map[string]string{"window": strconv.Itoa(window)})
	return linearRegressionAngleIndicator{newLinearRegressionBase(indicator, window)}
}

func (l linearRegressionAngleIndicator) Calculate(index int) decimal.Decimal {
	slope, _, _, _ := l.computeRegression(index)
	if slope.Zero() {
		return decimal.ZERO
	}
	angle := math.Atan(slope.Float()) * 180.0 / math.Pi
	return decimal.New(angle)
}

// standardErrorIndicator returns the standard error of the regression estimate.
type standardErrorIndicator struct {
	linearRegressionBase
}

// NewStandardErrorIndicator returns an Indicator for the standard error.
func NewStandardErrorIndicator(indicator Indicator, window int) Indicator {
	if window < 2 {
		panic("goflux: Standard Error window must be >= 2")
	}
	telemetry.ReportUsage("StandardError", map[string]string{"window": strconv.Itoa(window)})
	return standardErrorIndicator{newLinearRegressionBase(indicator, window)}
}

func (l standardErrorIndicator) Calculate(index int) decimal.Decimal {
	_, _, _, stdErr := l.computeRegression(index)
	return stdErr
}

// linearRegressionChannelUpper returns the upper band (forecast + k * SE).
type linearRegressionChannelUpper struct {
	mid        Indicator
	stdErr     Indicator
	deviations decimal.Decimal
}

// linearRegressionChannelLower returns the lower band (forecast - k * SE).
type linearRegressionChannelLower struct {
	mid        Indicator
	stdErr     Indicator
	deviations decimal.Decimal
}

// NewLinearRegressionChannel returns mid, upper, and lower band indicators
// for a Linear Regression Channel.
func NewLinearRegressionChannel(indicator Indicator, window int, deviations float64) (mid, upper, lower Indicator) {
	if window < 2 {
		panic("goflux: Linear Regression Channel window must be >= 2")
	}
	mid = NewLinearRegressionIndicator(indicator, window)
	stdErr := NewStandardErrorIndicator(indicator, window)
	k := decimal.New(deviations)
	return mid,
		linearRegressionChannelUpper{mid: mid, stdErr: stdErr, deviations: k},
		linearRegressionChannelLower{mid: mid, stdErr: stdErr, deviations: k}
}

func (l linearRegressionChannelUpper) Calculate(index int) decimal.Decimal {
	return l.mid.Calculate(index).Add(l.stdErr.Calculate(index).Mul(l.deviations))
}

func (l linearRegressionChannelLower) Calculate(index int) decimal.Decimal {
	return l.mid.Calculate(index).Sub(l.stdErr.Calculate(index).Mul(l.deviations))
}
