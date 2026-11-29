package screener

import (
	"math"
	"strconv"
	"strings"
	"testing"
	"time"
)

// mkSeries builds a Series with the board resolved from the code.
func mkSeries(code string, bars []Bar) *Series {
	board, gain := Classify(code)
	return &Series{Code: code, Board: board, Gain: gain, Bars: bars}
}

// picksOf screens one series and returns the picks only.
func picksOf(s *Series, cfg Config) []Pick { return ScreenSeries(s, cfg).Picks }

// synth builds n flat bars: close 10, 1% intraday range, volume 100. mutate may
// adjust individual bars.
func synth(n int, mutate func(i int, b *Bar)) []Bar {
	bars := make([]Bar, n)
	day := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := range bars {
		bars[i] = Bar{
			Date:   day.AddDate(0, 0, i).Format("2006-01-02"),
			Open:   10,
			High:   10.05,
			Low:    9.95,
			Close:  10,
			Volume: 100,
		}
	}
	if mutate != nil {
		for i := range bars {
			mutate(i, &bars[i])
		}
	}
	return bars
}

// surgeSeries returns MinBars flat bars whose last bar jumps from prev to close
// on a volRatio-times volume, with a normal (non 一字) intraday range.
func surgeSeries(prev, close, volRatio float64) []Bar {
	return synth(MinBars, func(i int, b *Bar) {
		if i == MinBars-1 {
			b.Open = prev
			b.Close = close
			b.High = close
			b.Low = prev * 0.995
			b.Volume = 100 * volRatio
		}
	})
}

func TestTriggerSynthesisesPick(t *testing.T) {
	picks := picksOf(mkSeries("sz002535", surgeSeries(10, 11, 2.5)), DefaultConfig())
	if len(picks) != 1 {
		t.Fatalf("got %d picks, want 1: %+v", len(picks), picks)
	}
	p := picks[0]
	if p.IsYiziban {
		t.Error("normal-range surge must not be flagged 一字")
	}
	if !p.IsNewHigh {
		t.Error("is_new_high should be true: the trigger requires Close > max(Close[t-20..t-1])")
	}
	if math.Abs(p.PctChg-10) > 1e-9 {
		t.Errorf("pct_chg = %v, want 10", p.PctChg)
	}
	if math.Abs(p.VolRatio-2.5) > 1e-9 {
		t.Errorf("vol_ratio = %v, want 2.5", p.VolRatio)
	}
	want := "vol2.50x; chg+10.00%; newhigh20; main"
	if p.Reasons != want {
		t.Errorf("reasons = %q, want %q", p.Reasons, want)
	}
}

// TestNewHighBoundary pins the strict comparison: Close == max(Close[t-20..t-1])
// is NOT a breakout, one tick above is.
func TestNewHighBoundary(t *testing.T) {
	base := func(lastClose float64) []Bar {
		return synth(MinBars, func(i int, b *Bar) {
			if i == MinBars-11 {
				b.Close = 11
				b.High = 11
				b.Open = 10.9
				b.Low = 9.95
			}
			if i == MinBars-1 {
				b.Open = 10
				b.Close = lastClose
				b.High = math.Max(10.0, lastClose) + 0.001
				b.Low = 9.99
				b.Volume = 250
			}
		})
	}
	if got := picksOf(mkSeries("sz002535", base(11)), DefaultConfig()); len(got) != 0 {
		t.Fatalf("Close == max20: got %d picks, want 0 (strict >)", len(got))
	}
	if got := picksOf(mkSeries("sz002535", base(11.01)), DefaultConfig()); len(got) != 1 {
		t.Fatalf("Close > max20: got %d picks, want 1", len(got))
	}
}

// TestVolumeRatioBoundary pins the inclusive >= 2.0 gate, the 5-bar window that
// excludes the current bar, and that -volk moves the gate.
func TestVolumeRatioBoundary(t *testing.T) {
	build := func(lastVol float64) []Bar {
		return synth(MinBars, func(i int, b *Bar) {
			if i == MinBars-1 {
				b.Open = 10
				b.Close = 11
				b.High = 11
				b.Low = 10.9
				b.Volume = lastVol
			}
		})
	}
	if got := picksOf(mkSeries("sz002535", build(200)), DefaultConfig()); len(got) != 1 {
		t.Fatalf("vol_ratio exactly 2.0: got %d picks, want 1 (>= is inclusive)", len(got))
	}
	if got := picksOf(mkSeries("sz002535", build(199.99)), DefaultConfig()); len(got) != 0 {
		t.Fatalf("vol_ratio 1.9999: got %d picks, want 0", len(got))
	}
	picks := picksOf(mkSeries("sz002535", build(200)), DefaultConfig())
	if math.Abs(picks[0].VolRatio-2) > 1e-12 {
		t.Errorf("vol_ratio = %v, want exactly 2 (5 prior bars only)", picks[0].VolRatio)
	}
	if got := picksOf(mkSeries("sz002535", build(250)), Config{VolK: 3.0}); len(got) != 0 {
		t.Fatalf("-volk 3.0 with 2.5x volume: got %d picks, want 0", len(got))
	}
	if got := picksOf(mkSeries("sz002535", build(250)), DefaultConfig()); len(got) != 1 {
		t.Fatalf("-volk default with 2.5x volume: got %d picks, want 1", len(got))
	}
}

// TestOneWordExclusion covers both 一字 shapes and the below-threshold case.
// A 一字 bar is dropped from the list and counted, never emitted as a pick.
func TestOneWordExclusion(t *testing.T) {
	t.Run("high equals low", func(t *testing.T) {
		bars := synth(MinBars, func(i int, b *Bar) {
			if i == MinBars-1 {
				b.Open, b.High, b.Low, b.Close = 11, 11, 11, 11
				b.Volume = 300
			}
		})
		res := ScreenSeries(mkSeries("sz002535", bars), DefaultConfig())
		if len(res.Picks) != 0 {
			t.Fatalf("一字 row leaked into the list: %+v", res.Picks)
		}
		if res.YizibanHard != 1 || res.YizibanSoft != 0 {
			t.Fatalf("counters = hard %d soft %d, want 1/0", res.YizibanHard, res.YizibanSoft)
		}
	})

	t.Run("range under 0.5 percent", func(t *testing.T) {
		// prev close 10 -> range 0.03 is 0.3% (< 0.005), gain +10.1% clears 9.5%.
		bars := synth(MinBars, func(i int, b *Bar) {
			if i == MinBars-1 {
				b.Open = 11.00
				b.High = 11.02
				b.Low = 10.99
				b.Close = 11.01
				b.Volume = 300
			}
		})
		res := ScreenSeries(mkSeries("sz002535", bars), DefaultConfig())
		if len(res.Picks) != 0 {
			t.Fatalf("sub-0.5%% range must be dropped: %+v", res.Picks)
		}
		if res.YizibanSoft != 1 || res.YizibanHard != 0 {
			t.Fatalf("counters = hard %d soft %d, want 0/1", res.YizibanHard, res.YizibanSoft)
		}
	})

	t.Run("range just over 0.5 percent stays live", func(t *testing.T) {
		// range 0.07 on a close of 10 is 0.7% (>= 0.005) -> a normal pick.
		bars := synth(MinBars, func(i int, b *Bar) {
			if i == MinBars-1 {
				b.Open = 11.00
				b.High = 11.03
				b.Low = 10.96
				b.Close = 11.01
				b.Volume = 300
			}
		})
		res := ScreenSeries(mkSeries("sz002535", bars), DefaultConfig())
		if len(res.Picks) != 1 {
			t.Fatalf("got %d picks, want 1", len(res.Picks))
		}
		if res.Picks[0].IsYiziban {
			t.Fatal("0.7% range must not be flagged 一字")
		}
		if res.YizibanHard+res.YizibanSoft != 0 {
			t.Fatalf("counters = %d/%d, want 0/0", res.YizibanHard, res.YizibanSoft)
		}
	})

	t.Run("low amplitude below the gain threshold is not a void", func(t *testing.T) {
		// A 一字 bar that gains only 0.3% is not a candidate at all: it must not be
		// counted as an excluded 一字 pick.
		bars := synth(MinBars, func(i int, b *Bar) {
			if i == MinBars-1 {
				b.Open, b.High, b.Low, b.Close = 10.03, 10.03, 10.03, 10.03
				b.Volume = 300
			}
		})
		res := ScreenSeries(mkSeries("sz002535", bars), DefaultConfig())
		if len(res.Picks) != 0 || res.YizibanHard != 0 || res.YizibanSoft != 0 {
			t.Fatalf("got picks %d counters %d/%d, want 0/0/0", len(res.Picks), res.YizibanHard, res.YizibanSoft)
		}
	})
}

// TestGainThresholdBoundary checks the gain gate on both sides for main.
func TestGainThresholdBoundary(t *testing.T) {
	if got := picksOf(mkSeries("sz002535", surgeSeries(10, 10.9, 3)), DefaultConfig()); len(got) != 0 {
		t.Fatalf("+9.0%% on main: got %d picks, want 0", len(got))
	}
	if got := picksOf(mkSeries("sz002535", surgeSeries(10, 10.96, 3)), DefaultConfig()); len(got) != 1 {
		t.Fatalf("+9.6%% on main: got %d picks, want 1", len(got))
	}
}

// TestWithAFilter pins the optional A filter: a declining tape can still break
// out on volume (its SMA5 is not rising for three bars), and -with-a drops it.
func TestWithAFilter(t *testing.T) {
	bars := synth(MinBars, func(i int, b *Bar) {
		if i < 200 {
			px := 10 + float64(i)*0.01 // steady rise: SMA5 above SMA20
			b.Open, b.High, b.Low, b.Close = px, px*1.005, px*0.995, px
			return
		}
		px := 12 - float64(i-200)*0.01 // then a slide
		b.Open, b.High, b.Low, b.Close = px, px*1.005, px*0.995, px
	})
	prev := bars[MinBars-2].Close
	bars[MinBars-1].Open = prev
	bars[MinBars-1].Close = prev * 1.10
	bars[MinBars-1].High = prev * 1.10
	bars[MinBars-1].Low = prev * 0.999
	bars[MinBars-1].Volume = 300
	s := mkSeries("sz002535", bars)

	plain := picksOf(s, DefaultConfig())
	if len(plain) != 1 {
		t.Fatalf("B alone: got %d picks, want 1", len(plain))
	}
	cfg := DefaultConfig()
	cfg.WithA = true
	if got := picksOf(s, cfg); len(got) != 0 {
		t.Fatalf("-with-a on a declining tape: got %d picks, want 0", len(got))
	}
	if strings.Contains(plain[0].Reasons, "A-ma5") {
		t.Errorf("A token must only appear with -with-a: %q", plain[0].Reasons)
	}
}

func TestWithATokenOnPassingTrend(t *testing.T) {
	bars := synth(MinBars, func(i int, b *Bar) {
		px := 10 + float64(i)*0.02
		b.Open, b.High, b.Low, b.Close = px, px*1.005, px*0.995, px
	})
	prev := bars[MinBars-2].Close
	bars[MinBars-1].Open = prev
	bars[MinBars-1].Close = prev * 1.10
	bars[MinBars-1].High = prev * 1.10
	bars[MinBars-1].Low = prev * 0.999
	bars[MinBars-1].Volume = 300
	cfg := DefaultConfig()
	cfg.WithA = true
	got := picksOf(mkSeries("sz002535", bars), cfg)
	if len(got) != 1 {
		t.Fatalf("got %d picks, want 1", len(got))
	}
	if !strings.HasSuffix(got[0].Reasons, "main; A-ma5>ma20+slope") {
		t.Errorf("reasons = %q, want it to end with the A suffix", got[0].Reasons)
	}
}

// TestWarmupGate pins the 21-bar floor (a series that short is never screened)
// and the inclusive 250-bar load gate.
func TestWarmupGate(t *testing.T) {
	short := surgeSeries(10, 11, 3)[:minBIndex]
	if got := picksOf(mkSeries("sz002535", short), DefaultConfig()); got != nil {
		t.Fatalf("%d bars: got %d picks, want none", minBIndex, len(got))
	}
	if got := picksOf(mkSeries("sz002535", surgeSeries(10, 11, 3)), DefaultConfig()); len(got) != 1 {
		t.Fatalf("exactly %d bars must be screened", MinBars)
	}
}

// TestSortAndDedup pins the contract ordering: date asc, raw vol_ratio desc,
// code asc, one row per (date, code).
func TestSortAndDedup(t *testing.T) {
	raw := []Pick{
		{Date: "2024-09-30", Code: "sz002535", VolRatio: 3.5249},
		{Date: "2024-09-30", Code: "sh688702", VolRatio: 3.5241},
		{Date: "2024-09-30", Code: "sh688599", VolRatio: 3.5247},
		{Date: "2024-09-30", Code: "sz002535", VolRatio: 3.5249}, // duplicate
		{Date: "2024-09-29", Code: "sz000001", VolRatio: 2.10},
	}
	got := Finalize(append([]Pick(nil), raw...))
	if len(got) != 4 {
		t.Fatalf("got %d rows, want 4 after dedupe", len(got))
	}
	wantCodes := []string{"sz000001", "sz002535", "sh688599", "sh688702"}
	for i, want := range wantCodes {
		if got[i].Code != want {
			t.Fatalf("row %d = %s, want %s (order must use the raw ratio)", i, got[i].Code, want)
		}
	}
	// All three print as 3.52: only the raw ratio can separate them, so a sort on
	// the printed value would not reproduce this order.
	for _, p := range got[1:] {
		if s := strconv.FormatFloat(p.VolRatio, 'f', 2, 64); s != "3.52" {
			t.Fatalf("fixture no longer exercises the 2-dp tie: %s prints %s", p.Code, s)
		}
	}
}

// TestDeterministic checks repeated screening yields identical rows.
func TestDeterministic(t *testing.T) {
	a := ScreenAll([]*Series{mkSeries("sz002535", surgeSeries(10, 11, 3)), mkSeries("sh600017", surgeSeries(10, 11, 2.5))}, DefaultConfig())
	b := ScreenAll([]*Series{mkSeries("sz002535", surgeSeries(10, 11, 3)), mkSeries("sh600017", surgeSeries(10, 11, 2.5))}, DefaultConfig())
	if len(a.Picks) != len(b.Picks) {
		t.Fatalf("len mismatch: %d vs %d", len(a.Picks), len(b.Picks))
	}
	for i := range a.Picks {
		if a.Picks[i] != b.Picks[i] {
			t.Fatalf("row %d differs: %+v vs %+v", i, a.Picks[i], b.Picks[i])
		}
	}
}
