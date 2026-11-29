package screener

import (
	"fmt"
	"math"
	"sort"

	"github.com/eomecon/flytrap/indicator"
	"github.com/eomecon/flytrap/market"
)

// Trigger constants, ported from the reference implementation (gobt) and kept
// verbatim: oneWordPx is the 一字 range threshold, minBIndex is the first bar
// branch B may fire on, minCIndex / peakLookback define the C drawdown peak.
const (
	oneWordPx    = 0.005
	DefaultVolK  = 2.0
	minBIndex    = 21
	minCIndex    = 60
	ddLo         = -0.20
	ddHi         = -0.05
	peakLookback = 60 // peak = max(High[t-59..t]), today included
)

// Config is one screening run.
type Config struct {
	// VolK is the volume-ratio threshold of branch B (-volk, default 2.0).
	VolK float64
	// WithA additionally requires the A trend filter on every hit (-with-a).
	WithA bool
	// WithC adds branch C (pullback stabilisation) to the pick set (-with-c).
	WithC bool
	// From / To bound the output, inclusive; empty means open. Bars outside the
	// window still feed the indicators.
	From string
	To   string
}

// DefaultConfig returns the reference parameters: VolK 2.0, branch B only.
func DefaultConfig() Config { return Config{VolK: DefaultVolK} }

func (c Config) inRange(date string) bool {
	if c.From != "" && date < c.From {
		return false
	}
	if c.To != "" && date > c.To {
		return false
	}
	return true
}

// Pick is one screened row, mirroring the reference's CSV contract.
type Pick struct {
	Date      string
	Code      string
	Close     float64
	PctChg    float64
	VolRatio  float64
	IsNewHigh bool
	Plate     string
	LimitPct  float64
	IsYiziban bool
	Reasons   string
}

// Excluded is a 一字 bar that branch B would have picked but for the one-word
// rule. It is reported on the terminal only — never written to picks.csv.
type Excluded struct {
	Date   string
	Code   string
	PctChg float64
	Plate  string
	Hard   bool // true when High == Low, false for a sub-0.5% range
}

// Result is the outcome of a run: the pick list plus the 一字 bars branch B
// dropped, so the exclusion stays visible without polluting the CSV.
type Result struct {
	Picks []Pick
	// Excluded lists B candidates suppressed by the 一字 rule, in the same
	// order as the pick list (date, then raw volume ratio descending).
	Excluded []Excluded
	// YizibanHard counts exclusions with High == Low.
	YizibanHard int
	// YizibanSoft counts exclusions with a sub-0.5% range but High != Low.
	YizibanSoft int
	// YizibanMarket counts every 一字 bar in range (a market statistic, not an
	// exclusion): YizibanMarketAbove reached the board gain threshold,
	// YizibanMarketBelow did not and would have failed the gain gate anyway.
	YizibanMarket      int
	YizibanMarketAbove int
	YizibanMarketBelow int
}

// seriesIndicators holds the per-bar series the triggers need. Every indicator
// comes from flytrap's indicator package; only the plain price relations
// (ret / maxC20 / volRat / dd) are computed here, exactly as the reference does.
type seriesIndicators struct {
	ma5    []float64
	ma20   []float64
	hist   []float64
	rsi    []float64
	obv    []float64
	ret    []float64
	maxC20 []float64
	volRat []float64
	dd     []float64
}

func newIndicators(bars []Bar) *seriesIndicators {
	n := len(bars)
	candles := make([]market.Candle, n)
	for i, b := range bars {
		candles[i] = market.Candle{Open: b.Open, High: b.High, Low: b.Low, Close: b.Close, Volume: b.Volume}
	}
	closes := market.Closes(candles)
	ind := &seriesIndicators{
		ma5:  indicator.SMA(closes, 5),
		ma20: indicator.SMA(closes, 20),
		hist: indicator.MACD(closes, 12, 26, 9).HIST,
		rsi:  indicator.RSI(closes, 14),
		obv:  indicator.OBV(candles),
	}
	ind.ret = make([]float64, n)
	ind.maxC20 = make([]float64, n)
	ind.volRat = make([]float64, n)
	ind.dd = make([]float64, n)
	for i := 0; i < n; i++ {
		ind.ret[i], ind.maxC20[i], ind.volRat[i], ind.dd[i] = math.NaN(), math.NaN(), math.NaN(), math.NaN()
	}
	// ret[t] = Close[t]/Close[t-1] - 1
	for i := 1; i < n; i++ {
		if bars[i-1].Close > 0 {
			ind.ret[i] = bars[i].Close/bars[i-1].Close - 1
		}
	}
	// maxC20[t] = max(Close[t-20..t-1])
	for i := 20; i < n; i++ {
		mx := math.Inf(-1)
		for j := i - 20; j < i; j++ {
			mx = math.Max(mx, bars[j].Close)
		}
		ind.maxC20[i] = mx
	}
	// dd[t] = Close[t]/max(High[t-59..t]) - 1 — the 60-bar highest HIGH, today
	// included (not a close-based peak from the breakout bar).
	for i := minCIndex - 1; i < n; i++ {
		mx := math.Inf(-1)
		for j := i - (peakLookback - 1); j <= i; j++ {
			mx = math.Max(mx, bars[j].High)
		}
		if bars[i].Close > 0 {
			ind.dd[i] = bars[i].Close/mx - 1
		}
	}
	// volRat[t] = Volume[t] / mean(Volume[t-5..t-1]) — the 5 prior bars, the
	// current bar excluded. Summed directly (not via a rolling SMA) so the value
	// is bit-identical to the reference run this tool is reconciled against.
	for i := 5; i < n; i++ {
		var sum float64
		for j := i - 5; j < i; j++ {
			sum += bars[j].Volume
		}
		if avg := sum / 5; avg > 0 {
			ind.volRat[i] = bars[i].Volume / avg
		}
	}
	return ind
}

// aOK ports the A trend filter of the reference (gobt aOK).
func aOK(ind *seriesIndicators, i int) bool {
	if i < 3 || math.IsNaN(ind.ma5[i]) || math.IsNaN(ind.ma20[i]) || math.IsNaN(ind.ma20[i-1]) {
		return false
	}
	return ind.ma5[i] > ind.ma20[i] &&
		ind.ma5[i] > ind.ma5[i-1] &&
		ind.ma5[i-1] > ind.ma5[i-2] &&
		ind.ma5[i-2] > ind.ma5[i-3] &&
		ind.ma20[i] >= ind.ma20[i-1]
}

// cOK ports branch C of the reference (gobt cOK): a 5-20% pullback off the
// 60-bar high on a bullish candle, with at least two of three confirmations.
// It reports whether C fired, the drawdown, and how many confirmations agreed.
func cOK(ind *seriesIndicators, bars []Bar, i int) (ok bool, dd float64, cnt int) {
	if i < minCIndex || math.IsNaN(ind.dd[i]) {
		return false, math.NaN(), 0
	}
	r := bars[i]
	if ind.dd[i] < ddLo || ind.dd[i] > ddHi || r.Close <= r.Open {
		return false, math.NaN(), 0
	}
	// One comparison per confirmation, as in the reference: a single rising HIST.
	if !math.IsNaN(ind.hist[i]) && !math.IsNaN(ind.hist[i-1]) && ind.hist[i] > ind.hist[i-1] {
		cnt++
	}
	if !math.IsNaN(ind.rsi[i]) && !math.IsNaN(ind.rsi[i-1]) && ind.rsi[i] > ind.rsi[i-1] {
		cnt++
	}
	if i >= 20 {
		mx := math.Inf(-1)
		for j := i - 20; j < i; j++ {
			mx = math.Max(mx, ind.obv[j])
		}
		if ind.obv[i] > mx {
			cnt++
		}
	}
	return cnt >= 2, ind.dd[i], cnt
}

// ScreenSeries evaluates one code over all of its bars.
func ScreenSeries(s *Series, cfg Config) Result {
	if s == nil || s.Board == "" || len(s.Bars) < MinBars {
		return Result{}
	}
	bars := s.Bars
	ind := newIndicators(bars)
	var res Result
	for i := minBIndex; i < len(bars); i++ {
		r := bars[i]
		if !cfg.inRange(r.Date) {
			continue
		}
		prev := bars[i-1].Close
		if prev <= 0 {
			continue
		}
		ret := r.Close/prev - 1
		oneWord := r.High == r.Low || (r.High-r.Low)/prev < oneWordPx
		if oneWord {
			// Market statistic: every one-word bar in range, split by whether it
			// reached the board gain threshold. Bars below it could never be picks.
			res.YizibanMarket++
			if ret >= s.Gain {
				res.YizibanMarketAbove++
			} else {
				res.YizibanMarketBelow++
			}
		}

		// Branch B (default): volume surge + board gain + 20-day breakout.
		b := false
		if !math.IsNaN(ind.volRat[i]) && !math.IsNaN(ind.maxC20[i]) {
			b = ind.volRat[i] >= cfg.VolK && ret >= s.Gain && r.Close > ind.maxC20[i]
			if b && oneWord {
				// A 一字 bar is never listed. It is counted and kept aside so the
				// console can report how many signals the limit-up ate.
				b = false
				hard := r.High == r.Low
				if hard {
					res.YizibanHard++
				} else {
					res.YizibanSoft++
				}
				res.Excluded = append(res.Excluded, Excluded{
					Date: r.Date, Code: s.Code, PctChg: ret * 100, Plate: s.Board, Hard: hard,
				})
			}
		}

		// Branch C (opt-in): pullback off the 60-bar high, stabilising.
		var c bool
		var cdd float64
		var cCnt int
		if cfg.WithC {
			c, cdd, cCnt = cOK(ind, bars, i)
			if c && oneWord {
				// 一字 bars are excluded from C as well (B and C behave the same).
				c = false
			}
		}

		var hit bool
		var reasons string
		switch {
		case b:
			// A bar matching both B and C is classified as B (one row per bar).
			hit = true
			reasons = fmt.Sprintf("vol%.2fx; chg%+.2f%%; newhigh20; %s", ind.volRat[i], ret*100, s.Board)
		case cfg.WithC && c:
			hit = true
			reasons = fmt.Sprintf("dd%+.1f%%; yangxian; confirm%d/3; %s", cdd*100, cCnt, s.Board)
		}
		if !hit {
			continue
		}
		if cfg.WithA {
			if !aOK(ind, i) {
				continue
			}
			reasons += "; A-ma5>ma20+slope"
		}
		res.Picks = append(res.Picks, Pick{
			Date:      r.Date,
			Code:      s.Code,
			Close:     r.Close,
			PctChg:    ret * 100,
			VolRatio:  ind.volRat[i],
			IsNewHigh: !math.IsNaN(ind.maxC20[i]) && r.Close > ind.maxC20[i],
			Plate:     s.Board,
			LimitPct:  s.Gain * 100,
			// Always false: 一字 bars are dropped on both branches, so the column is
			// kept only to match the reference's output format.
			IsYiziban: false,
			Reasons:   reasons,
		})
	}
	return res
}

// ScreenAll screens every series and returns the merged result, ordered by
// date, then raw volume ratio descending, then code ascending.
func ScreenAll(series []*Series, cfg Config) Result {
	var out Result
	for _, s := range series {
		r := ScreenSeries(s, cfg)
		out.Picks = append(out.Picks, r.Picks...)
		out.Excluded = append(out.Excluded, r.Excluded...)
		out.YizibanHard += r.YizibanHard
		out.YizibanSoft += r.YizibanSoft
		out.YizibanMarket += r.YizibanMarket
		out.YizibanMarketAbove += r.YizibanMarketAbove
		out.YizibanMarketBelow += r.YizibanMarketBelow
	}
	out.Picks = Finalize(out.Picks)
	sort.SliceStable(out.Excluded, func(i, j int) bool {
		if out.Excluded[i].Date != out.Excluded[j].Date {
			return out.Excluded[i].Date < out.Excluded[j].Date
		}
		return out.Excluded[i].Code < out.Excluded[j].Code
	})
	return out
}

// Finalize orders picks the way the contract requires — date ascending, raw
// (unrounded) volume ratio descending, code ascending — and drops duplicate
// (date, code) rows so the key stays unique.
func Finalize(picks []Pick) []Pick {
	sort.SliceStable(picks, func(i, j int) bool {
		if picks[i].Date != picks[j].Date {
			return picks[i].Date < picks[j].Date
		}
		if picks[i].VolRatio != picks[j].VolRatio {
			return picks[i].VolRatio > picks[j].VolRatio
		}
		return picks[i].Code < picks[j].Code
	})
	out := picks[:0]
	for i, p := range picks {
		if i > 0 && p.Date == picks[i-1].Date && p.Code == picks[i-1].Code {
			continue
		}
		out = append(out, p)
	}
	return out
}

// Counts returns the per-plate totals of a pick list.
func Counts(picks []Pick) (main, gem int) {
	for _, p := range picks {
		switch p.Plate {
		case BoardMain:
			main++
		case BoardGem:
			gem++
		}
	}
	return main, gem
}

// Days returns the distinct dates in a pick list, ascending.
func Days(picks []Pick) []string {
	var days []string
	for i, p := range picks {
		if i == 0 || p.Date != picks[i-1].Date {
			days = append(days, p.Date)
		}
	}
	return days
}
