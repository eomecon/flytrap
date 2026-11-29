package screener

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const crlfHeader = "date,open,high,low,close,volume\r\n"

// TestParseCSVCRLF checks the parser strips every carriage return, including the
// one on the header's last field.
func TestParseCSVCRLF(t *testing.T) {
	var b strings.Builder
	b.WriteString(crlfHeader)
	b.WriteString("2026-10-23,3.01,3.03,3.00,3.03,560484.0\r\n")
	b.WriteString("2026-10-26,3.12,3.33,2.85,3.33,1854696.0\r\n")
	bars, err := ParseCSV(strings.NewReader(b.String()))
	if err != nil {
		t.Fatalf("ParseCSV: %v", err)
	}
	if len(bars) != 2 {
		t.Fatalf("got %d bars, want 2", len(bars))
	}
	want := Bar{Date: "2026-10-26", Open: 3.12, High: 3.33, Low: 2.85, Close: 3.33, Volume: 1854696}
	if bars[1] != want {
		t.Errorf("bar = %+v, want %+v", bars[1], want)
	}
	for _, bar := range bars {
		if strings.ContainsRune(bar.Date, '\r') {
			t.Errorf("date kept a carriage return: %q", bar.Date)
		}
	}
}

// TestParseCSVEdgeCases covers header-only files, short rows and bad numbers.
func TestParseCSVEdgeCases(t *testing.T) {
	t.Run("header only", func(t *testing.T) {
		bars, err := ParseCSV(strings.NewReader(crlfHeader))
		if err != nil {
			t.Fatalf("ParseCSV: %v", err)
		}
		if len(bars) != 0 {
			t.Fatalf("got %d bars, want 0", len(bars))
		}
	})
	t.Run("short row skipped", func(t *testing.T) {
		src := crlfHeader + "2026-10-26,3.12,3.33\r\n" + "2026-10-27,3.1,3.4,2.8,3.3,10\r\n"
		bars, err := ParseCSV(strings.NewReader(src))
		if err != nil {
			t.Fatalf("ParseCSV: %v", err)
		}
		if len(bars) != 1 || bars[0].Date != "2026-10-27" {
			t.Fatalf("got %+v, want only the complete row", bars)
		}
	})
	t.Run("bad number is an error", func(t *testing.T) {
		src := crlfHeader + "2026-10-26,3.12,3.33,nope,3.33,10\r\n"
		if _, err := ParseCSV(strings.NewReader(src)); err == nil {
			t.Fatal("want an error for an unparseable field, got nil")
		}
	})
	t.Run("missing file", func(t *testing.T) {
		if _, err := ReadCSV(filepath.Join(t.TempDir(), "nope.csv")); err == nil {
			t.Fatal("want an error for a missing file, got nil")
		}
	})
}

// TestLoadDirSkipsAndReports checks the 250-bar gate is inclusive, that short
// files are reported by name, and that 北交所 / unknown prefixes are excluded
// with their identity preserved.
func TestLoadDirSkipsAndReports(t *testing.T) {
	dir := t.TempDir()
	write := func(code string, bars []Bar) {
		var b strings.Builder
		b.WriteString(crlfHeader)
		for _, bar := range bars {
			fmt.Fprintf(&b, "%s,%v,%v,%v,%v,%v\r\n", bar.Date, bar.Open, bar.High, bar.Low, bar.Close, bar.Volume)
		}
		if err := os.WriteFile(filepath.Join(dir, code+".csv"), []byte(b.String()), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("sz002535", synth(MinBars, nil))   // exactly 250: must be kept
	write("sh600017", synth(MinBars-1, nil)) // 249: must be skipped
	write("bj830001", synth(MinBars, nil))   // 北交所: excluded
	write("sh900001", synth(MinBars, nil))   // unknown prefix: excluded

	series, rep, err := LoadDir(dir)
	if err != nil {
		t.Fatalf("LoadDir: %v", err)
	}
	if len(series) != 1 || series[0].Code != "sz002535" {
		t.Fatalf("loaded %d series, want only sz002535", len(series))
	}
	if rep.Files != 4 {
		t.Errorf("Files = %d, want 4", rep.Files)
	}
	if len(rep.SkippedShort) != 1 || rep.SkippedShort[0].Code != "sh600017" || rep.SkippedShort[0].Bars != 249 {
		t.Errorf("SkippedShort = %+v, want sh600017 with 249 bars", rep.SkippedShort)
	}
	if len(rep.ExcludedBSE) != 1 || rep.ExcludedBSE[0] != "bj830001" {
		t.Errorf("ExcludedBSE = %v, want [bj830001]", rep.ExcludedBSE)
	}
	if len(rep.ExcludedUnknown) != 1 || rep.ExcludedUnknown[0] != "sh900001" {
		t.Errorf("ExcludedUnknown = %v, want [sh900001]", rep.ExcludedUnknown)
	}
	if rep.BarHistogram[MinBars] != 1 {
		t.Errorf("BarHistogram = %v, want one file with %d bars", rep.BarHistogram, MinBars)
	}
	if len(rep.Dates) != MinBars {
		t.Errorf("date union = %d days, want %d", len(rep.Dates), MinBars)
	}
}

// TestLoadDirEmpty rejects a directory with no CSV at all instead of returning a
// silent empty result.
func TestLoadDirEmpty(t *testing.T) {
	if _, _, err := LoadDir(t.TempDir()); err == nil {
		t.Fatal("want an error for a directory without CSV files, got nil")
	}
}

// TestCSVRoundTrip pins the exact header and that void rows survive the write.
func TestCSVRoundTrip(t *testing.T) {
	picks := []Pick{
		{Date: "2026-10-26", Code: "sz002535", Close: 3.33, PctChg: 9.9, VolRatio: 3.02,
			IsNewHigh: true, Plate: BoardMain, LimitPct: 9.5, Reasons: "vol3.02x; chg+9.90%; newhigh20; main"},
		{Date: "2026-10-26", Code: "sh600889", Close: 11, PctChg: 10, VolRatio: 2.5,
			IsNewHigh: true, Plate: BoardMain, LimitPct: 9.5, IsYiziban: true,
			Reasons: "vol2.50x; chg+10.00%; newhigh20; main"},
	}
	var b strings.Builder
	if err := WriteCSV(&b, picks); err != nil {
		t.Fatalf("WriteCSV: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(b.String()), "\n")
	if lines[0] != CSVHeader {
		t.Errorf("header = %q, want %q", lines[0], CSVHeader)
	}
	if got, want := lines[1], "2026-10-26,sz002535,3.330,9.90,3.02,1,main,9.5,0,vol3.02x; chg+9.90%; newhigh20; main"; got != want {
		t.Errorf("row = %q, want %q", got, want)
	}
	back, err := ReadPicks(strings.NewReader(b.String()))
	if err != nil {
		t.Fatalf("ReadPicks: %v", err)
	}
	if len(back) != 2 || !back[1].IsYiziban || back[0].IsYiziban {
		t.Fatalf("round trip lost the void flag: %+v", back)
	}
	if back[0].Date != picks[0].Date || back[0].Code != picks[0].Code || back[0].Reasons != picks[0].Reasons {
		t.Errorf("round trip mismatch: %+v", back[0])
	}
}
