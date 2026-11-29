package screener

// Two hash-locked acceptance tests. They pin the exact sha256 of the produced
// picks.csv for the reference ranges, so a drift in any column, row count or
// ordering fails loudly rather than being absorbed by a loose comparison.
//
// The market data lives outside this repo, so the directory is read from
// FLYTRAP_SCREENER_DATA with a fallback to the snapshot used to build the
// reference files. When the directory is absent the test SKIPS and says which
// variable to set — it never passes silently.

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"testing"
)

const (
	fallbackScreenerData = "/data/home/kube/.orca/bots/wasp/bench/flytrap-oos/data"

	// sha256 of the reference's own picks_all_B.csv (1,510 rows).
	wantFullRangeSHA = "b233720de9c3c3b70d3d00d221444cea3bba34b3133ba6363747b92f82a79f4b"
	// sha256 of the reference's own single-day output for 2024-09-30 (103 rows).
	wantDay20240930SHA = "e0a249b00ecf6e5332335c736e7230f5e288304cd01f246a819b8736945722ff"
)

// screenerDataDir resolves the market-data directory or skips the test.
func screenerDataDir(t *testing.T) string {
	t.Helper()
	dir := os.Getenv("FLYTRAP_SCREENER_DATA")
	source := "FLYTRAP_SCREENER_DATA"
	if dir == "" {
		dir = fallbackScreenerData
		source = "the built-in fallback path"
	}
	if _, err := os.Stat(dir); err != nil {
		t.Skipf("market data not found at %s (%s): set FLYTRAP_SCREENER_DATA to a directory of per-code CSV files", dir, source)
	}
	return dir
}

// lockedRun screens the given window and returns the encoded picks.csv plus the
// row count, failing when the row count is not the expected one.
func lockedRun(t *testing.T, from, to string, wantRows int) ([]byte, int) {
	t.Helper()
	series, _, err := LoadDir(screenerDataDir(t))
	if err != nil {
		t.Fatalf("LoadDir: %v", err)
	}
	cfg := DefaultConfig()
	cfg.From, cfg.To = from, to
	res := ScreenAll(series, cfg)
	if len(res.Picks) != wantRows {
		t.Fatalf("%s..%s: %d rows, want %d", from, to, len(res.Picks), wantRows)
	}
	var buf bytes.Buffer
	if err := WriteCSV(&buf, res.Picks); err != nil {
		t.Fatalf("WriteCSV: %v", err)
	}
	return buf.Bytes(), len(res.Picks)
}

// TestSHA256FullRangeDefault locks the full-range pick list: 1,510 rows whose
// encoded bytes hash to the reference file's sha256.
func TestSHA256FullRangeDefault(t *testing.T) {
	body, rows := lockedRun(t, "2024-03-11", "2026-11-27", 1510)
	got := fmt.Sprintf("%x", sha256.Sum256(body))
	if got != wantFullRangeSHA {
		t.Fatalf("full range: %d rows, sha256 %s, want %s", rows, got, wantFullRangeSHA)
	}
	if mainN, gemN := 1075, 435; mainN+gemN != rows {
		t.Fatalf("reference split %d/%d does not add up to %d rows", mainN, gemN, rows)
	}
	t.Logf("full range: %d rows, sha256 %s (locked)", rows, got)
}

// TestSHA256SingleDay20240930 locks the 2024-09-30 output: 103 rows whose
// encoded bytes hash to the reference file's sha256.
func TestSHA256SingleDay20240930(t *testing.T) {
	body, rows := lockedRun(t, "2024-09-30", "2024-09-30", 103)
	got := fmt.Sprintf("%x", sha256.Sum256(body))
	if got != wantDay20240930SHA {
		t.Fatalf("2024-09-30: %d rows, sha256 %s, want %s", rows, got, wantDay20240930SHA)
	}
	t.Logf("2024-09-30: %d rows, sha256 %s (locked)", rows, got)
}
