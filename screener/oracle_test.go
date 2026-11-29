package screener

// Tests in this file compare the package against the reference implementation.
// The golden CSVs in testdata/ are committed; the market data is not, so the
// data-driven tests skip when it is absent and `go test ./...` stays green
// anywhere. Every test in the package resolves the market-data directory through
// dataDir() below, i.e. from the single variable FLYTRAP_SCREENER_DATA.

import (
	"bytes"
	"encoding/csv"
	"math"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/eomecon/flytrap/indicator"
	"github.com/eomecon/flytrap/market"
)

const (
	// defaultDataDir is the snapshot the golden files were produced from.
	defaultDataDir = "/data/home/kube/.orca/bots/wasp/bench/flytrap-oos/data"

	// envDataDir is the only environment variable this package reads: the market
	// data directory. There is exactly one name for it, used by every data-driven
	// test (oracle, golden, hash-lock).
	envDataDir = "FLYTRAP_SCREENER_DATA"
)

// dataDir returns the market-data directory, or skips the test naming the
// variable and the resolved path. This is the only reader of the environment in
// the package.
func dataDir(t *testing.T) string {
	t.Helper()
	dir := os.Getenv(envDataDir)
	if dir == "" {
		dir = defaultDataDir
	}
	if _, err := os.Stat(dir); err != nil {
		t.Skipf("GOLDEN NOT VERIFIED: data dir missing (%s=%s)", envDataDir, dir)
	}
	return dir
}

// screenFullRange screens the whole snapshot the way the golden files were made.
func screenFullRange(t *testing.T, from, to string, cfg Config) Result {
	t.Helper()
	series, _, err := LoadDir(dataDir(t))
	if err != nil {
		t.Fatalf("LoadDir: %v", err)
	}
	cfg.From, cfg.To = from, to
	return ScreenAll(series, cfg)
}

// TestGoldenFullRange is the acceptance test: the full-range pick list must be
// byte-identical to the reference implementation's own output.
func TestGoldenFullRange(t *testing.T) {
	got := screenFullRange(t, "2024-03-11", "2026-11-27", DefaultConfig())
	readGolden(t, "gobt_full_v2_B.csv")
	var buf bytes.Buffer
	if err := WriteCSV(&buf, got.Picks); err != nil {
		t.Fatalf("WriteCSV: %v", err)
	}
	golden, err := os.ReadFile(filepath.Join("testdata", "gobt_full_v2_B.csv"))
	if err != nil {
		t.Fatalf("read golden: %v", err)
	}
	if !bytes.Equal(buf.Bytes(), golden) {
		t.Fatalf("full-range output differs from the golden: got %d rows, golden %d rows (first diff at byte %d)",
			len(got.Picks), countLines(golden)-1, firstDiff(buf.Bytes(), golden))
	}
	mainN, gemN := Counts(got.Picks)
	if len(got.Picks) != 1510 || mainN != 1075 || gemN != 435 {
		t.Fatalf("counts = %d (main %d / gem %d), want 1510 (1075 / 435)", len(got.Picks), mainN, gemN)
	}
	for _, p := range got.Picks {
		if p.IsYiziban {
			t.Fatalf("default list must never carry is_yiziban=1: %s %s", p.Date, p.Code)
		}
	}
}

// TestGoldenSingleDay pins the single-day output for 2024-09-30.
func TestGoldenSingleDay(t *testing.T) {
	got := screenFullRange(t, "2024-09-30", "2024-09-30", DefaultConfig())
	readGolden(t, "gobt_day_v2.csv")
	var buf bytes.Buffer
	if err := WriteCSV(&buf, got.Picks); err != nil {
		t.Fatalf("WriteCSV: %v", err)
	}
	golden, err := os.ReadFile(filepath.Join("testdata", "gobt_day_v2.csv"))
	if err != nil {
		t.Fatalf("read golden: %v", err)
	}
	if !bytes.Equal(buf.Bytes(), golden) {
		t.Fatalf("single-day output differs from the golden: got %d rows, want %d",
			len(got.Picks), countLines(golden)-1)
	}
	mainN, gemN := Counts(got.Picks)
	if len(got.Picks) != 103 || mainN != 71 || gemN != 32 {
		t.Fatalf("counts = %d (main %d / gem %d), want 103 (71 / 32)", len(got.Picks), mainN, gemN)
	}
}

// TestGoldenSplitAccountsForEveryRow checks the three-part acceptance: the 1,510
// picks are the 1,447 backtest events plus the head/tail rows the backtest's
// evaluation window never reached.
func TestGoldenSplitAccountsForEveryRow(t *testing.T) {
	rows := readGolden(t, "gobt_full_v2_B.csv")
	const oracleLo, oracleHi = "2024-06-11", "2026-10-26"
	head, inSpan, tail := 0, 0, 0
	for _, r := range rows {
		switch {
		case r[0] < oracleLo:
			head++
		case r[0] > oracleHi:
			tail++
		default:
			inSpan++
		}
	}
	t.Logf("golden rows: %d = head(<%s) %d + in-span %d + tail(>%s) %d", len(rows), oracleLo, head, inSpan, oracleHi, tail)
	if head+inSpan+tail != len(rows) || inSpan != 1447 || len(rows) != 1510 {
		t.Fatalf("split = %d + %d + %d, want head 41 + in-span 1447 + tail 22 = 1510", head, inSpan, tail)
	}
}

// TestYizibanCounters pins both 一字 denominators on the real data: 20 would-be
// picks blocked (19 hard + 1 soft) and 704 market-wide one-word bars (384 at or
// above the board threshold, 320 below it).
func TestYizibanCounters(t *testing.T) {
	res := screenFullRange(t, "2024-03-11", "2026-11-27", DefaultConfig())
	t.Logf("yiziban_excluded=%d (hard %d / soft %d) yiziban_market=%d (above %d / below %d) picks=%d",
		len(res.Excluded), res.YizibanHard, res.YizibanSoft,
		res.YizibanMarket, res.YizibanMarketAbove, res.YizibanMarketBelow, len(res.Picks))
	if res.YizibanHard != 19 || res.YizibanSoft != 1 || len(res.Excluded) != 20 {
		t.Fatalf("excluded counters = %d/%d (%d rows), want 19/1 (20 rows)",
			res.YizibanHard, res.YizibanSoft, len(res.Excluded))
	}
	if res.YizibanMarket != 704 || res.YizibanMarketAbove != 384 || res.YizibanMarketBelow != 320 {
		t.Fatalf("market counters = %d (%d above / %d below), want 704 (384 / 320)",
			res.YizibanMarket, res.YizibanMarketAbove, res.YizibanMarketBelow)
	}
	for _, e := range res.Excluded {
		if e.Date == "" || e.Code == "" {
			t.Fatalf("excluded row missing identity: %+v", e)
		}
	}
}

// TestSMAMatchesNaiveRecurrence proves indicator.SMA produces the same numbers
// as a from-scratch rolling mean on real bars, and reports the exact max
// absolute difference instead of assuming it is zero.
//
// indicator.SMA maintains a running sum (sum += values[i] - values[i-period]),
// while the check below re-adds each window from scratch. The two therefore
// differ by float rounding only; the test pins that bound and logs how many
// A-filter decisions that rounding could flip, which is why the library output
// is kept rather than a local reimplementation.
func TestSMAMatchesNaiveRecurrence(t *testing.T) {
	dir := dataDir(t)
	files, err := filepath.Glob(filepath.Join(dir, "*.csv"))
	if err != nil || len(files) == 0 {
		t.Fatalf("glob %s: %v (%d files)", dir, err, len(files))
	}
	sort.Strings(files)
	checked, aDiff := 0, 0
	max5, max20 := 0.0, 0.0
	for _, f := range files[:minInt(len(files), 40)] {
		bars, err := ReadCSV(f)
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		if len(bars) < MinBars {
			continue
		}
		candles := make([]market.Candle, len(bars))
		for i, b := range bars {
			candles[i] = market.Candle{Open: b.Open, High: b.High, Low: b.Low, Close: b.Close, Volume: b.Volume}
		}
		closes := market.Closes(candles)
		lib5 := indicator.SMA(closes, 5)
		lib20 := indicator.SMA(closes, 20)
		naive5 := naiveSMA(closes, 5)
		naive20 := naiveSMA(closes, 20)
		for i := range closes {
			if !math.IsNaN(naive5[i]) {
				if d := math.Abs(lib5[i] - naive5[i]); d > max5 {
					max5 = d
				}
			}
			if !math.IsNaN(naive20[i]) {
				if d := math.Abs(lib20[i] - naive20[i]); d > max20 {
					max20 = d
				}
			}
		}
		lib := &seriesIndicators{ma5: lib5, ma20: lib20}
		nv := &seriesIndicators{ma5: naive5, ma20: naive20}
		for i := 3; i < len(closes); i++ {
			if aOK(lib, i) != aOK(nv, i) {
				aDiff++
			}
		}
		checked++
	}
	if checked == 0 {
		t.Skip("no file with enough bars")
	}
	t.Logf("checked %d files: max|SMA5 diff|=%g max|SMA20 diff|=%g a-filter disagreements=%d",
		checked, max5, max20, aDiff)
	const tol = 1e-9
	if max5 > tol || max20 > tol {
		t.Errorf("indicator.SMA differs from the naive rolling mean beyond %g: SMA5 %g, SMA20 %g", tol, max5, max20)
	}
}

// TestUsesLibrarySMA pins that the screener consumes indicator.SMA and adds no
// SMA arithmetic of its own: its series are exactly the library's output.
func TestUsesLibrarySMA(t *testing.T) {
	dir := dataDir(t)
	files, err := filepath.Glob(filepath.Join(dir, "*.csv"))
	if err != nil || len(files) == 0 {
		t.Fatalf("glob %s: %v (%d files)", dir, err, len(files))
	}
	sort.Strings(files)
	bars, err := ReadCSV(files[0])
	if err != nil {
		t.Fatalf("%s: %v", files[0], err)
	}
	ind := newIndicators(bars)
	candles := make([]market.Candle, len(bars))
	for i, b := range bars {
		candles[i] = market.Candle{Open: b.Open, High: b.High, Low: b.Low, Close: b.Close, Volume: b.Volume}
	}
	closes := market.Closes(candles)
	for _, period := range []int{5, 20} {
		want := indicator.SMA(closes, period)
		got := ind.ma5
		if period == 20 {
			got = ind.ma20
		}
		for i := range want {
			if math.IsNaN(want[i]) && math.IsNaN(got[i]) {
				continue
			}
			if want[i] != got[i] {
				t.Fatalf("%s SMA%d bar %d: %v != library %v", files[0], period, i, got[i], want[i])
			}
		}
	}
}

// naiveSMA recomputes each window sum from scratch; it exists only as a test
// oracle for indicator.SMA and is not used by the screener.
func naiveSMA(values []float64, period int) []float64 {
	out := make([]float64, len(values))
	for i := range out {
		out[i] = math.NaN()
		if i < period-1 {
			continue
		}
		var sum float64
		for j := i - period + 1; j <= i; j++ {
			sum += values[j]
		}
		out[i] = sum / float64(period)
	}
	return out
}

// readGolden parses a vendored golden CSV into rows (header dropped). A missing
// golden is a repository error, not a reason to skip: the files are committed.
func readGolden(t *testing.T, name string) [][]string {
	t.Helper()
	f, err := os.Open(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("read golden %s: %v (the file is committed under screener/testdata)", name, err)
	}
	defer f.Close()
	recs, err := csv.NewReader(f).ReadAll()
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	if len(recs) < 1 {
		t.Fatalf("%s is empty", name)
	}
	return recs[1:]
}

func countLines(b []byte) int {
	n := 0
	for _, c := range b {
		if c == '\n' {
			n++
		}
	}
	return n
}

func firstDiff(a, b []byte) int {
	n := len(a)
	if len(b) < n {
		n = len(b)
	}
	for i := 0; i < n; i++ {
		if a[i] != b[i] {
			return i
		}
	}
	return n
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
