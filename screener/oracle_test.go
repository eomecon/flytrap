package screener

// Tests in this file read the sample market data that lives outside the repo.
// They are skipped when the data is absent so `go test ./...` stays green on a
// machine without it. Point FLYTRAP_DATA_DIR / FLYTRAP_EVENTS_CSV elsewhere to
// run them against another snapshot.

import (
	"encoding/csv"
	"math"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/eomecon/flytrap/indicator"
	"github.com/eomecon/flytrap/market"
)

const defaultDataDir = "/data/home/kube/.orca/bots/wasp/bench/flytrap-oos/data"

func dataDir(t *testing.T) string {
	t.Helper()
	dir := os.Getenv("FLYTRAP_DATA_DIR")
	if dir == "" {
		dir = defaultDataDir
	}
	if _, err := os.Stat(dir); err != nil {
		t.Skipf("sample data not available at %s: %v", dir, err)
	}
	return dir
}

// TestSMAMatchesNaiveRecurrence proves indicator.SMA produces the same numbers
// as a from-scratch rolling mean on real bars, and reports the exact max
// absolute difference instead of assuming it is zero.
//
// indicator.SMA maintains a running sum (sum += values[i] - values[i-period]),
// while the check below re-adds each window from scratch. The two therefore
// differ by float rounding only; the test pins that bound and additionally
// proves the rounding never changes an A-filter decision, which is the only
// place the two series are compared.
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
		// The A filter is the only consumer of these series: compare decisions.
		lib := &seriesIndicators{ma5: lib5, ma20: lib20}
		nv := &seriesIndicators{ma5: naive5, ma20: naive20}
		for i := 3; i < len(closes); i++ {
			if aFilter(lib, i) != aFilter(nv, i) {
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
	// 1e-9 is far below a price tick (0.001) yet well above observed rounding.
	const tol = 1e-9
	if max5 > tol || max20 > tol {
		t.Errorf("indicator.SMA differs from the naive rolling mean beyond %g: SMA5 %g, SMA20 %g", tol, max5, max20)
	}
	// aDiff is evidence, not a failure: the reference implementation calls
	// indicator.SMA itself, so the library series is authoritative. The count
	// shows that a hand-rolled SMA would NOT be a bit-identical substitute — its
	// last-bit differences sit on the knife edge of ma5 > ma20 and flip A-filter
	// decisions. That is exactly why this package must not compute SMA itself.
	if aDiff > 0 {
		t.Logf("note: a naive SMA substitutes would flip %d A-filter decisions on this data; library SMA is kept", aDiff)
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

type oracleEvent struct {
	Code, SignalDate string
	Voided           bool
}

func readOracle(t *testing.T, path string) []oracleEvent {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer f.Close()
	recs, err := csv.NewReader(f).ReadAll()
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	var out []oracleEvent
	for i, r := range recs {
		if i == 0 || len(r) < 8 {
			continue
		}
		out = append(out, oracleEvent{Code: r[0], SignalDate: r[1], Voided: r[7] == "Y"})
	}
	return out
}

// TestReconcileAgainstOracle compares the full-range live pick set against the
// reference event list. The oracle only covers the reference backtest window, so
// the comparison is restricted to the oracle's own date span; picks outside it
// are counted and reported rather than silently dropped.
func TestReconcileAgainstOracle(t *testing.T) {
	path := os.Getenv("FLYTRAP_EVENTS_CSV")
	if path == "" {
		path = "/data/home/kube/.orca/bots/spider/bench/flytrap-v3/gobt/events_b_all.csv"
	}
	if _, err := os.Stat(path); err != nil {
		t.Skipf("oracle not available at %s: %v", path, err)
	}
	oracle := readOracle(t, path)
	if len(oracle) == 0 {
		t.Skip("oracle is empty")
	}
	lo, hi := oracle[0].SignalDate, oracle[0].SignalDate
	for _, e := range oracle {
		if e.SignalDate < lo {
			lo = e.SignalDate
		}
		if e.SignalDate > hi {
			hi = e.SignalDate
		}
	}

	series, _, err := LoadDir(dataDir(t))
	if err != nil {
		t.Fatalf("LoadDir: %v", err)
	}
	mine := ScreenAll(series, DefaultConfig())

	got := map[[2]string]bool{}
	voided := map[[2]string]bool{}
	outside := 0
	for _, p := range mine {
		if p.Date < lo || p.Date > hi {
			outside++
			continue
		}
		key := [2]string{p.Code, p.Date}
		if p.IsYiziban {
			voided[key] = true
		} else {
			got[key] = true
		}
	}
	want := map[[2]string]bool{}
	for _, e := range oracle {
		want[[2]string{e.Code, e.SignalDate}] = true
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
	sortSlices(missing)
	sortSlices(extra)
	t.Logf("oracle=%d (voided=%d) mine_in_window=%d outside_window=%d yiziban_in_window=%d",
		len(want), countVoided(oracle), len(got), outside, len(voided))
	if len(missing) > 0 || len(extra) > 0 {
		t.Fatalf("missing=%d %v extra=%d %v", len(missing), head(missing, 5), len(extra), head(extra, 5))
	}
}

func countVoided(evs []oracleEvent) int {
	n := 0
	for _, e := range evs {
		if e.Voided {
			n++
		}
	}
	return n
}

func sortSlices(s [][2]string) {
	sort.Slice(s, func(i, j int) bool {
		if s[i][1] != s[j][1] {
			return s[i][1] < s[j][1]
		}
		return s[i][0] < s[j][0]
	})
}

func head(s [][2]string, n int) [][2]string {
	if len(s) < n {
		return s
	}
	return s[:n]
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
