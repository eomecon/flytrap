package screener

import "testing"

func TestClassifyBrackets(t *testing.T) {
	cases := []struct {
		raw   string
		board string
		gain  float64
	}{
		{"sh600017", BoardMain, 0.095},
		{"sh603283", BoardMain, 0.095}, // 60* covers 600/601/603/605
		{"sh601127", BoardMain, 0.095},
		{"sh605358", BoardMain, 0.095},
		{"sz000001", BoardMain, 0.095},
		{"sz001246", BoardMain, 0.095},
		{"sz002535", BoardMain, 0.095},
		{"sz003001", BoardMain, 0.095},
		{"sz300413", BoardGem, 0.19},
		{"sz301190", BoardGem, 0.19},
		{"sh688293", BoardGem, 0.19}, // 688* is labelled gem, not star

		// 北交所: excluded, and identified as such for reporting.
		{"bj830001", "", 0},
		{"bj430047", "", 0},
		{"bj920001", "", 0},
		{"sh830001", "", 0},

		// Prefix matches no rule: excluded and reported as unknown, never
		// defaulted to a threshold.
		{"sh900001", "", 0},
		{"sz200002", "", 0},
		{"sz123456", "", 0},
		{"sz999999", "", 0},
	}
	for _, c := range cases {
		board, gain := Classify(c.raw)
		if board != c.board || gain != c.gain {
			t.Errorf("Classify(%q) = (%q, %v), want (%q, %v)", c.raw, board, gain, c.board, c.gain)
		}
	}
}

func TestExclusionReason(t *testing.T) {
	for _, code := range []string{"bj830001", "sh830001", "sz430047", "bj920001"} {
		if got := Exclusion(code); got != BoardBSE {
			t.Errorf("Exclusion(%q) = %q, want %q", code, got, BoardBSE)
		}
	}
	for _, code := range []string{"sh900001", "sz123456", "sz999999"} {
		if got := Exclusion(code); got != BoardUnknown {
			t.Errorf("Exclusion(%q) = %q, want %q", code, got, BoardUnknown)
		}
	}
}

// TestGemThresholdIsNineteen pins the bracket split: the same +10% bar is a pick
// on main (9.5%) and not a pick on gem (19%).
func TestGemThresholdIsNineteen(t *testing.T) {
	const gain = 0.10
	mainPicks := ScreenSeries(mkSeries("sz002535", surgeSeries(10.0, 10.0*(1+gain), 2.5)), DefaultConfig())
	if len(mainPicks) != 1 {
		t.Fatalf("main +10%%: got %d picks, want 1", len(mainPicks))
	}
	if mainPicks[0].LimitPct != 9.5 {
		t.Errorf("main limit_pct = %v, want 9.5", mainPicks[0].LimitPct)
	}
	if got := ScreenSeries(mkSeries("sz300413", surgeSeries(10.0, 10.0*(1+gain), 2.5)), DefaultConfig()); len(got) != 0 {
		t.Fatalf("gem +10%%: got %d picks, want 0 (19%% threshold)", len(got))
	}

	gemPicks := ScreenSeries(mkSeries("sz300413", surgeSeries(10.0, 10.0*1.195, 2.5)), DefaultConfig())
	if len(gemPicks) != 1 {
		t.Fatalf("gem +19.5%%: got %d picks, want 1", len(gemPicks))
	}
	if gemPicks[0].LimitPct != 19 {
		t.Errorf("gem limit_pct = %v, want 19", gemPicks[0].LimitPct)
	}
	if gemPicks[0].Plate != BoardGem {
		t.Errorf("plate = %q, want %q", gemPicks[0].Plate, BoardGem)
	}
	// A +20% bar clears the gem threshold as well.
	if got := ScreenSeries(mkSeries("sh688293", surgeSeries(10.0, 12.0, 2.5)), DefaultConfig()); len(got) != 1 {
		t.Fatalf("688 +20%%: got %d picks, want 1", len(got))
	}
}
