package screener

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/eomecon/flytrap/indicator"
	"github.com/eomecon/flytrap/market"
)

// Trigger constants. These are ported from gobt/main.go and must not be tuned
// here: oneWordPx is the 一字 range threshold, and the B trigger guards bars at
// index 21 or later.
const (
	oneWordPx  = 0.005
	defaultVol = 2.0
	minBIndex  = 21
)

// Config is the screening configuration. Zero value is not usable: call
// DefaultConfig and adjust.
type Config struct {
	// VolK is the volume-ratio threshold of the B trigger (reference: 2.0).
	VolK float64
	// WithA additionally requires the A trend filter on top of B.
	WithA bool
}

// DefaultConfig returns the reference parameters (volk = 2.0, A off).
func DefaultConfig() Config { return Config{VolK: defaultVol} }

// Pick is one screened row. Void rows (一字) are kept with IsYiziban set so the
// CSV keeps a full audit trail while the terminal list shows only live picks.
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

// seriesIndicators holds the per-bar series the trigger needs. ma5/ma20 come
// from the indicator package; ret/maxC20/volRat are the reference's own
// arithmetic on the bars (see derive() in gobt/main.go).
type seriesIndicators struct {
	ma5     []float64
	ma20    []float64
	ret     []float64
	maxC20  []float64
	volRat  []float64
	closes  []float64
	candles []market.Candle
}

func newIndicators(bars []Bar) *seriesIndicators {
	n := len(bars)
	candles := make([]market.Candle, n)
	for i, b := range bars {
		candles[i] = market.Candle{Open: b.Open, High: b.High, Low: b.Low, Close: b.Close, Volume: b.Volume}
	}
	closes := market.Closes(candles)
	// Indicators come from flytrap's own package; nothing is reimplemented here.
	ind := &seriesIndicators{
		ma5:     indicator.SMA(closes, 5),
		ma20:    indicator.SMA(closes, 20),
		closes:  closes,
		candles: candles,
	}
	ind.ret = make([]float64, n)
	ind.maxC20 = make([]float64, n)
	ind.volRat = make([]float64, n)
	for i := 0; i < n; i++ {
		ind.ret[i], ind.maxC20[i], ind.volRat[i] = math.NaN(), math.NaN(), math.NaN()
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

// aFilter ports the A trend filter of gobt/main.go:436-441.
func aFilter(ind *seriesIndicators, i int) bool {
	if i < 3 || math.IsNaN(ind.ma5[i]) || math.IsNaN(ind.ma20[i]) || math.IsNaN(ind.ma20[i-1]) {
		return false
	}
	return ind.ma5[i] > ind.ma20[i] &&
		ind.ma5[i] > ind.ma5[i-1] &&
		ind.ma5[i-1] > ind.ma5[i-2] &&
		ind.ma5[i-2] > ind.ma5[i-3] &&
		ind.ma20[i] >= ind.ma20[i-1]
}

// ScreenSeries evaluates one code over all of its bars and returns every B
// trigger it fires, including 一字 rows (flagged, not counted as live picks).
func ScreenSeries(s *Series, cfg Config) []Pick {
	if s == nil || s.Board == "" || len(s.Bars) < MinBars {
		return nil
	}
	bars := s.Bars
	ind := newIndicators(bars)
	var out []Pick
	for i := minBIndex; i < len(bars); i++ {
		if math.IsNaN(ind.volRat[i]) || math.IsNaN(ind.ret[i]) || math.IsNaN(ind.maxC20[i]) {
			continue
		}
		b := bars[i]
		oneWord := b.High == b.Low || (b.High-b.Low)/bars[i-1].Close < oneWordPx
		live := ind.volRat[i] >= cfg.VolK && ind.ret[i] >= s.Gain && b.Close > ind.maxC20[i]
		if live && cfg.WithA {
			live = aFilter(ind, i)
		}
		if !live {
			continue
		}
		out = append(out, Pick{
			Date:      b.Date,
			Code:      s.Code,
			Close:     b.Close,
			PctChg:    ind.ret[i] * 100,
			VolRatio:  ind.volRat[i],
			IsNewHigh: true, // the trigger requires Close > max(Close[t-20..t-1])
			Plate:     s.Board,
			LimitPct:  s.Gain * 100,
			IsYiziban: oneWord,
			Reasons:   reasons(s.Board, ind.volRat[i], ind.ret[i], cfg.WithA),
		})
	}
	return out
}

// reasons renders the stable token set, e.g.
// "vol2.31x; chg+9.98%; newhigh20; main".
func reasons(board string, volRatio, ret float64, withA bool) string {
	toks := []string{
		fmt.Sprintf("vol%.2fx", volRatio),
		fmt.Sprintf("chg%+.2f%%", ret*100),
		"newhigh20",
	}
	if withA {
		toks = append(toks, "a:sma")
	}
	toks = append(toks, board)
	return strings.Join(toks, "; ")
}

// ScreenAll screens every series and returns the picks sorted by (date, code).
func ScreenAll(series []*Series, cfg Config) []Pick {
	var out []Pick
	for _, s := range series {
		out = append(out, ScreenSeries(s, cfg)...)
	}
	SortPicks(out)
	return out
}

// SortPicks orders picks deterministically: date, then code.
func SortPicks(p []Pick) {
	sort.SliceStable(p, func(i, j int) bool {
		if p[i].Date != p[j].Date {
			return p[i].Date < p[j].Date
		}
		return p[i].Code < p[j].Code
	})
}
