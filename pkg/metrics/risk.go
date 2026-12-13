package metrics

import (
	cryptorand "crypto/rand"
	"encoding/binary"
	"io"
	"math"
	"sort"
)

// ValueAtRisk calculates the VaR for a given confidence level (e.g., 0.95) using historical method.
// It creates a copy of returns before selecting so the caller's slice is not modified.
// Only the single order statistic at the confidence index is needed, so a
// selection algorithm replaces the previous full O(n log n) sort.
func ValueAtRisk(returns []float64, confidence float64) float64 {
	if len(returns) == 0 {
		return 0
	}

	sorted, hasNaN := copyReturns(returns)
	index := int(math.Floor((1 - confidence) * float64(len(sorted))))
	if index < 0 {
		index = 0
	}
	if index >= len(sorted) {
		index = len(sorted) - 1
	}
	if hasNaN {
		// sort.Float64s orders NaNs first; keep the original path for them.
		sort.Float64s(sorted)
		return -sorted[index]
	}
	return -kthSmallest(sorted, index)
}

// ConditionalValueAtRisk (Expected Shortfall) calculates the average loss beyond VaR.
// It creates a copy of returns before selecting so the caller's slice is not modified.
// Only the smallest `limit` returns are averaged: they are partitioned to the
// front of the copy and sorted among themselves, which preserves both the
// averaged values and their ascending summation order from the full sort.
func ConditionalValueAtRisk(returns []float64, confidence float64) float64 {
	if len(returns) == 0 {
		return 0
	}

	sorted, hasNaN := copyReturns(returns)
	limit := int(math.Floor((1 - confidence) * float64(len(sorted))))
	if hasNaN || limit > len(sorted) {
		sort.Float64s(sorted)
		if limit <= 0 {
			return -sorted[0]
		}
		sum := 0.0
		for i := 0; i < limit; i++ {
			sum += sorted[i]
		}
		return -sum / float64(limit)
	}
	if limit <= 0 {
		return -kthSmallest(sorted, 0)
	}

	smallestPrefix(sorted, limit)
	sort.Float64s(sorted[:limit])
	sum := 0.0
	for i := 0; i < limit; i++ {
		sum += sorted[i]
	}
	return -sum / float64(limit)
}

// copyReturns copies returns and reports whether any element is NaN (for
// which the comparison-based selection below is not order-compatible).
func copyReturns(returns []float64) ([]float64, bool) {
	sorted := make([]float64, len(returns))
	hasNaN := false
	for i, r := range returns {
		sorted[i] = r
		if r != r {
			hasNaN = true
		}
	}
	return sorted, hasNaN
}

// kthSmallest returns the k-th smallest element (0-based) of a, rearranging
// a in place. a must not contain NaN. Expected linear time; the three-way
// partition keeps duplicate-heavy inputs linear as well.
func kthSmallest(a []float64, k int) float64 {
	lo, hi := 0, len(a)-1
	for lo < hi {
		pivot := medianOfThree(a[lo], a[(lo+hi)/2], a[hi])
		lt, gt := partition3(a, lo, hi, pivot)
		switch {
		case k < lt:
			hi = lt - 1
		case k > gt:
			lo = gt + 1
		default:
			return pivot
		}
	}
	return a[lo]
}

// smallestPrefix rearranges a so that a[:limit] holds the limit smallest
// elements (in any order). a must not contain NaN.
func smallestPrefix(a []float64, limit int) {
	lo, hi := 0, len(a)-1
	for lo < hi {
		pivot := medianOfThree(a[lo], a[(lo+hi)/2], a[hi])
		lt, gt := partition3(a, lo, hi, pivot)
		switch {
		case limit <= lt:
			hi = lt - 1
		case limit > gt+1:
			lo = gt + 1
		default:
			return
		}
	}
}

// partition3 rearranges a[lo:hi+1] around pivot and returns the bounds of
// the equal block: a[lo:lt] < pivot, a[lt:gt+1] == pivot, a[gt+1:hi+1] > pivot.
func partition3(a []float64, lo, hi int, pivot float64) (lt, gt int) {
	lt, i, gt := lo, lo, hi
	for i <= gt {
		switch {
		case a[i] < pivot:
			a[lt], a[i] = a[i], a[lt]
			lt++
			i++
		case a[i] > pivot:
			a[i], a[gt] = a[gt], a[i]
			gt--
		default:
			i++
		}
	}
	return lt, gt
}

func medianOfThree(x, y, z float64) float64 {
	if x < y {
		switch {
		case y < z:
			return y
		case x < z:
			return z
		default:
			return x
		}
	}
	switch {
	case x < z:
		return x
	case y < z:
		return z
	default:
		return y
	}
}

// KellyCriterion calculates the optimal fraction of capital to risk
func KellyCriterion(winRate, winLossRatio float64) float64 {
	// K = W - (1-W)/R
	if winLossRatio <= 0 {
		return 0
	}
	return winRate - (1-winRate)/winLossRatio
}

// ParametricValueAtRisk calculates VaR assuming normal distribution
func ParametricValueAtRisk(returns []float64, confidence float64) float64 {
	if len(returns) < 2 {
		return 0
	}

	sum := 0.0
	for _, r := range returns {
		sum += r
	}
	mean := sum / float64(len(returns))

	variance := 0.0
	for _, r := range returns {
		variance += (r - mean) * (r - mean)
	}
	stdDev := math.Sqrt(variance / float64(len(returns)-1))

	zScore := getZScore(confidence)
	return -(mean - zScore*stdDev)
}

// MonteCarloValueAtRisk calculates VaR using Monte Carlo simulation
func MonteCarloValueAtRisk(returns []float64, confidence float64, simulations int) float64 {
	if len(returns) < 2 || simulations <= 0 {
		return 0
	}

	sum := 0.0
	for _, r := range returns {
		sum += r
	}
	mean := sum / float64(len(returns))

	variance := 0.0
	for _, r := range returns {
		variance += (r - mean) * (r - mean)
	}
	stdDev := math.Sqrt(variance / float64(len(returns)-1))

	// Draw entropy in blocks of 1024 uniform pairs per Read instead of two
	// Reads per simulation; the uniform mapping from bytes is unchanged.
	simReturns := make([]float64, simulations)
	const simsPerRead = 1024
	randBuf := make([]byte, simsPerRead*16)
	for i := 0; i < simulations; {
		n := simsPerRead
		if remaining := simulations - i; remaining < n {
			n = remaining
		}
		chunk := randBuf[:n*16]
		if _, err := io.ReadFull(cryptorand.Reader, chunk); err != nil {
			for j := 0; j < n; j++ {
				simReturns[i+j] = mean
			}
			i += n
			continue
		}
		for j := 0; j < n; j++ {
			u1 := randFloat64FromBytes(chunk[j*16:])
			u2 := randFloat64FromBytes(chunk[j*16+8:])
			z := math.Sqrt(-2.0*math.Log(u1)) * math.Cos(2.0*math.Pi*u2)
			simReturns[i+j] = mean + stdDev*z
		}
		i += n
	}

	index := int(math.Floor((1 - confidence) * float64(simulations)))
	if index < 0 {
		index = 0
	}
	if index >= simulations {
		index = simulations - 1
	}
	hasNaN := false
	for _, r := range simReturns {
		if r != r {
			hasNaN = true
			break
		}
	}
	if hasNaN {
		sort.Float64s(simReturns)
		return -simReturns[index]
	}
	return -kthSmallest(simReturns, index)
}

func randFloat64FromBytes(b []byte) float64 {
	u := binary.LittleEndian.Uint64(b)
	max := float64(^uint64(0))
	return (float64(u) + 0.5) / (max + 1.0)
}

func getZScore(confidence float64) float64 {
	// Approximation of inverse CDF of normal distribution
	switch {
	case confidence >= 0.99:
		return 2.326
	case confidence >= 0.95:
		return 1.645
	case confidence >= 0.90:
		return 1.282
	default:
		return 1.0
	}
}
