package screener

// Golden and oracle tests for the -with-a / -with-c combinations. The reference
// outputs live in testdata/ when small enough to vendor; the two large ones
// (57,751 and 14,721 rows) stay outside the repo and are pinned by count plus
// sha256, with a head/tail row comparison when the reference files are present.

import (
	"bytes"
	"crypto/sha256"
	"encoding/csv"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"
)

const defaultGoldenDir = "/data/home/kube/.orca/bots/badger/bench/screener-golden"

// goldenDir returns the directory holding the reference's own output files, or
// "" when it is unavailable.
func goldenDir() string {
	dir := os.Getenv("FLYTRAP_GOLDEN_DIR")
	if dir == "" {
		dir = defaultGoldenDir
	}
	if _, err := os.Stat(dir); err != nil {
		return ""
	}
	return dir
}

func sha256Hex(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }

// assertGoldenBytes compares the encoded picks with a vendored golden file.
func assertGoldenBytes(t *testing.T, picks []Pick, name string) {
	t.Helper()
	readGolden(t, name) // skips the test when the file is absent
	var buf bytes.Buffer
	if err := WriteCSV(&buf, picks); err != nil {
		t.Fatalf("WriteCSV: %v", err)
	}
	want, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("read golden %s: %v", name, err)
	}
	if !bytes.Equal(buf.Bytes(), want) {
		t.Fatalf("%s: output differs from the golden (%d rows vs %d, first diff at byte %d)",
			name, len(picks), countLines(want)-1, firstDiff(buf.Bytes(), want))
	}
	t.Logf("%s: %d rows byte-identical, sha256 %s", name, len(picks), sha256Hex(buf.Bytes()))
}

func TestGoldenFullRangeWithA(t *testing.T) {
	cfg := DefaultConfig()
	cfg.WithA = true
	res := screenFullRange(t, "2024-03-11", "2026-11-27", cfg)
	assertGoldenBytes(t, res.Picks, "gobt_full_withA.csv")
	if mainN, gemN := Counts(res.Picks); len(res.Picks) != 955 || mainN != 684 || gemN != 271 {
		t.Fatalf("counts = %d (main %d / gem %d), want 955 (684 / 271)", len(res.Picks), mainN, gemN)
	}
	for _, p := range res.Picks {
		if !bytes.HasSuffix([]byte(p.Reasons), []byte("; A-ma5>ma20+slope")) {
			t.Fatalf("reasons lost the A suffix: %q", p.Reasons)
		}
	}
}

func TestGoldenSingleDayWithA(t *testing.T) {
	cfg := DefaultConfig()
	cfg.WithA = true
	res := screenFullRange(t, "2024-09-30", "2024-09-30", cfg)
	assertGoldenBytes(t, res.Picks, "gobt_day_20240930_withA.csv")
	if len(res.Picks) != 103 {
		t.Fatalf("single day -with-a = %d rows, want 103", len(res.Picks))
	}
}

// checkLargeGolden pins a combination whose output is too large to vendor: the
// row count and the sha256 of our own encoding, plus a head/tail comparison with
// the reference file when the golden directory is available.
func checkLargeGolden(t *testing.T, picks []Pick, name string, wantRows int, wantSHA string) {
	t.Helper()
	var buf bytes.Buffer
	if err := WriteCSV(&buf, picks); err != nil {
		t.Fatalf("WriteCSV: %v", err)
	}
	if len(picks) != wantRows {
		t.Fatalf("%s: %d rows, want %d", name, len(picks), wantRows)
	}
	if got := sha256Hex(buf.Bytes()); got != wantSHA {
		t.Fatalf("%s: sha256 %s, want %s", name, got, wantSHA)
	}
	if dir := goldenDir(); dir != "" {
		ref, err := os.ReadFile(filepath.Join(dir, name))
		if err == nil {
			if !bytes.Equal(buf.Bytes(), ref) {
				t.Fatalf("%s: output differs from the reference file (first diff at byte %d)", name, firstDiff(buf.Bytes(), ref))
			}
			t.Logf("%s: %d rows, byte-identical to %s", name, len(picks), filepath.Join(dir, name))
			return
		}
	}
	t.Logf("%s: %d rows, sha256 %s (reference file not available for a byte diff)", name, len(picks), wantSHA)
}

func TestGoldenFullWithC(t *testing.T) {
	cfg := DefaultConfig()
	cfg.WithC = true
	res := screenFullRange(t, "2024-03-11", "2026-11-27", cfg)
	checkLargeGolden(t, res.Picks, "gobt_full_withC.csv", 57751,
		"0362141728948ce650ce05b1fe2b67303778915e59a7faf222933ac61ed5d5eb")
	if mainN, gemN := Counts(res.Picks); mainN != 30693 || gemN != 27058 {
		t.Fatalf("split = main %d / gem %d, want 30693 / 27058", mainN, gemN)
	}
}

func TestGoldenFullWithAAndC(t *testing.T) {
	cfg := DefaultConfig()
	cfg.WithA = true
	cfg.WithC = true
	res := screenFullRange(t, "2024-03-11", "2026-11-27", cfg)
	checkLargeGolden(t, res.Picks, "gobt_full_withAC.csv", 14721,
		"8694bc97760c679026951c81455e35f8f12605a34b85b209a5d33c200cbc7217")
	if mainN, gemN := Counts(res.Picks); mainN != 7274 || gemN != 7447 {
		t.Fatalf("split = main %d / gem %d, want 7274 / 7447", mainN, gemN)
	}
}

// TestDateFloorMatchesBacktestEvents is the "same pool as the backtest" check:
// starting where the backtest's calendar starts (2024-06-11) reproduces the
// backtest event set exactly, with no extra flag.
func TestDateFloorMatchesBacktestEvents(t *testing.T) {
	path := os.Getenv("FLYTRAP_EVENTS_CSV")
	if path == "" {
		path = "/data/home/kube/.orca/bots/spider/bench/flytrap-v3/gobt/events_b_all_k20_none.csv"
	}
	f, err := os.Open(path)
	if err != nil {
		t.Skipf("backtest event set not available at %s: %v", path, err)
	}
	recs, err := csv.NewReader(f).ReadAll()
	f.Close()
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	want := map[[2]string]bool{}
	for i, r := range recs {
		if i == 0 || len(r) < 2 {
			continue
		}
		want[[2]string{r[0], r[1]}] = true
	}

	res := screenFullRange(t, "2024-06-11", "2026-10-26", DefaultConfig())
	got := map[[2]string]bool{}
	for _, p := range res.Picks {
		got[[2]string{p.Code, p.Date}] = true
	}
	if len(res.Picks) != 1447 || len(got) != len(res.Picks) {
		t.Fatalf("date-floor run = %d rows (%d unique), want 1447", len(res.Picks), len(got))
	}
	var missing, extra [][2]string
	for k := range want {
		if !got[k] {
			missing = append(missing, k)
		}
	}
	for k := range got {
		if !want[k] {
			extra = append(extra, k)
		}
	}
	if len(missing) != 0 || len(extra) != 0 {
		t.Fatalf("missing %d %v / extra %d %v", len(missing), headPairs(missing, 5), len(extra), headPairs(extra, 5))
	}
	t.Logf("date-floor run: 1447 rows, 0 missing / 0 extra against %s", filepath.Base(path))
}

// TestBranchCReasonTokens pins the C reasons format and the B-over-C precedence
// on a synthetic series, so the branch is exercised without the market data.
func TestBranchCReasonTokens(t *testing.T) {
	n := MinBars
	bars := synth(n, func(i int, b *Bar) {
		// A gentle 60-bar slide (~0.3% a bar) leaves close ~15% under the peak.
		px := 10.5 * math.Pow(0.997, float64(i-189))
		if i < 189 {
			px = 10.5
		}
		b.Open, b.High, b.Low, b.Close = px, px*1.004, px*0.996, px
	})
	// Last bar: bullish bounce on heavy volume, still well under the 60-bar high.
	prevClose := bars[n-2].Close
	last := &bars[n-1]
	last.Open = prevClose * 0.99
	last.Close = prevClose * 1.02
	last.High = last.Close * 1.002
	last.Low = last.Open * 0.995
	last.Volume = 300

	cfg := DefaultConfig()
	cfg.WithC = true
	res := ScreenSeries(mkSeries("sz300413", bars), cfg)
	if len(res.Picks) != 1 {
		t.Fatalf("got %d picks, want 1: %+v", len(res.Picks), res.Picks)
	}
	p := res.Picks[0]
	if !isCReason(p.Reasons) {
		t.Fatalf("reasons = %q, want a C token set", p.Reasons)
	}
	if p.IsNewHigh {
		t.Error("C rows must have is_new_high=0 unless Close also beats the 20-day high")
	}
	// Without -with-c the same bar is not a pick.
	if got := picksOf(mkSeries("sz300413", bars), DefaultConfig()); len(got) != 0 {
		t.Fatalf("branch C leaked into the default list: %+v", got)
	}
}

// isCReason reports whether reasons follow "dd-12.3%; yangxian; confirm2/3; gem".
func isCReason(s string) bool {
	var dd float64
	var plate string
	if _, err := fmt.Sscanf(s, "dd%f%%; yangxian; confirm", &dd); err != nil {
		return false
	}
	if i := bytes.LastIndexByte([]byte(s), ' '); i >= 0 {
		plate = s[i+1:]
	}
	return (plate == BoardMain || plate == BoardGem) && bytes.Contains([]byte(s), []byte("; confirm")) &&
		bytes.Contains([]byte(s), []byte("/3; "))
}

// TestYizibanOnBranchC pins the one-word split between the branches: B never
// emits such a bar, while C has no one-word filter, so the reference's withC run
// carries the same 4 soft one-word rows and they must be reproduced.
func TestYizibanOnBranchC(t *testing.T) {
	cfg := DefaultConfig()
	cfg.WithC = true
	res := screenFullRange(t, "2024-03-11", "2026-11-27", cfg)
	want := [][2]string{
		{"2025-06-17", "sh600775"},
		{"2025-08-25", "sh601006"},
		{"2026-02-09", "sh601985"},
		{"2026-02-12", "sz002272"},
	}
	var got [][2]string
	for _, p := range res.Picks {
		if p.IsYiziban {
			got = append(got, [2]string{p.Date, p.Code})
		}
	}
	if len(got) != len(want) {
		t.Fatalf("withC is_yiziban=1 rows = %d %v, want %d %v", len(got), got, len(want), want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("withC is_yiziban row %d = %v, want %v", i, got[i], want[i])
		}
	}
	// The default (B-only) list must never carry the flag.
	if base := screenFullRange(t, "2024-03-11", "2026-11-27", DefaultConfig()); base.Picks != nil {
		for _, p := range base.Picks {
			if p.IsYiziban {
				t.Fatalf("default list carries is_yiziban=1: %s %s", p.Date, p.Code)
			}
		}
	}
}

func headPairs(s [][2]string, n int) [][2]string {
	if len(s) < n {
		return s
	}
	return s[:n]
}
