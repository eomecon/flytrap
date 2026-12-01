package turnwatch

import (
	"testing"
	"time"

	"github.com/eomecon/flytrap/market"
)

// turnSeries 构造一段“横盘 → 探底 → 放量拐头 → 收阳上涨”的日 K。
func turnSeries() []market.Candle {
	n := 60
	candles := make([]market.Candle, n)
	for i := 0; i < n; i++ {
		candles[i] = market.Candle{
			Time:   time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, i),
			Open:   10, High: 10.2, Low: 9.8, Close: 10, Volume: 1_000_000,
		}
	}
	// 20 日窗口内的前高，制造探底空间。
	candles[45].High = 12

	pre := []market.Candle{
		{Open: 10.0, High: 10.1, Low: 9.9, Close: 9.9, Volume: 900_000},
		{Open: 9.9, High: 9.95, Low: 9.75, Close: 9.78, Volume: 700_000},
		{Open: 9.78, High: 9.8, Low: 9.4, Close: 9.5, Volume: 600_000},
		{Open: 9.55, High: 10.0, Low: 9.5, Close: 9.9, Volume: 1_300_000},
		{Open: 9.9, High: 10.15, Low: 9.85, Close: 10.1, Volume: 1_100_000},
	}
	for j, c := range pre {
		c.Time = candles[n-5+j].Time
		candles[n-5+j] = c
	}
	return candles
}

func TestEvaluateTurnWatch(t *testing.T) {
	candles := turnSeries()
	r, ok := Evaluate(candles, "600000", "测试股份", DefaultConfig())
	if !ok {
		t.Fatal("Evaluate should be ready")
	}
	f := r.Features
	if !f.ShapeOK || f.Shape != shapeTotal {
		t.Fatalf("shape should pass %d/%d, fail = %v", f.Shape, shapeTotal, f.ShapeFail)
	}
	if f.Quality < 6 {
		t.Fatalf("quality too low: %d/%d, fail = %v", f.Quality, qualityTotal, f.QualityFail)
	}
	if f.LowIdx != 2 || f.Volx < 1.25 || f.Pos < 0.65 || f.Ext > 0.10 {
		t.Fatalf("unexpected metrics: lowIdx %d volx %.2f pos %.2f ext %.2f",
			f.LowIdx, f.Volx, f.Pos, f.Ext)
	}
	if f.TurnDate != candles[58].Time.Format("2006-01-02") || f.DaysSinceTurn != 1 {
		t.Fatalf("turn day = %s (%d days ago)", f.TurnDate, f.DaysSinceTurn)
	}
	if f.LimitUp {
		t.Fatal("no limit-up expected")
	}
	if !r.Pass {
		t.Fatalf("should pass, shape fail %v quality fail %v", f.ShapeFail, f.QualityFail)
	}
}

func TestEvaluateRejectsLimitUp(t *testing.T) {
	candles := turnSeries()
	last := &candles[len(candles)-1]
	prev := candles[len(candles)-2].Close
	last.Close = prev * 1.096
	last.High = last.Close
	last.Open = prev * 1.03

	r, ok := Evaluate(candles, "600000", "测试股份", DefaultConfig())
	if !ok {
		t.Fatal("Evaluate should be ready")
	}
	if !r.Features.LimitUp {
		t.Fatal("limit-up day should be flagged")
	}
	if r.Pass {
		t.Fatal("limit-up day must not pass")
	}
	if got := Screen([]Input{{Code: "600000", Name: "测试股份", Candles: candles}}, DefaultConfig()); len(got) != 0 {
		t.Fatalf("Screen should drop limit-up names, got %d", len(got))
	}
}

func TestEvaluateRejectsNoBottom(t *testing.T) {
	candles := turnSeries()
	// 抹掉前高：20 日回撤不足，不构成探底。
	candles[45].High = 10.2
	r, ok := Evaluate(candles, "600000", "测试股份", DefaultConfig())
	if !ok {
		t.Fatal("Evaluate should be ready")
	}
	if r.Features.DD <= DefaultConfig().MinDD {
		t.Fatalf("expected a shallow pullback, got %.1f%%", r.Features.DD*100)
	}
	if r.Pass {
		t.Fatal("shallow pullback must not pass")
	}
}
