package indicators

import (
	"sort"
	"sync"

	"github.com/irfndi/goflux/pkg/decimal"
)

// slidingWindow maintains the most recent (up to window) values fed to it in
// a circular buffer, together with their sum and sum of squares, in O(1)
// amortized time per push in either direction of travel. Callers hold any
// lock they need; slidingWindow itself is not synchronized.
//
// Forward travel (pushBack) handles the sequential-scan pattern used by
// backtests. Backward travel by one step (pushFront) keeps descending
// access patterns (e.g. Calculate(i) followed by Calculate(i-1)) O(1)
// instead of recomputing the whole window. Any other jump is handled by
// the caller reloading the window from scratch.
type slidingWindow struct {
	buf   []decimal.Decimal // len == capacity (window)
	start int               // slot of the oldest entry
	count int               // number of valid entries (<= len(buf))
	sum   decimal.Decimal
	sumSq decimal.Decimal
	steps int // pushes since the last drift-correction recompute
}

// driftCorrectionInterval bounds floating-point drift in the rolling sums:
// every this many pushes the sums are recomputed exactly from the buffer.
const driftCorrectionInterval = 4096

func newSlidingWindow(window int) *slidingWindow {
	if window < 1 {
		window = 1
	}
	return &slidingWindow{buf: make([]decimal.Decimal, window)}
}

func (w *slidingWindow) reset() {
	w.start = 0
	w.count = 0
	w.sum = decimal.ZERO
	w.sumSq = decimal.ZERO
	w.steps = 0
}

// pushBack appends v as the newest entry, evicting the oldest when full.
func (w *slidingWindow) pushBack(v decimal.Decimal) {
	n := len(w.buf)
	if w.count < n {
		slot := w.start + w.count
		if slot >= n {
			slot -= n
		}
		w.buf[slot] = v
		w.count++
	} else {
		old := w.buf[w.start]
		w.sum = w.sum.Sub(old)
		w.sumSq = w.sumSq.Sub(old.Mul(old))
		w.buf[w.start] = v
		w.start++
		if w.start >= n {
			w.start = 0
		}
	}
	w.sum = w.sum.Add(v)
	w.sumSq = w.sumSq.Add(v.Mul(v))
	w.maybeCorrectDrift()
}

// pushFront prepends v as the newest oldest entry (backward travel by one),
// evicting the newest entry when full.
func (w *slidingWindow) pushFront(v decimal.Decimal) {
	n := len(w.buf)
	if w.count < n {
		w.start--
		if w.start < 0 {
			w.start += n
		}
		w.buf[w.start] = v
		w.count++
	} else {
		newest := w.start - 1
		if newest < 0 {
			newest += n
		}
		old := w.buf[newest]
		w.sum = w.sum.Sub(old)
		w.sumSq = w.sumSq.Sub(old.Mul(old))
		w.buf[newest] = v
		w.start = newest
	}
	w.sum = w.sum.Add(v)
	w.sumSq = w.sumSq.Add(v.Mul(v))
	w.maybeCorrectDrift()
}

func (w *slidingWindow) maybeCorrectDrift() {
	w.steps++
	if w.steps >= driftCorrectionInterval {
		w.recompute()
	}
}

func (w *slidingWindow) recompute() {
	w.sum = decimal.ZERO
	w.sumSq = decimal.ZERO
	n := len(w.buf)
	slot := w.start
	for i := 0; i < w.count; i++ {
		v := w.buf[slot]
		w.sum = w.sum.Add(v)
		w.sumSq = w.sumSq.Add(v.Mul(v))
		slot++
		if slot >= n {
			slot = 0
		}
	}
	w.steps = 0
}

// popNewest drops the newest entry (backward travel within a partial
// window, where no older value exists to take its place).
func (w *slidingWindow) popNewest() {
	if w.count == 0 {
		return
	}
	n := len(w.buf)
	slot := w.start + w.count - 1
	if slot >= n {
		slot -= n
	}
	v := w.buf[slot]
	w.sum = w.sum.Sub(v)
	w.sumSq = w.sumSq.Sub(v.Mul(v))
	w.count--
}

// oldest returns the earliest buffered entry. Callers use it when a full
// window is about to evict that entry (e.g. rolling weighted sums).
func (w *slidingWindow) oldest() decimal.Decimal {
	if w.count == 0 {
		return decimal.ZERO
	}
	return w.buf[w.start]
}

// newest returns the most recently pushed entry.
func (w *slidingWindow) newest() decimal.Decimal {
	if w.count == 0 {
		return decimal.ZERO
	}
	n := len(w.buf)
	slot := w.start + w.count - 1
	if slot >= n {
		slot -= n
	}
	return w.buf[slot]
}

// forEach visits the buffered values in chronological order.
func (w *slidingWindow) forEach(fn func(v decimal.Decimal)) {
	n := len(w.buf)
	slot := w.start
	for i := 0; i < w.count; i++ {
		fn(w.buf[slot])
		slot++
		if slot >= n {
			slot = 0
		}
	}
}

// slidingExtremum maintains the maximum (or minimum) over a sliding window
// of (index, value) pairs pushed in increasing index order, using a
// monotonic deque: O(1) amortized per push. Callers hold any lock they need.
type slidingExtremum struct {
	isMax  bool
	window int
	deque  []extremumEntry
	head   int // first live entry is deque[head]
}

type extremumEntry struct {
	index int
	value decimal.Decimal
}

func newSlidingExtremum(isMax bool, window int) slidingExtremum {
	e := slidingExtremum{isMax: isMax, window: window}
	if window > 0 {
		capacity := window
		if capacity > 1<<20 {
			capacity = 1 << 20
		}
		e.deque = make([]extremumEntry, 0, capacity)
	}
	return e
}

func (e *slidingExtremum) reset() {
	e.deque = e.deque[:0]
	e.head = 0
}

func (e *slidingExtremum) size() int { return len(e.deque) - e.head }

// front returns the current extremum: the value at the head of the deque.
func (e *slidingExtremum) front() (decimal.Decimal, bool) {
	if e.size() == 0 {
		return decimal.ZERO, false
	}
	return e.deque[e.head].value, true
}

// push adds (index, v), expiring entries older than the window and dropping
// back entries permanently dominated by v.
func (e *slidingExtremum) push(index int, v decimal.Decimal) {
	if e.window > 0 {
		earliest := index - e.window + 1
		for e.size() > 0 && e.deque[e.head].index < earliest {
			e.head++
		}
	}
	for e.size() > 0 {
		back := e.deque[len(e.deque)-1]
		if e.isMax {
			if !back.value.LTE(v) {
				break
			}
		} else if !back.value.GTE(v) {
			break
		}
		e.deque = e.deque[:len(e.deque)-1]
	}
	e.deque = append(e.deque, extremumEntry{index: index, value: v})
	if e.head == len(e.deque) {
		e.deque = e.deque[:0]
		e.head = 0
	} else if e.head >= 4096 {
		// Compact occasionally so memory stays O(window), not O(n).
		e.deque = append([]extremumEntry(nil), e.deque[e.head:]...)
		e.head = 0
	}
}

// recursiveSmoother evaluates a first-order recursive smoothing of a source
// indicator (EMA, MMA, RMA share this shape):
//
//	seed(window-1)      = SMA of source over [0, window-1]
//	seed(i) for i>seed  = combine(source(i), seed(i-1))
//
// Forward queries advance an iterative cursor, so a sequential scan costs
// O(1) amortized per index and O(1) extra memory for the cursor state.
// Sparse checkpoints (every checkpointInterval indices) make backward and
// random-access queries cheap: they recompute forward from the nearest
// checkpoint at or before the target instead of recursing to the seed, and
// they never disturb the forward cursor. Total memory is O(n/interval).
type recursiveSmoother struct {
	src           Indicator
	window        int
	windowDec     decimal.Decimal
	alpha         decimal.Decimal
	oneMinusAlpha decimal.Decimal
	mmaStyle      bool // MMA step: prev + alpha*(today-prev); otherwise alphaBlend

	mu          sync.Mutex
	lastIndex   int // -1 when nothing computed yet
	lastValue   decimal.Decimal
	checkpoints []smootherCheckpoint

	// recent ring: the last recentWindowSize computed values, so backward
	// queries within the recent past -- Calculate(i-1) after Calculate(i),
	// or replaying a short gap after another consumer advanced the cursor
	// -- stay O(1). Older backward queries fall back to checkpoints.
	recent      []decimal.Decimal
	recentHead  int
	recentCount int
	recentStart int
}

const recentWindowSize = 1024

func (s *recursiveSmoother) pushRecent(index int, value decimal.Decimal) {
	if s.recent == nil {
		s.recent = make([]decimal.Decimal, recentWindowSize)
	}
	if s.recentCount == 0 {
		s.recent[0] = value
		s.recentHead = 0
		s.recentCount = 1
		s.recentStart = index
		return
	}
	if s.recentCount < len(s.recent) {
		slot := s.recentHead + s.recentCount
		if slot >= len(s.recent) {
			slot -= len(s.recent)
		}
		s.recent[slot] = value
		s.recentCount++
		return
	}
	s.recent[s.recentHead] = value
	s.recentHead++
	if s.recentHead >= len(s.recent) {
		s.recentHead = 0
	}
	s.recentStart = index - len(s.recent) + 1
}

func (s *recursiveSmoother) recentValue(index int) (decimal.Decimal, bool) {
	if s.recentCount == 0 || index < s.recentStart || index > s.recentStart+s.recentCount-1 {
		return decimal.ZERO, false
	}
	slot := s.recentHead + (index - s.recentStart)
	if slot >= len(s.recent) {
		slot -= len(s.recent)
	}
	return s.recent[slot], true
}

type smootherCheckpoint struct {
	index int
	value decimal.Decimal
}

const smootherCheckpointInterval = 256

func newRecursiveSmoother(src Indicator, window int, alpha decimal.Decimal, mmaStyle bool) *recursiveSmoother {
	return &recursiveSmoother{
		src:           src,
		window:        window,
		windowDec:     decimal.NewFromInt(int64(window)),
		alpha:         alpha,
		oneMinusAlpha: decimal.ONE.Sub(alpha),
		mmaStyle:      mmaStyle,
		lastIndex:     -1,
	}
}

// step applies one recursive smoothing step.
func (s *recursiveSmoother) step(today, prev decimal.Decimal) decimal.Decimal {
	if s.mmaStyle {
		return prev.Add(s.alpha.Mul(today.Sub(prev)))
	}
	return today.Mul(s.alpha).Add(prev.Mul(s.oneMinusAlpha))
}

func (s *recursiveSmoother) seedValue() decimal.Decimal {
	sum := decimal.ZERO
	for i := 0; i < s.window; i++ {
		sum = sum.Add(s.src.Calculate(i))
	}
	return sum.Div(s.windowDec)
}

func (s *recursiveSmoother) storeCheckpoint(index int, value decimal.Decimal) {
	if n := len(s.checkpoints); n > 0 && s.checkpoints[n-1].index == index {
		s.checkpoints[n-1].value = value
		return
	}
	s.checkpoints = append(s.checkpoints, smootherCheckpoint{index: index, value: value})
}

func (s *recursiveSmoother) checkpointAtOrBefore(index int) (decimal.Decimal, int, bool) {
	i := sort.Search(len(s.checkpoints), func(i int) bool {
		return s.checkpoints[i].index > index
	}) - 1
	if i < 0 {
		return decimal.ZERO, 0, false
	}
	cp := s.checkpoints[i]
	return cp.value, cp.index, true
}

// calculate must be called with s.mu held.
func (s *recursiveSmoother) calculateLocked(index int) decimal.Decimal {
	seed := s.window - 1
	if index <= s.lastIndex {
		// Backward or repeat query: recompute from checkpoint without
		// disturbing the forward cursor.
		if index == s.lastIndex {
			return s.lastValue
		}
		if value, ok := s.recentValue(index); ok {
			return value
		}
		value, from, ok := s.checkpointAtOrBefore(index)
		if !ok {
			value = s.seedValue()
			from = seed
			if index == seed {
				return value
			}
		}
		for i := from + 1; i <= index; i++ {
			value = s.step(s.src.Calculate(i), value)
		}
		return value
	}

	// Forward query: advance the cursor iteratively.
	var prev decimal.Decimal
	start := s.lastIndex + 1
	if s.lastIndex < seed {
		prev = s.seedValue()
		s.storeCheckpoint(seed, prev)
		s.pushRecent(seed, prev)
		s.lastIndex = seed
		s.lastValue = prev
		if index == seed {
			return prev
		}
		start = seed + 1
	} else {
		prev = s.lastValue
	}
	for i := start; i <= index; i++ {
		prev = s.step(s.src.Calculate(i), prev)
		s.lastIndex = i
		s.pushRecent(i, prev)
		if (i-seed)%smootherCheckpointInterval == 0 {
			s.storeCheckpoint(i, prev)
		}
	}
	s.lastValue = prev
	return prev
}

// Calculate evaluates the smoother at index. Indices below window-1 return
// ZERO, matching the historical recursive implementations.
func (s *recursiveSmoother) Calculate(index int) decimal.Decimal {
	if index < 0 || s.src == nil || index < s.window-1 {
		return decimal.ZERO
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calculateLocked(index)
}
