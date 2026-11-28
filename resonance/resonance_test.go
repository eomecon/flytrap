package resonance

import (
	"encoding/json"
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
