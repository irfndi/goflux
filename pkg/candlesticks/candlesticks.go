package candlesticks

import (
	"github.com/irfndi/goflux/pkg/decimal"
	"github.com/irfndi/goflux/pkg/series"
)

type Candle struct {
	Open  decimal.Decimal
	High  decimal.Decimal
	Low   decimal.Decimal
	Close decimal.Decimal
}

func NewCandle(c *series.Candle) Candle {
	if c == nil {
		return Candle{}
	}
	return Candle{
		Open:  c.OpenPrice,
		High:  c.MaxPrice,
		Low:   c.MinPrice,
		Close: c.ClosePrice,
	}
}

type Pattern int

const (
	None Pattern = iota
	Doji
	DragonflyDoji
	GravestoneDoji
	Hammer
	InvertedHammer
	HangingMan
	ShootingStar
	BullishEngulfing
	BearishEngulfing
	BullishHarami
	BearishHarami
	MorningStar
	EveningStar
	ThreeWhiteSoldiers
	ThreeBlackCrows
	SpinningTop
	Marubozu
	DojiStar
	PiercingLine
	DarkCloudCover
	BullishHaramiCross
	BearishHaramiCross
	BullishBeltHold
	BearishBeltHold
	BullishAbandonedBaby
	BearishAbandonedBaby
	BullishKicking
	BearishKicking
	TweezerBottom
	TweezerTop
)

type PatternDetector struct {
	series *series.TimeSeries
}

func NewPatternDetector(s *series.TimeSeries) *PatternDetector {
	return &PatternDetector{series: s}
}

func (pd *PatternDetector) GetCandle(index int) Candle {
	if index < 0 || index >= pd.Length() {
		return Candle{}
	}
	candle := pd.series.Candles[index]
	if candle == nil {
		return Candle{}
	}
	return NewCandle(candle)
}

func (pd *PatternDetector) Length() int {
	return len(pd.series.Candles)
}

// candleAt fetches Candles[index] like GetCandle but without the bounds
// check; callers must guarantee 0 <= index < Length().
func (pd *PatternDetector) candleAt(index int) Candle {
	candle := pd.series.Candles[index]
	if candle == nil {
		return Candle{}
	}
	return NewCandle(candle)
}

func (pd *PatternDetector) Detect(index int) Pattern {
	if index < 0 || index >= pd.Length() {
		return None
	}

	// Fetch each needed candle exactly once and precompute its derived
	// values once. A full-series scan calls Detect for every index, and
	// the previous implementation re-fetched index-1 in both the three-
	// and two-candle detectors and recomputed body/range/doji on the same
	// candles in nearly every pattern predicate. All comparisons below
	// use the same operands and operations as those predicates, in the
	// same priority order, so detected patterns are unchanged.
	current := makeFacts(pd.candleAt(index))

	if index >= 2 {
		first := makeFacts(pd.candleAt(index - 2))
		middle := makeFacts(pd.candleAt(index - 1))
		if p := detectThreeCandlePattern(current, first, middle); p != None {
			return p
		}
		if p := detectTwoCandlePattern(current, middle); p != None {
			return p
		}
	} else if index == 1 {
		prev := makeFacts(pd.candleAt(index - 1))
		if p := detectTwoCandlePattern(current, prev); p != None {
			return p
		}
	}

	return detectSingleCandlePattern(current)
}

// candleFacts holds a candle plus the derived values the pattern predicates
// repeatedly recomputed from it: body, range, shadows, doji-ness and
// direction. Each value is computed with the exact expression the original
// per-predicate helpers used.
type candleFacts struct {
	c       Candle
	body    decimal.Decimal
	rng     decimal.Decimal
	upper   decimal.Decimal
	lower   decimal.Decimal
	doji    bool
	bullish bool
	bearish bool
}

func makeFacts(c Candle) candleFacts {
	f := candleFacts{
		c:       c,
		body:    c.body(),
		rng:     c.candleRange(),
		upper:   c.upperShadow(),
		lower:   c.lowerShadow(),
		bullish: c.Close.GT(c.Open),
		bearish: c.Close.LT(c.Open),
	}
	f.doji = !f.rng.IsZero() && f.body.Div(f.rng).LT(decimal.New(0.1))
	return f
}

// isMarubozu mirrors the former Candle.isMarubozu using the precomputed
// body, range and shadows.
func (f candleFacts) isMarubozu() bool {
	if f.rng.IsZero() {
		return false
	}
	return f.body.Div(f.rng).GT(decimal.New(0.95)) &&
		f.upper.LT(f.body.Mul(decimal.New(0.05))) &&
		f.lower.LT(f.body.Mul(decimal.New(0.05)))
}

func detectSingleCandlePattern(c candleFacts) Pattern {
	if c.doji {
		if c.lower.GT(c.upper.Mul(decimal.New(2))) {
			return DragonflyDoji
		}
		if c.upper.GT(c.lower.Mul(decimal.New(2))) {
			return GravestoneDoji
		}
		return Doji
	}
	if c.rng.IsZero() {
		return None
	}

	// Shared ratios: Hammer, InvertedHammer, Marubozu and SpinningTop all
	// divided the same body/shadows by the same range.
	bodyRatio := c.body.Div(c.rng)
	upperRatio := c.upper.Div(c.rng)
	lowerRatio := c.lower.Div(c.rng)

	if lowerRatio.GTE(decimal.New(0.5)) && upperRatio.LTE(decimal.New(0.2)) && bodyRatio.LTE(decimal.New(0.35)) &&
		c.c.Open.Min(c.c.Close).GTE(c.c.Low.Add(c.rng.Mul(decimal.New(0.5)))) {
		return Hammer
	}
	if upperRatio.GTE(decimal.New(0.55)) && lowerRatio.LTE(decimal.New(0.2)) && bodyRatio.LTE(decimal.New(0.35)) &&
		c.c.Open.Max(c.c.Close).LTE(c.c.Low.Add(c.rng.Mul(decimal.New(0.5)))) {
		return InvertedHammer
	}
	if bodyRatio.GT(decimal.New(0.95)) &&
		c.upper.LT(c.body.Mul(decimal.New(0.05))) && c.lower.LT(c.body.Mul(decimal.New(0.05))) {
		return Marubozu
	}
	if bodyRatio.GT(decimal.New(0.1)) && bodyRatio.LT(decimal.New(0.3)) {
		return SpinningTop
	}
	// Long white candle, no lower shadow.
	if c.bullish && c.lower.LT(c.rng.Mul(decimal.New(0.05))) && c.body.GT(c.rng.Mul(decimal.New(0.7))) {
		return BullishBeltHold
	}
	// Long black candle, no upper shadow.
	if c.bearish && c.upper.LT(c.rng.Mul(decimal.New(0.05))) && c.body.GT(c.rng.Mul(decimal.New(0.7))) {
		return BearishBeltHold
	}
	return None
}

func detectTwoCandlePattern(current, prev candleFacts) Pattern {
	neitherDoji := !prev.doji && !current.doji

	if neitherDoji && current.bullish {
		prevMin := prev.c.Open.Min(prev.c.Close)
		prevMax := prev.c.Open.Max(prev.c.Close)
		if current.c.Open.LT(prevMin) && current.c.Close.GT(prevMax) {
			return BullishEngulfing
		}
	}
	if neitherDoji && current.bearish {
		prevMin := prev.c.Open.Min(prev.c.Close)
		prevMax := prev.c.Open.Max(prev.c.Close)
		if current.c.Open.GT(prevMax) && current.c.Close.LT(prevMin) {
			return BearishEngulfing
		}
	}

	bodyAtMost30PctOfPrev := current.body.LT(prev.body.Mul(decimal.New(0.3)))
	if neitherDoji && prev.bearish && current.bullish &&
		current.c.Open.GT(prev.c.Close) && current.c.Close.LT(prev.c.Open) && bodyAtMost30PctOfPrev {
		return BullishHarami
	}
	if neitherDoji && prev.bullish && current.bearish &&
		current.c.Open.LT(prev.c.Close) && current.c.Close.GT(prev.c.Open) && bodyAtMost30PctOfPrev {
		return BearishHarami
	}

	// Midpoint of the previous body, shared by PiercingLine and
	// DarkCloudCover (both computed this identical expression before).
	midpoint := prev.c.Open.Add(prev.c.Close).Div(decimal.New(2))
	if neitherDoji && prev.bearish && current.bullish &&
		current.c.Open.LT(prev.c.Low) && current.c.Close.GT(midpoint) && current.c.Close.LT(prev.c.Open) {
		return PiercingLine
	}
	if neitherDoji && prev.bullish && current.bearish &&
		current.c.Open.GT(prev.c.High) && current.c.Close.LT(midpoint) && current.c.Close.LT(prev.c.Open) {
		return DarkCloudCover
	}

	if current.doji && prev.bearish && current.c.Open.GT(prev.c.Close) && current.c.Open.LT(prev.c.Open) {
		return BullishHaramiCross
	}
	if current.doji && prev.bullish && current.c.Open.LT(prev.c.Close) && current.c.Open.GT(prev.c.Open) {
		return BearishHaramiCross
	}

	if prev.isMarubozu() && current.isMarubozu() {
		if prev.bearish && current.bullish && current.c.Open.GT(prev.c.Open) {
			return BullishKicking
		}
		if prev.bullish && current.bearish && current.c.Open.LT(prev.c.Open) {
			return BearishKicking
		}
	}

	if current.c.Low.EQ(prev.c.Low) && current.rng.GT(decimal.ZERO) {
		return TweezerBottom
	}
	if current.c.High.EQ(prev.c.High) && current.rng.GT(decimal.ZERO) {
		return TweezerTop
	}
	return None
}

func detectThreeCandlePattern(current, first, middle candleFacts) Pattern {
	// Shared by MorningStar and EveningStar.
	middleSmall := middle.body.LT(first.body.Mul(decimal.New(0.3)))
	middleInGap := middle.c.High.LT(first.c.Low) || middle.c.Low.GT(first.c.High)

	if !first.doji && !middle.doji && !current.doji &&
		first.bearish && middleSmall && current.bullish && middleInGap &&
		current.c.Open.GT(first.c.Close) && current.c.Close.GT(middle.c.High) {
		return MorningStar
	}
	if !first.doji && !middle.doji && !current.doji &&
		first.bullish && middleSmall && current.bearish && middleInGap &&
		current.c.Open.LT(first.c.Close) && current.c.Close.LT(middle.c.Low) {
		return EveningStar
	}

	if middle.doji && first.bearish && current.bullish &&
		middle.c.High.LT(first.c.Low) && current.c.Low.GT(middle.c.High) {
		return BullishAbandonedBaby
	}
	if middle.doji && first.bullish && current.bearish &&
		middle.c.Low.GT(first.c.High) && current.c.High.LT(middle.c.Low) {
		return BearishAbandonedBaby
	}
	return None
}

func (c Candle) body() decimal.Decimal {
	return c.Close.Sub(c.Open).Abs()
}

func (c Candle) upperShadow() decimal.Decimal {
	return c.High.Sub(c.Close.Max(c.Open))
}

func (c Candle) lowerShadow() decimal.Decimal {
	return c.Open.Min(c.Close).Sub(c.Low)
}

func (c Candle) candleRange() decimal.Decimal {
	return c.High.Sub(c.Low)
}

var patternNames = map[Pattern]string{
	Doji:                 "Doji",
	DragonflyDoji:        "Dragonfly Doji",
	GravestoneDoji:       "Gravestone Doji",
	Hammer:               "Hammer",
	InvertedHammer:       "Inverted Hammer",
	HangingMan:           "Hanging Man",
	ShootingStar:         "Shooting Star",
	BullishEngulfing:     "Bullish Engulfing",
	BearishEngulfing:     "Bearish Engulfing",
	BullishHarami:        "Bullish Harami",
	BearishHarami:        "Bearish Harami",
	MorningStar:          "Morning Star",
	EveningStar:          "Evening Star",
	ThreeWhiteSoldiers:   "Three White Soldiers",
	ThreeBlackCrows:      "Three Black Crows",
	SpinningTop:          "Spinning Top",
	Marubozu:             "Marubozu",
	DojiStar:             "Doji Star",
	PiercingLine:         "Piercing Line",
	DarkCloudCover:       "Dark Cloud Cover",
	BullishHaramiCross:   "Bullish Harami Cross",
	BearishHaramiCross:   "Bearish Harami Cross",
	BullishBeltHold:      "Bullish Belt-Hold",
	BearishBeltHold:      "Bearish Belt-Hold",
	BullishAbandonedBaby: "Bullish Abandoned Baby",
	BearishAbandonedBaby: "Bearish Abandoned Baby",
	BullishKicking:       "Bullish Kicking",
	BearishKicking:       "Bearish Kicking",
	TweezerBottom:        "Tweezer Bottom",
	TweezerTop:           "Tweezer Top",
}

func (p Pattern) String() string {
	if s, ok := patternNames[p]; ok {
		return s
	}
	return "None"
}
