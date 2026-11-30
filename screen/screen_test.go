package screen

import "testing"

func TestClassifyPriorities(t *testing.T) {
	cfg := DefaultConfig()

	oneWord := Features{HasOneWord: true, TurnedUp: true, VolRatio: 1}
	if kind, pass := classify(oneWord, cfg); kind != KindLimitBoard || pass {
		t.Fatalf("one-word board = %v, %v", kind, pass)
	}

	noTurn := Features{Pos: 0.5, VolRatio: 1, TurnedUp: false, MA20Slope: 0.1}
	if kind, pass := classify(noTurn, cfg); kind != KindUnknown || pass {
		t.Fatalf("no turn-up = %v, %v", kind, pass)
	}
}

func TestClassifyAbandonedBeforeWeakRebound(t *testing.T) {
	cfg := DefaultConfig()
	f := Features{
		VolRatio:  cfg.DeadVol - 0.1,
		NewLow:    true,
		ObvDiv:    false,
		ObvEff:    cfg.WeakEff - 0.05,
		MA20Slope: -0.2,
	}
	kind, pass := classify(f, cfg)
	if kind != KindAbandoned || pass {
		t.Fatalf("dead-volume new low = %v, %v; want abandoned", kind, pass)
	}
}

func TestClassifyAbsorbAndRangeCost(t *testing.T) {
	cfg := DefaultConfig()

	absorb := Features{
		Pos: 0.2, Drawdown: -0.3, VolRatio: 1.0, AmpExpand: 1.1,
		LowerWick: 0.5, NewLow: false, ObvEff: 0.5, VR: 1.2,
		TurnedUp: true, MA20Slope: 0.1,
	}
	if kind, pass := classify(absorb, cfg); kind != KindAbsorb || !pass {
		t.Fatalf("absorb case = %v, %v", kind, pass)
	}

	rangeCost := Features{
		Pos: 0.5, Disp: 0.03, VolRatio: 1.0, AmpExpand: 1.0,
		ObvEff: 0.4, VR: 1.05, TurnedUp: true, MA20Slope: 0.1,
	}
	if kind, pass := classify(rangeCost, cfg); kind != KindRangeCost || !pass {
		t.Fatalf("range cost case = %v, %v", kind, pass)
	}
}

func TestRankScoreLexicographic(t *testing.T) {
	worst := Features{MA20Slope: -100, ObvEff: 0}
	best := Features{MA20Slope: 100, ObvEff: 1}

	cases := []struct {
		name string
		a    Result
		b    Result
	}{
		{
			"pass beats all lower tiers",
			Result{Ready: true, Pass: true, Kind: KindWeakRebound, Features: worst},
			Result{Ready: true, Kind: KindAbsorb, Features: best},
		},
		{
			"turn-up beats kind and features",
			Result{Ready: true, Kind: KindWeakRebound, Features: Features{TurnedUp: true, MA20Slope: -100, ObvEff: 0}},
			Result{Ready: true, Kind: KindAbsorb, Features: best},
		},
		{
			"kind beats slope and efficiency",
			Result{Ready: true, Kind: KindAbsorb, Features: worst},
			Result{Ready: true, Kind: KindAbandoned, Features: best},
		},
		{
			"slope beats efficiency",
			Result{Ready: true, Kind: KindUnknown, Features: Features{MA20Slope: 0.5}},
			Result{Ready: true, Kind: KindUnknown, Features: Features{MA20Slope: 0.3, ObvEff: 1}},
		},
		{
			"efficiency is the last tie-breaker",
			Result{Ready: true, Kind: KindUnknown, Features: Features{ObvEff: 0.6}},
			Result{Ready: true, Kind: KindUnknown, Features: Features{ObvEff: 0.5}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if RankScore(tc.a) <= RankScore(tc.b) {
				t.Fatalf("RankScore(a)=%v should exceed RankScore(b)=%v", RankScore(tc.a), RankScore(tc.b))
			}
		})
	}

	if got := RankScore(Result{}); got != 0 {
		t.Fatalf("not-ready RankScore = %v, want 0", got)
	}
}
