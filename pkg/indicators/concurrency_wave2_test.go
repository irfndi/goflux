package indicators

import (
	"math/rand"
	"sync"
	"testing"
)

// wave2AccessPatterns builds the eight goroutine access patterns used by
// the concurrent-access tests below: ascending, descending, shuffled, and
// mixed (ends-inward / evens-then-odds) traversals of [0, n).
func wave2AccessPatterns(n int) [][]int {
	asc := make([]int, n)
	desc := make([]int, n)
	endsInward := make([]int, 0, n)
	evensOdds := make([]int, 0, n)
	for i := 0; i < n; i++ {
		asc[i] = i
		desc[i] = n - 1 - i
	}
	for lo, hi := 0, n-1; lo <= hi; {
		endsInward = append(endsInward, lo)
		lo++
		if lo > hi {
			break
		}
		endsInward = append(endsInward, hi)
		hi--
	}
	for i := 0; i < n; i += 2 {
		evensOdds = append(evensOdds, i)
	}
	for i := n - 1; i >= 0; i-- {
		if i%2 == 1 {
			evensOdds = append(evensOdds, i)
		}
	}
	perm1 := rand.New(rand.NewSource(11)).Perm(n) //nolint:gosec // deterministic test shuffle
	perm2 := rand.New(rand.NewSource(22)).Perm(n) //nolint:gosec // deterministic test shuffle
	return [][]int{asc, desc, perm1, endsInward, asc, desc, perm2, evensOdds}
}

// runConcurrentWave2Check drives a shared indicator instance from eight
// goroutines (one per access pattern) and verifies every result against
// the sequential ascending reference want. extra, if set, runs inside each
// goroutine iteration (used to exercise Trend/EP/AF accessors).
func runConcurrentWave2Check(t *testing.T, name string, n int, ind Indicator, want []float64, extra func(index int)) {
	t.Helper()
	patterns := wave2AccessPatterns(n)
	var wg sync.WaitGroup
	var failOnce sync.Once
	for _, pattern := range patterns {
		pattern := pattern
		wg.Add(1)
		go func() {
			defer wg.Done()
			for _, i := range pattern {
				if got := ind.Calculate(i).Float(); !approxEqualFloat(got, want[i]) {
					failOnce.Do(func() {
						t.Errorf("%s concurrent at %d: got %v want %v", name, i, got, want[i])
					})
					return
				}
				if extra != nil {
					extra(i)
				}
			}
		}()
	}
	wg.Wait()
}

func TestConcurrentADXMatchesSequentialReference(t *testing.T) {
	ts := buildWorkloadSeries(1000)
	n := ts.Length()

	reference := NewADXIndicator(ts, 14)
	want := make([]float64, n)
	for i := 0; i < n; i++ {
		want[i] = reference.Calculate(i).Float()
	}

	runConcurrentWave2Check(t, "ADX", n, NewADXIndicator(ts, 14), want, nil)
}

func TestConcurrentSuperTrendMatchesSequentialReference(t *testing.T) {
	ts := buildWorkloadSeries(1000)
	n := ts.Length()

	reference := NewSuperTrendIndicator(ts, 10, 3.0).(*superTrendIndicator)
	want := make([]float64, n)
	wantTrend := make([]int, n)
	for i := 0; i < n; i++ {
		want[i] = reference.Calculate(i).Float()
		wantTrend[i] = reference.Trend(i)
	}

	shared := NewSuperTrendIndicator(ts, 10, 3.0).(*superTrendIndicator)
	var failOnce sync.Once
	checkTrend := func(index int) {
		if got := shared.Trend(index); got != wantTrend[index] {
			failOnce.Do(func() {
				t.Errorf("SuperTrend concurrent Trend(%d): got %v want %v", index, got, wantTrend[index])
			})
		}
	}
	runConcurrentWave2Check(t, "SuperTrend", n, shared, want, checkTrend)
}

func TestConcurrentParabolicSARMatchesSequentialReference(t *testing.T) {
	ts := buildWorkloadSeries(1000)
	n := ts.Length()

	reference := NewParabolicSARIndicator(ts)
	want := make([]float64, n)
	for i := 0; i < n; i++ {
		want[i] = reference.Calculate(i).Float()
	}

	shared := NewParabolicSARIndicator(ts).(*parabolicSARIndicator)
	// Exercise the Trend/EP/AF accessors concurrently with Calculate; their
	// values depend on scheduling, so only race-freedom is asserted here.
	checkAccessors := func(index int) {
		_ = shared.Trend()
		_ = shared.EP()
		_ = shared.AF()
	}
	runConcurrentWave2Check(t, "ParabolicSAR", n, shared, want, checkAccessors)
}
