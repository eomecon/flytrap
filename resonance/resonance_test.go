package resonance

import (
	"encoding/json"
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/eomecon/flytrap/market"
)

func trendCandles(n int, start, step float64) []market.Candle {
	candles := make([]market.Candle, n)
	for i := 0; i < n; i++ {
		close := start + step*float64(i)
		candles[i] = market.Candle{
			Time:   time.Unix(int64(1700000000+i*86400), 0),
			Open:   close - step*0.5,
			High:   close + 0.6,
			Low:    close - 0.6,
			Close:  close,
			Volume: 1000 + 20*float64(i),
		}
	}
	return candles
}

func flatCandles(n int, price float64) []market.Candle {
	candles := make([]market.Candle, n)
	for i := 0; i < n; i++ {
		candles[i] = market.Candle{
			Time:   time.Unix(int64(1700000000+i*86400), 0),
			Open:   price,
			High:   price,
			Low:    price,
			Close:  price,
			Volume: 1000,
		}
	}
	return candles
}

func TestUptrendIsBuy(t *testing.T) {
	candles := trendCandles(120, 10, 0.1)
	r, ok := Latest(candles, DefaultConfig())
	if !ok || !r.Ready {
		t.Fatal("result not ready")
	}
	if r.Direction != Buy {
		t.Fatalf("direction=%v score=%v alignment=%v", r.Direction, r.Score, r.Alignment)
	}
	if r.Score < 60 || r.Alignment < 0.75 {
		t.Fatalf("weak resonance: score=%v alignment=%v votes=%+v", r.Score, r.Alignment, r.Votes)
	}
	if r.StopLoss >= r.Close || r.StopLoss <= 0 {
		t.Fatalf("bad stop loss: close=%v stop=%v", r.Close, r.StopLoss)
	}
	if len(r.Votes) != 7 {
		t.Fatalf("votes=%d, want 7", len(r.Votes))
	}
}

func TestDowntrendIsSell(t *testing.T) {
	candles := trendCandles(120, 30, -0.1)
	r, ok := Latest(candles, DefaultConfig())
	if !ok || !r.Ready {
		t.Fatal("result not ready")
	}
	if r.Direction != Sell {
		t.Fatalf("direction=%v score=%v alignment=%v", r.Direction, r.Score, r.Alignment)
	}
	if r.Score > -60 || r.Alignment < 0.75 {
		t.Fatalf("weak resonance: score=%v alignment=%v votes=%+v", r.Score, r.Alignment, r.Votes)
	}
	if r.StopLoss <= r.Close {
		t.Fatalf("bad stop loss: close=%v stop=%v", r.Close, r.StopLoss)
	}
}

func TestFlatMarketIsNeutral(t *testing.T) {
	r, ok := Latest(flatCandles(120, 10), DefaultConfig())
	if !ok || !r.Ready {
		t.Fatal("result not ready")
	}
	if r.Direction != Neutral || math.Abs(r.Score) > 1e-9 {
		t.Fatalf("direction=%v score=%v", r.Direction, r.Score)
	}
	if r.StopLoss != 0 {
		t.Fatalf("neutral stop loss=%v, want 0", r.StopLoss)
	}
}

func TestWarmup(t *testing.T) {
	cfg := DefaultConfig()
	candles := trendCandles(40, 10, 0.1)
	results := Evaluate(candles, cfg)
	warmup := cfg.MACDSlow + cfg.MACDSignal - 2
	for i := 0; i < warmup; i++ {
		if results[i].Ready {
			t.Fatalf("results[%d] should not be ready", i)
		}
	}
	if !results[warmup].Ready {
		t.Fatalf("results[%d] should be ready", warmup)
	}
	if results[0].ATR != 0 {
		t.Fatalf("warmup ATR=%v, want 0 for JSON-friendly output", results[0].ATR)
	}
	if _, err := json.Marshal(results); err != nil {
		t.Fatalf("results should be JSON marshalable: %v", err)
	}
}

func TestATRFilter(t *testing.T) {
	cfg := DefaultConfig()
	cfg.MinATRPct = 100
	r, _ := Latest(trendCandles(120, 10, 0.1), cfg)
	if !r.Filtered {
		t.Fatal("expected ATR filter to trigger")
	}
	if r.Direction != Neutral {
		t.Fatalf("filtered direction=%v, want neutral", r.Direction)
	}
}

func TestReversedMACDParams(t *testing.T) {
	cfg := DefaultConfig()
	cfg.MACDFast = 26
	cfg.MACDSlow = 12
	results := Evaluate(trendCandles(50, 10, 0.1), cfg)
	warmup := 26 + cfg.MACDSignal - 2
	if results[warmup-1].Ready {
		t.Fatalf("results[%d] should not be ready", warmup-1)
	}
	if !results[warmup].Ready {
		t.Fatalf("results[%d] should be ready", warmup)
	}
}

func TestZeroConfigUsesDefaults(t *testing.T) {
	candles := trendCandles(120, 10, 0.1)
	a, _ := Latest(candles, Config{})
	b, _ := Latest(candles, DefaultConfig())
	if a.Direction != b.Direction || math.Abs(a.Score-b.Score) > 1e-9 {
		t.Fatalf("zero config mismatch: %v/%v vs %v/%v", a.Direction, a.Score, b.Direction, b.Score)
	}
}

func TestDisableIndicatorByWeight(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Weights.SAR = 0
	r, _ := Latest(trendCandles(120, 10, 0.1), cfg)
	for _, v := range r.Votes {
		if v.Indicator == "SAR" && v.Weight != 0 {
			t.Fatalf("SAR weight=%v, want 0", v.Weight)
		}
	}
}

func TestEmptyInput(t *testing.T) {
	if results := Evaluate(nil, DefaultConfig()); len(results) != 0 {
		t.Fatalf("len=%d, want 0", len(results))
	}
	if _, ok := Latest(nil, DefaultConfig()); ok {
		t.Fatal("Latest should report false for empty input")
	}
}

func TestDirectionString(t *testing.T) {
	if Buy.String() != "buy" || Sell.String() != "sell" || Neutral.String() != "neutral" {
		t.Fatalf("bad direction strings: %v %v %v", Buy, Sell, Neutral)
	}
}

// documentedWarmup mirrors the warm-up formula published in README.md so tests
// assert the documented contract instead of the implementation.
func documentedWarmup(cfg Config) int {
	cfg = normalizeConfig(cfg)
	return maxInt(
		maxInt(cfg.EMAFast, cfg.EMASlow)-1,
		effectiveMACDSlow(cfg)+cfg.MACDSignal-2,
		cfg.KDJPeriod-1,
		cfg.BOLLPeriod-1,
		cfg.ATRPeriod-1,
		cfg.RSIPeriod,
		cfg.OBVPeriod,
	)
}

// noisyCandles builds deterministic synthetic bars: no data files, no network.
func noisyCandles(n int) []market.Candle {
	candles := make([]market.Candle, n)
	price := 100.0
	for i := 0; i < n; i++ {
		drift := 0.05 * math.Sin(float64(i)/3)
		noise := 0.4 * math.Sin(float64(i)*1.7)
		close := price + drift + noise
		if close < 1 {
			close = 1
		}
		open := price
		candles[i] = market.Candle{
			Time:   time.Unix(int64(1700000000+i*86400), 0),
			Open:   open,
			High:   math.Max(open, close) + 0.2,
			Low:    math.Min(open, close) - 0.2,
			Close:  close,
			Volume: 1000 + 100*math.Sin(float64(i)/5) + 200,
		}
		price = close
	}
	return candles
}

func firstReadyIndex(results []Result) int {
	for i := range results {
		if results[i].Ready {
			return i
		}
	}
	return -1
}

func countReady(results []Result) int {
	ready := 0
	for i := range results {
		if results[i].Ready {
			ready++
		}
	}
	return ready
}

// checkNoNaNReady fails if any Ready bar carries a NaN score, alignment or vote.
func checkNoNaNReady(t *testing.T, label string, results []Result) {
	t.Helper()
	for i := range results {
		if !results[i].Ready {
			continue
		}
		r := results[i]
		if math.IsNaN(r.Score) || math.IsNaN(r.Alignment) {
			t.Fatalf("%s: results[%d] ready with NaN score=%v alignment=%v", label, i, r.Score, r.Alignment)
		}
		for _, v := range r.Votes {
			if math.IsNaN(v.Value) || math.IsNaN(v.Score) {
				t.Fatalf("%s: results[%d] ready with NaN vote %+v", label, i, v)
			}
		}
	}
}

func TestFastEMAWarmupNoNaN(t *testing.T) {
	pairs := [][2]int{{40, 12}, {120, 62}, {200, 62}}
	candles := noisyCandles(260)
	for _, p := range pairs {
		cfg := DefaultConfig()
		cfg.EMAFast, cfg.EMASlow = p[0], p[1]
		label := fmt.Sprintf("EMA %d/%d", p[0], p[1])
		results := Evaluate(candles, cfg)
		warmup := documentedWarmup(cfg)
		if got := firstReadyIndex(results); got != warmup {
			t.Fatalf("%s: first ready index=%d, want %d", label, got, warmup)
		}
		if got, want := countReady(results), len(results)-warmup; got != want {
			t.Fatalf("%s: ready bars=%d, want %d", label, got, want)
		}
		checkNoNaNReady(t, label, results)
		if _, err := json.Marshal(results); err != nil {
			t.Fatalf("%s: results should be JSON marshalable: %v", label, err)
		}
	}
}

func TestFastEMAWarmupBoundary(t *testing.T) {
	candles := noisyCandles(260)

	// EMASlow=12 keeps the MACD term at 33, so the documented warm-up is 33
	// until the fast EMA needs more bars than that.
	base := DefaultConfig()
	base.EMASlow = 12

	// 26/12 is one of the pairs the fix leaves untouched, so its Ready count is
	// the default warm-up behaviour to compare against.
	reference := base
	reference.EMAFast = 26
	refResults := Evaluate(candles, reference)
	refReady := countReady(refResults)

	atBoundary := base
	atBoundary.EMAFast = 34
	if got := documentedWarmup(atBoundary); got != 33 {
		t.Fatalf("EMA 34/12: warmup=%d, want 33", got)
	}
	results := Evaluate(candles, atBoundary)
	if got := firstReadyIndex(results); got != 33 {
		t.Fatalf("EMA 34/12: first ready index=%d, want 33", got)
	}
	if got := countReady(results); got != refReady {
		t.Fatalf("EMA 34/12: ready bars=%d, want %d (same as EMA 26/12)", got, refReady)
	}
	checkNoNaNReady(t, "EMA 34/12", results)

	pastBoundary := base
	pastBoundary.EMAFast = 35
	if got := documentedWarmup(pastBoundary); got != 34 {
		t.Fatalf("EMA 35/12: warmup=%d, want 34", got)
	}
	results = Evaluate(candles, pastBoundary)
	if got := firstReadyIndex(results); got != 34 {
		t.Fatalf("EMA 35/12: first ready index=%d, want 34", got)
	}
	if got, want := countReady(results), refReady-1; got != want {
		t.Fatalf("EMA 35/12: ready bars=%d, want %d (one extra warm-up bar)", got, want)
	}
	checkNoNaNReady(t, "EMA 35/12", results)
	if _, err := json.Marshal(results); err != nil {
		t.Fatalf("EMA 35/12: results should be JSON marshalable: %v", err)
	}
}

func TestWarmupUnchangedForNormalParams(t *testing.T) {
	// The fix must be a no-op for these pairs: max(EMAFast, EMASlow) == EMASlow,
	// so the first warm-up term is unchanged. wantWarmup holds the values the
	// pre-fix formula produced.
	pairs := [][2]int{{12, 26}, {26, 12}, {5, 35}, {60, 120}, {9, 9}}
	wantWarmup := map[[2]int]int{
		{12, 26}:  33,
		{26, 12}:  33,
		{5, 35}:   34,
		{60, 120}: 119,
		{9, 9}:    33,
	}
	candles := noisyCandles(260)
	for _, p := range pairs {
		cfg := DefaultConfig()
		cfg.EMAFast, cfg.EMASlow = p[0], p[1]
		label := fmt.Sprintf("EMA %d/%d", p[0], p[1])
		warmup := documentedWarmup(cfg)
		if warmup != wantWarmup[p] {
			t.Fatalf("%s: documented warmup=%d, want %d", label, warmup, wantWarmup[p])
		}
		results := Evaluate(candles, cfg)
		if got := firstReadyIndex(results); got != warmup {
			t.Fatalf("%s: first ready index=%d, want %d", label, got, warmup)
		}
		if got, want := countReady(results), len(results)-warmup; got != want {
			t.Fatalf("%s: ready bars=%d, want %d", label, got, want)
		}
	}
}
