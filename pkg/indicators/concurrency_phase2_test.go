package indicators

import (
	"math/rand"
	"sync"
	"testing"

	"github.com/irfndi/goflux/pkg/decimal"
	"github.com/irfndi/goflux/pkg/series"
)

// runConcurrentPhase2 verifies that one shared indicator instance, called
// concurrently with ascending, descending, and mixed index patterns, returns
// exactly the values a fresh instance returns on a sequential ascending scan.
// Run under -race to catch unsynchronized mutable state.
func runConcurrentPhase2(t *testing.T, factory func(*series.TimeSeries) Indicator) {
	t.Helper()
	const n = 256
	const workers = 8
	s := buildWorkloadSeries(n)

	reference := factory(s)
	want := make([]decimal.Decimal, n)
	for i := 0; i < n; i++ {
		want[i] = reference.Calculate(i)
	}

	all := make([]int, n)
	for i := range all {
		all[i] = i
	}
	mixed := append([]int(nil), all...)
	rand.New(rand.NewSource(1)).Shuffle(len(mixed), func(i, j int) {
		mixed[i], mixed[j] = mixed[j], mixed[i]
	})
	reversed := make([]int, n)
	for i, v := range all {
		reversed[n-1-i] = v
	}

	patterns := map[string][]int{
		"ascending":  all,
		"descending": reversed,
		"mixed":      mixed,
	}

	for name, order := range patterns {
		t.Run(name, func(t *testing.T) {
			ind := factory(s)
			perWorker := make([][]decimal.Decimal, workers)
			perWorkerIdx := make([][]int, workers)
			for w := 0; w < workers; w++ {
				var idxs []int
				for pos := w; pos < len(order); pos += workers {
					idxs = append(idxs, order[pos])
				}
				perWorkerIdx[w] = idxs
				perWorker[w] = make([]decimal.Decimal, len(idxs))
			}

			var wg sync.WaitGroup
			start := make(chan struct{})
			for w := 0; w < workers; w++ {
				wg.Add(1)
				go func(w int) {
					defer wg.Done()
					<-start
					for j, idx := range perWorkerIdx[w] {
						perWorker[w][j] = ind.Calculate(idx)
					}
				}(w)
			}
			close(start)
			wg.Wait()

			for w := 0; w < workers; w++ {
				for j, idx := range perWorkerIdx[w] {
					if got := perWorker[w][j]; !got.EQ(want[idx]) {
						t.Errorf("worker %d index %d: got %s, want %s", w, idx, got.String(), want[idx].String())
					}
				}
			}
		})
	}
}

func TestConcurrentAroonPhase2(t *testing.T) {
	runConcurrentPhase2(t, func(s *series.TimeSeries) Indicator {
		return NewAroonUpIndicator(NewHighPriceIndicator(s), 14)
	})
	runConcurrentPhase2(t, func(s *series.TimeSeries) Indicator {
		return NewAroonDownIndicator(NewLowPriceIndicator(s), 14)
	})
}

func TestConcurrentOBVPhase2(t *testing.T) {
	runConcurrentPhase2(t, func(s *series.TimeSeries) Indicator {
		return NewOBVIndicator(s)
	})
}

func TestConcurrentAccumulationDistributionPhase2(t *testing.T) {
	runConcurrentPhase2(t, func(s *series.TimeSeries) Indicator {
		return NewADLineIndicator(s)
	})
}

func TestConcurrentKaufmanPhase2(t *testing.T) {
	factories := map[string]func(*series.TimeSeries) Indicator{
		"KAMA": func(s *series.TimeSeries) Indicator { return NewKAMAIndicator(s, 14) },
		"DEMA": func(s *series.TimeSeries) Indicator { return NewDEMAIndicator(s, 14) },
		"TEMA": func(s *series.TimeSeries) Indicator { return NewTEMAIndicator(s, 14) },
	}
	for name, factory := range factories {
		t.Run(name, func(t *testing.T) {
			runConcurrentPhase2(t, factory)
		})
	}
}
