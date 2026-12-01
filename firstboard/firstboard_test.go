package firstboard

import (
	"strings"
	"testing"
	"time"

	"github.com/eomecon/flytrap/market"
)

func qualityFeatures() Features {
	return Features{
		Close: 10, High: 10, Low: 9.8,
		Ret20: -0.15, Amp20: 6, Flips: 4,
		VolRatio: 1.8, VolRatioPrev: 1.2,
		MACDHist: 0.20, MACDHistPrev: 0.10, DIF: 0.10, DIFPrev: 0.05,
		K: 40, D: 30, J: 60, JPrev: 55,
		OBVDev: 0.30, OBVDevPrev: 0.20,
		MA5Slope: 1.0, MA5SlopePrev: -2.0, MA20Slope: -3,
		TurnOK: true, TurnLowIdx: 3, TurnDD: -0.18,
		TurnVolx: 1.8, TurnPos: 0.85, TurnExt: 0.08,
	}
}

func TestClassifyTiers(t *testing.T) {
	cfg := DefaultConfig()
	f := qualityFeatures()

	a := classify(f, true, false, Sector{LimitUps: 6, Momentum5: 0.02, Breadth: 0.4}, cfg)
	if a.Quality != 7 || a.Tier != TierA || !a.Pass {
		t.Fatalf("strong sector = quality %d tier %v pass %v; want 7 A true", a.Quality, a.Tier, a.Pass)
	}
	if a.Pattern != PatternSmallTurn {
		t.Fatalf("pattern = %v, want small_turn", a.Pattern)
	}

	b := classify(f, true, false, Sector{LimitUps: 1, Momentum5: -0.07}, cfg)
	if b.Tier != TierB || !b.Pass {
		t.Fatalf("weak sector = tier %v pass %v; want B true", b.Tier, b.Pass)
	}

	f.VolRatioPrev = 2.0 // 量比不再放大，质量分降到 6
	c := classify(f, true, false, Sector{LimitUps: 6, Momentum5: 0.02}, cfg)
	if c.Quality != 6 || c.Tier != TierC || c.Pass {
		t.Fatalf("six conditions = quality %d tier %v pass %v; want 6 C false", c.Quality, c.Tier, c.Pass)
	}
}

func TestClassifyRejects(t *testing.T) {
	cfg := DefaultConfig()
	f := qualityFeatures()

	oneWord := classify(f, true, true, Sector{LimitUps: 6, Momentum5: 0.02}, cfg)
	if oneWord.Tier != TierNone || oneWord.Pass {
		t.Fatalf("one-word = tier %v pass %v; want none false", oneWord.Tier, oneWord.Pass)
	}

	notBoard := classify(f, false, false, Sector{LimitUps: 6, Momentum5: 0.02}, cfg)
	if notBoard.Tier != TierNone || notBoard.Pass {
		t.Fatalf("non-board = tier %v pass %v; want none false", notBoard.Tier, notBoard.Pass)
	}
}

func TestPatterns(t *testing.T) {
	cfg := DefaultConfig()
	f := qualityFeatures()

	f.Ret20 = -0.25
	if got := classify(f, true, false, Sector{LimitUps: 6, Momentum5: 0.02}, cfg).Pattern; got != PatternSuddenTurn {
		t.Fatalf("deep drop = %v, want sudden_turn", got)
	}

	f.Ret20 = 0.10
	if got := classify(f, true, false, Sector{LimitUps: 6, Momentum5: 0.02}, cfg).Pattern; got != PatternExtended {
		t.Fatalf("extended = %v, want extended", got)
	}

	f = qualityFeatures()
	f.Amp20 = 12
	got := classify(f, true, false, Sector{LimitUps: 6, Momentum5: 0.02}, cfg)
	if got.Pattern != PatternChoppy {
		t.Fatalf("high amplitude = %v, want choppy", got.Pattern)
	}
	if got.Quality != 6 || got.Tier != TierC {
		t.Fatalf("high amplitude = quality %d tier %v; want 6 C", got.Quality, got.Tier)
	}
}

func TestClassifyTurnGate(t *testing.T) {
	cfg := DefaultConfig()
	f := qualityFeatures()
	f.TurnOK = false
	f.TurnFail = []string{"拐头未放量", "未收阳"}

	r := classify(f, true, false, Sector{LimitUps: 6, Momentum5: 0.02}, cfg)
	if r.Quality != 7 || r.Tier != TierC || r.Pass {
		t.Fatalf("weak turn = quality %d tier %v pass %v; want 7 C false", r.Quality, r.Tier, r.Pass)
	}
	joined := strings.Join(r.Reasons, " ")
	if !strings.Contains(joined, "拐头质量不足") || !strings.Contains(joined, "未收阳") {
		t.Fatalf("reasons missing turn failure: %v", r.Reasons)
	}

	// 突然拐头的板本身就是拐头，不套用 5 日拐头门槛。
	f.Ret20 = -0.30
	if got := classify(f, true, false, Sector{LimitUps: 6, Momentum5: 0.02}, cfg); got.Tier != TierA {
		t.Fatalf("sudden turn = tier %v; want A", got.Tier)
	}
}

func TestTurnShape(t *testing.T) {
	cfg := DefaultConfig()
	n := 40
	candles := make([]market.Candle, n)
	for i := 0; i < n; i++ {
		candles[i] = market.Candle{
			Time:   time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, i),
			Open:   10, High: 10.2, Low: 9.8, Close: 10, Volume: 1_000_000,
		}
	}
	// 前 20 日高位 12，随后 5 日探底到 9.6，最后两日放量收阳。
	candles[19].High = 12
	pre := []market.Candle{
		{Open: 10.0, High: 10.1, Low: 9.9, Close: 9.9, Volume: 900_000},
		{Open: 9.9, High: 9.95, Low: 9.75, Close: 9.78, Volume: 700_000},
		{Open: 9.78, High: 9.8, Low: 9.6, Close: 9.65, Volume: 600_000},
		{Open: 9.66, High: 10.0, Low: 9.62, Close: 9.95, Volume: 1_300_000},
		{Open: 9.95, High: 10.15, Low: 9.9, Close: 10.1, Volume: 1_100_000},
	}
	for j, c := range pre {
		c.Time = candles[n-6+j].Time
		candles[n-6+j] = c
	}

	ok, lowIdx, dd, volx, pos, ext, fail := turnShape(candles, n-1, cfg)
	if !ok || len(fail) != 0 {
		t.Fatalf("turn should pass, fail = %v (lowIdx %d dd %.2f volx %.2f pos %.2f ext %.2f)",
			fail, lowIdx, dd, volx, pos, ext)
	}
	if lowIdx != 2 || volx < 1.15 || pos < 0.6 || ext > 0.2 {
		t.Fatalf("unexpected metrics: lowIdx %d volx %.2f pos %.2f ext %.2f", lowIdx, volx, pos, ext)
	}

	// 最后一日收阴则不成立。
	candles[n-2].Close = 9.7
	ok, _, _, _, _, _, fail = turnShape(candles, n-1, cfg)
	if ok || len(fail) == 0 {
		t.Fatalf("down close should fail, fail = %v", fail)
	}
}

func TestScoreOrder(t *testing.T) {
	cfg := DefaultConfig()
	f := qualityFeatures()
	a := classify(f, true, false, Sector{LimitUps: 6, Momentum5: 0.02}, cfg)
	b := classify(f, true, false, Sector{LimitUps: 1, Momentum5: -0.02}, cfg)
	f.VolRatioPrev = 2.0
	c := classify(f, true, false, Sector{LimitUps: 6, Momentum5: 0.02}, cfg)
	if !(score(a, Sector{LimitUps: 6, Momentum5: 0.02}) >
		score(b, Sector{LimitUps: 1, Momentum5: -0.02}) &&
		score(b, Sector{LimitUps: 1, Momentum5: -0.02}) > score(c, Sector{LimitUps: 6, Momentum5: 0.02})) {
		t.Fatal("score order A > B > C violated")
	}
}

func TestEntryGate(t *testing.T) {
	cfg := DefaultConfig()
	f := qualityFeatures()
	r := classify(f, true, false, Sector{LimitUps: 6, Momentum5: 0.02}, cfg)
	if !EntryGate(r, 10.5, cfg) {
		t.Fatal("5% gap should pass")
	}
	if EntryGate(r, 11.0, cfg) {
		t.Fatal("10% gap should fail")
	}
	if EntryGate(r, 0, cfg) {
		t.Fatal("unknown open should fail")
	}
	r.Pass = false
	if EntryGate(r, 10.5, cfg) {
		t.Fatal("non-pass should fail")
	}
}

func TestEvaluateFirstBoard(t *testing.T) {
	candles := flatCandles(59, 10)
	candles = append(candles, market.Candle{
		Time: time.Date(2026, 11, 24, 0, 0, 0, 0, time.UTC),
		Open: 10.2, High: 11, Low: 10.1, Close: 11, Volume: 2_000_000,
	})
	r, ok := Evaluate(candles, "600722", "金牛化工", Sector{}, DefaultConfig())
	if !ok || !r.Ready {
		t.Fatal("evaluate should be ready")
	}
	if !r.IsFirstBoard || r.OneWord {
		t.Fatalf("first board = %v one-word = %v; want true false", r.IsFirstBoard, r.OneWord)
	}
	if r.Date != "2026-11-24" {
		t.Fatalf("date = %s", r.Date)
	}
}

func TestEvaluateOneWord(t *testing.T) {
	candles := flatCandles(59, 10)
	candles = append(candles, market.Candle{
		Time: time.Date(2026, 11, 24, 0, 0, 0, 0, time.UTC),
		Open: 11, High: 11, Low: 11, Close: 11, Volume: 500_000,
	})
	r, ok := Evaluate(candles, "600722", "金牛化工", Sector{}, DefaultConfig())
	if !ok || !r.OneWord {
		t.Fatalf("one-word = %v ok = %v; want true", r.OneWord, ok)
	}
	if r.Pass {
		t.Fatal("one-word board must not pass")
	}
}

func TestEvaluatePriorLimitUp(t *testing.T) {
	candles := flatCandles(58, 10)
	candles = append(candles, market.Candle{
		Time: time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC),
		Open: 10.2, High: 11, Low: 10.1, Close: 11, Volume: 2_000_000,
	})
	candles = append(candles, market.Candle{
		Time: time.Date(2026, 11, 21, 0, 0, 0, 0, time.UTC),
		Open: 11, High: 11.5, Low: 10.9, Close: 11.4, Volume: 1_500_000,
	}, market.Candle{
		Time: time.Date(2026, 11, 24, 0, 0, 0, 0, time.UTC),
		Open: 11.4, High: 12.54, Low: 11.3, Close: 12.54, Volume: 2_500_000,
	})
	r, ok := Evaluate(candles, "600722", "金牛化工", Sector{}, DefaultConfig())
	if !ok {
		t.Fatal("evaluate should be ready")
	}
	if r.IsFirstBoard {
		t.Fatal("a limit-up within 20 bars must not be a first board")
	}
}

func TestEligible(t *testing.T) {
	cfg := DefaultConfig()
	if ok, _ := eligible("002542", "*ST中岩", cfg); ok {
		t.Fatal("ST should be excluded by default")
	}
	if ok, _ := eligible("920092", "汉鑫科技", cfg); ok {
		t.Fatal("Beijing exchange should be excluded by default")
	}
	if ok, _ := eligible("000831", "中国稀土", cfg); !ok {
		t.Fatal("main board should be eligible")
	}
	if ok, _ := eligible("300604", "长川科技", cfg); !ok {
		t.Fatal("ChiNext should be eligible")
	}

	cfg.IncludeST = true
	cfg.IncludeBJ = true
	if ok, _ := eligible("002542", "*ST中岩", cfg); !ok {
		t.Fatal("ST should be eligible when enabled")
	}
	if ok, _ := eligible("bj920092", "汉鑫科技", cfg); !ok {
		t.Fatal("Beijing exchange should be eligible when enabled")
	}
}

func TestCapPerIndustry(t *testing.T) {
	results := []Result{
		{Tier: TierA, Date: "2026-12-01", Industry: "小金属", Code: "000831"},
		{Tier: TierC, Date: "2026-12-01", Industry: "小金属", Code: "600259"},
		{Tier: TierA, Date: "2026-12-01", Industry: "小金属", Code: "000001"},
		{Tier: TierA, Date: "2026-12-01", Industry: "电力", Code: "603105"},
		{Tier: TierNone, Date: "2026-12-01", Industry: "小金属", Code: "000002"},
	}
	got := capPerIndustry(results, 2)
	if len(got) != 4 {
		t.Fatalf("len = %d, want 4", len(got))
	}
	if got[2].Code != "603105" {
		t.Fatalf("third kept row = %s, want 603105", got[2].Code)
	}
	for _, r := range got {
		if r.Code == "000001" {
			t.Fatal("third name in the same industry should be dropped")
		}
	}
	if last := got[len(got)-1]; last.Code != "000002" || last.Tier != TierNone {
		t.Fatalf("non-list row should pass through, got %s/%v", last.Code, last.Tier)
	}
}

func TestEvaluateNotEnoughBars(t *testing.T) {
	if _, ok := Evaluate(flatCandles(20, 10), "600722", "金牛化工", Sector{}, DefaultConfig()); ok {
		t.Fatal("20 bars must not be ready")
	}
}

func flatCandles(n int, price float64) []market.Candle {
	out := make([]market.Candle, n)
	for i := range out {
		out[i] = market.Candle{
			Time:   time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, i),
			Open:   price,
			High:   price * 1.005,
			Low:    price * 0.995,
			Close:  price,
			Volume: 1_000_000,
		}
	}
	return out
}
