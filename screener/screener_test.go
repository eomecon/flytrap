package screener

import (
	"math"
	"strings"
	"testing"
	"time"
)

// mkSeries builds a Series from bars with the board resolved from the code.
func mkSeries(code string, bars []Bar) *Series {
	board, gain := Classify(code)
	return &Series{Code: code, Board: board, Gain: gain, Bars: bars}
}

// synth builds n flat bars: close 10, 1% intraday range, volume 100. mutate may
// adjust individual bars; it must keep the series free of NaN-producing zeros.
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
	picks := ScreenSeries(mkSeries("sz002535", surgeSeries(10, 11, 2.5)), DefaultConfig())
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
	// A prior bar inside the 20-bar window sets the reference high at exactly 11.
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
	if got := ScreenSeries(mkSeries("sz002535", base(11)), DefaultConfig()); len(got) != 0 {
		t.Fatalf("Close == max20: got %d picks, want 0 (strict >)", len(got))
	}
	got := ScreenSeries(mkSeries("sz002535", base(11.01)), DefaultConfig())
	if len(got) != 1 {
		t.Fatalf("Close > max20: got %d picks, want 1", len(got))
	}
}

// TestVolumeRatioBoundary pins the inclusive >= 2.0 gate and the 5-bar window
// that excludes the current bar.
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
	if got := ScreenSeries(mkSeries("sz002535", build(200)), DefaultConfig()); len(got) != 1 {
		t.Fatalf("vol_ratio exactly 2.0: got %d picks, want 1 (>= is inclusive)", len(got))
	}
	if got := ScreenSeries(mkSeries("sz002535", build(199.99)), DefaultConfig()); len(got) != 0 {
		t.Fatalf("vol_ratio 1.9999: got %d picks, want 0", len(got))
	}
	// The current bar must not enter its own average: 200 against a 5-bar mean
	// that included itself would read 1.67 and miss the gate.
	picks := ScreenSeries(mkSeries("sz002535", build(200)), DefaultConfig())
	if math.Abs(picks[0].VolRatio-2) > 1e-12 {
		t.Errorf("vol_ratio = %v, want exactly 2 (5 prior bars only)", picks[0].VolRatio)
	}
}

// TestOneWordExclusion covers both 一字 shapes: High == Low, and a sub-0.5%
// range. Such a bar keeps its row in the output but must never be a live pick.
func TestOneWordExclusion(t *testing.T) {
	t.Run("high equals low", func(t *testing.T) {
		bars := synth(MinBars, func(i int, b *Bar) {
			if i == MinBars-1 {
				b.Open, b.High, b.Low, b.Close = 11, 11, 11, 11
				b.Volume = 300
			}
		})
		picks := ScreenSeries(mkSeries("sz002535", bars), DefaultConfig())
		if len(picks) != 1 {
			t.Fatalf("got %d rows, want 1 void row", len(picks))
		}
		if !picks[0].IsYiziban {
			t.Fatal("High == Low with a qualifying gain must be flagged is_yiziban=1")
		}
		if live := liveOnly(picks); len(live) != 0 {
			t.Fatalf("void row leaked into the live list: %+v", live)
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
		picks := ScreenSeries(mkSeries("sz002535", bars), DefaultConfig())
		if len(picks) != 1 || !picks[0].IsYiziban {
			t.Fatalf("sub-0.5%% range must be void: got %+v", picks)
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
		picks := ScreenSeries(mkSeries("sz002535", bars), DefaultConfig())
		if len(picks) != 1 {
			t.Fatalf("got %d rows, want 1", len(picks))
		}
		if picks[0].IsYiziban {
			t.Fatal("0.7% range must not be flagged 一字")
		}
	})

	t.Run("one-word without the other gates is not recorded", func(t *testing.T) {
		// A 一字 bar that gains only 0.3% is not a candidate at all, so it must
		// not appear as a void row either.
		bars := synth(MinBars, func(i int, b *Bar) {
			if i == MinBars-1 {
				b.Open, b.High, b.Low, b.Close = 10.03, 10.03, 10.03, 10.03
				b.Volume = 300
			}
		})
		if picks := ScreenSeries(mkSeries("sz002535", bars), DefaultConfig()); len(picks) != 0 {
			t.Fatalf("got %d rows, want 0: %+v", len(picks), picks)
		}
	})
}

// TestGainThresholdBoundary checks the gain gate on both sides for main.
func TestGainThresholdBoundary(t *testing.T) {
	if got := ScreenSeries(mkSeries("sz002535", surgeSeries(10, 10.9, 3)), DefaultConfig()); len(got) != 0 {
		t.Fatalf("+9.0%% on main: got %d picks, want 0", len(got))
	}
	if got := ScreenSeries(mkSeries("sz002535", surgeSeries(10, 10.96, 3)), DefaultConfig()); len(got) != 1 {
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
		px := 12 - float64(i-200)*0.01 // then a slide, so SMA5 < SMA20
		b.Open, b.High, b.Low, b.Close = px, px*1.005, px*0.995, px
	})
	// Last bar: +10% off the 20-day low, above the 20-day high, on 3x volume.
	prev := bars[MinBars-2].Close
	bars[MinBars-1].Open = prev
	bars[MinBars-1].Close = prev * 1.10
	bars[MinBars-1].High = prev * 1.10
	bars[MinBars-1].Low = prev * 0.999
	bars[MinBars-1].Volume = 300
	s := mkSeries("sz002535", bars)

	plain := ScreenSeries(s, DefaultConfig())
	if len(plain) != 1 {
		t.Fatalf("B alone: got %d picks, want 1", len(plain))
	}
	cfg := DefaultConfig()
	cfg.WithA = true
	if got := ScreenSeries(s, cfg); len(got) != 0 {
		t.Fatalf("-with-a on a declining tape: got %d picks, want 0", len(got))
	}
	if strings.Contains(plain[0].Reasons, "a:sma") {
		t.Errorf("a:sma token must only appear with -with-a: %q", plain[0].Reasons)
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
	got := ScreenSeries(mkSeries("sz002535", bars), cfg)
	if len(got) != 1 {
		t.Fatalf("got %d picks, want 1", len(got))
	}
	if !strings.HasSuffix(got[0].Reasons, "a:sma; main") {
		t.Errorf("reasons = %q, want it to end with \"a:sma; main\"", got[0].Reasons)
	}
}

// TestMinBarsGate pins the inclusive 250-bar gate and that the guard at index 21
// is used (a 21-bar series cannot be screened at all).
func TestMinBarsGate(t *testing.T) {
	short := surgeSeries(10, 11, 3)[:MinBars-1]
	if got := ScreenSeries(mkSeries("sz002535", short), DefaultConfig()); got != nil {
		t.Fatalf("%d bars: got %d picks, want none", MinBars-1, len(got))
	}
	if got := ScreenSeries(mkSeries("sz002535", surgeSeries(10, 11, 3)), DefaultConfig()); len(got) != 1 {
		t.Fatalf("exactly %d bars must be screened", MinBars)
	}
}

// TestDeterministic checks repeated screening yields identical rows.
func TestDeterministic(t *testing.T) {
	a := ScreenAll([]*Series{mkSeries("sz002535", surgeSeries(10, 11, 3)), mkSeries("sh600017", surgeSeries(10, 11, 2.5))}, DefaultConfig())
	b := ScreenAll([]*Series{mkSeries("sz002535", surgeSeries(10, 11, 3)), mkSeries("sh600017", surgeSeries(10, 11, 2.5))}, DefaultConfig())
	if len(a) != len(b) {
		t.Fatalf("len mismatch: %d vs %d", len(a), len(b))
	}
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("row %d differs: %+v vs %+v", i, a[i], b[i])
		}
	}
}

func liveOnly(picks []Pick) []Pick {
	out := picks[:0:0]
	for _, p := range picks {
		if !p.IsYiziban {
			out = append(out, p)
		}
	}
	return out
}
