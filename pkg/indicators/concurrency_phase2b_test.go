package indicators

import (
	"math/rand"
	"sync"
	"testing"

	"github.com/irfndi/goflux/pkg/decimal"
	"github.com/irfndi/goflux/pkg/series"
)

func TestConcurrentHullPhase2b(t *testing.T) {
	runConcurrentPhase2(t, func(s *series.TimeSeries) Indicator {
		return NewHMAIndicator(NewClosePriceIndicator(s), 14)
	})
}

func TestConcurrentKlingerPhase2b(t *testing.T) {
	runConcurrentPhase2(t, func(s *series.TimeSeries) Indicator {
		return NewKVOIndicator(s)
	})
}

func TestConcurrentMAMAAndFAMAPhase2b(t *testing.T) {
	t.Run("MAMA", func(t *testing.T) {
		runConcurrentPhase2(t, func(s *series.TimeSeries) Indicator {
			return NewMAMAIndicator(NewClosePriceIndicator(s), 0.5, 0.05)
		})
	})
	t.Run("FAMA", func(t *testing.T) {
		runConcurrentPhase2(t, func(s *series.TimeSeries) Indicator {
			return NewFAMAIndicator(NewClosePriceIndicator(s), 0.5, 0.05)
		})
	})
}

func TestConcurrentVIDYAPhase2b(t *testing.T) {
	runConcurrentPhase2(t, func(s *series.TimeSeries) Indicator {
		return NewVIDYAIndicator(NewClosePriceIndicator(s), 14)
	})
}

// runConcurrentPivotPhase2b exercises all levels of one pivot family sharing
// a single pivotPointBase (and thus a single cache map) concurrently.
// 8 goroutines work through ascending, descending, and shuffled
// (level, index) tasks against one shared set of level indicators;
// results must match a fresh set evaluated sequentially.
func runConcurrentPivotPhase2b(t *testing.T, factory func(*series.TimeSeries) []Indicator) {
	t.Helper()
	const n = 256
	const workers = 8
	s := buildWorkloadSeries(n)

	reference := factory(s)
	want := make([][]decimal.Decimal, len(reference))
	for li, ind := range reference {
		want[li] = make([]decimal.Decimal, n)
		for i := 0; i < n; i++ {
			want[li][i] = ind.Calculate(i)
		}
	}

	type task struct {
		level int
		index int
	}
	base := make([]task, 0, len(reference)*n)
	for i := 0; i < n; i++ {
		for li := range reference {
			base = append(base, task{level: li, index: i})
		}
	}
	mixed := append([]task(nil), base...)
	rand.New(rand.NewSource(1)).Shuffle(len(mixed), func(i, j int) {
		mixed[i], mixed[j] = mixed[j], mixed[i]
	})
	reversed := make([]task, len(base))
	for i, v := range base {
		reversed[len(base)-1-i] = v
	}

	patterns := map[string][]task{
		"ascending":  base,
		"descending": reversed,
		"mixed":      mixed,
	}

	for name, order := range patterns {
		t.Run(name, func(t *testing.T) {
			shared := factory(s)
			perWorker := make([][]task, workers)
			perWorkerGot := make([][]decimal.Decimal, workers)
			for w := 0; w < workers; w++ {
				var tasks []task
				for pos := w; pos < len(order); pos += workers {
					tasks = append(tasks, order[pos])
				}
				perWorker[w] = tasks
				perWorkerGot[w] = make([]decimal.Decimal, len(tasks))
			}

			var wg sync.WaitGroup
			start := make(chan struct{})
			for w := 0; w < workers; w++ {
				wg.Add(1)
				go func(w int) {
					defer wg.Done()
					<-start
					for j, tk := range perWorker[w] {
						perWorkerGot[w][j] = shared[tk.level].Calculate(tk.index)
					}
				}(w)
			}
			close(start)
			wg.Wait()

			for w := 0; w < workers; w++ {
				for j, tk := range perWorker[w] {
					if got := perWorkerGot[w][j]; !got.EQ(want[tk.level][tk.index]) {
						t.Errorf("worker %d level %d index %d: got %s, want %s", w, tk.level, tk.index, got.String(), want[tk.level][tk.index].String())
					}
				}
			}
		})
	}
}

func TestConcurrentPivotPointsPhase2b(t *testing.T) {
	factories := map[string]func(*series.TimeSeries) []Indicator{
		"Standard": func(s *series.TimeSeries) []Indicator {
			pp, r1, r2, r3, s1, s2, s3 := NewPivotPointIndicators(s)
			return []Indicator{pp, r1, r2, r3, s1, s2, s3}
		},
		"Camarilla": func(s *series.TimeSeries) []Indicator {
			pp, r1, r2, r3, r4, s1, s2, s3, s4 := NewCamarillaPivotPointIndicators(s)
			return []Indicator{pp, r1, r2, r3, r4, s1, s2, s3, s4}
		},
		"Woodie": func(s *series.TimeSeries) []Indicator {
			pp, r1, r2, r3, s1, s2, s3 := NewWoodiePivotPointIndicators(s)
			return []Indicator{pp, r1, r2, r3, s1, s2, s3}
		},
		"Fibonacci": func(s *series.TimeSeries) []Indicator {
			pp, r1, r2, r3, s1, s2, s3 := NewFibonacciPivotPointIndicators(s)
			return []Indicator{pp, r1, r2, r3, s1, s2, s3}
		},
	}
	for name, factory := range factories {
		t.Run(name, func(t *testing.T) {
			runConcurrentPivotPhase2b(t, factory)
		})
	}
}
