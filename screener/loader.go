package screener

import (
	"encoding/csv"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// MinBars is the minimum number of bars a file must contain to be screened.
// Ported from gobt/main.go (minBars = 250); the gate is inclusive, so a file
// with exactly 250 bars is screened.
const MinBars = 250

// Bar is one OHLCV row.
type Bar struct {
	Date   string
	Open   float64
	High   float64
	Low    float64
	Close  float64
	Volume float64
}

// Series is one code's bars plus the board scope resolved from its name.
type Series struct {
	Code  string
	Board string
	Gain  float64
	Bars  []Bar
}

// ShortCode lists a file dropped for too few bars.
type ShortCode struct {
	Code string
	Bars int
}

// LoadReport records everything a load skipped, so nothing is dropped silently.
type LoadReport struct {
	Files           int
	Used            int
	SkippedShort    []ShortCode
	ExcludedBSE     []string
	ExcludedUnknown []string
	BarHistogram    map[int]int
	Dates           []string // sorted union of every loaded date
}

// ReadCSV parses one OHLCV file. The files use CRLF line endings, so every
// field is trimmed of a trailing carriage return before parsing.
func ReadCSV(path string) ([]Bar, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return ParseCSV(f)
}

// ParseCSV parses OHLCV rows from r. The header row is skipped; rows with fewer
// than six fields are ignored, and a numeric field that does not parse is an
// error rather than a silent zero.
func ParseCSV(r io.Reader) ([]Bar, error) {
	rd := csv.NewReader(r)
	rd.FieldsPerRecord = -1
	recs, err := rd.ReadAll()
	if err != nil {
		return nil, err
	}
	out := make([]Bar, 0, len(recs))
	for i, rec := range recs {
		if i == 0 || len(rec) < 6 {
			continue
		}
		var vals [5]float64
		for j := range vals {
			field := strings.TrimSuffix(strings.TrimSpace(rec[j+1]), "\r")
			if field == "" {
				return nil, fmt.Errorf("row %d: empty %s field", i+1, barFields[j])
			}
			v, err := strconv.ParseFloat(field, 64)
			if err != nil {
				return nil, fmt.Errorf("row %d: %w", i+1, err)
			}
			vals[j] = v
		}
		out = append(out, Bar{
			Date:   strings.TrimSuffix(strings.TrimSpace(rec[0]), "\r"),
			Open:   vals[0],
			High:   vals[1],
			Low:    vals[2],
			Close:  vals[3],
			Volume: vals[4],
		})
	}
	return out, nil
}

var barFields = [5]string{"open", "high", "low", "close", "volume"}

// LoadDir reads every *.csv in dir (file name minus extension is the code),
// resolves each code's board, and drops files with fewer than MinBars bars.
// Files are processed in lexical order so the result is deterministic.
func LoadDir(dir string) ([]*Series, LoadReport, error) {
	rep := LoadReport{BarHistogram: map[int]int{}}
	paths, err := filepath.Glob(filepath.Join(dir, "*.csv"))
	if err != nil {
		return nil, rep, err
	}
	sort.Strings(paths)
	rep.Files = len(paths)
	if rep.Files == 0 {
		return nil, rep, fmt.Errorf("no *.csv files in %s", dir)
	}
	series := make([]*Series, 0, len(paths))
	dateSet := map[string]struct{}{}
	for _, p := range paths {
		code := strings.TrimSuffix(filepath.Base(p), ".csv")
		bars, err := ReadCSV(p)
		if err != nil {
			return nil, rep, fmt.Errorf("%s: %w", code, err)
		}
		board, gain := Classify(code)
		if board == "" {
			if Exclusion(code) == BoardBSE {
				rep.ExcludedBSE = append(rep.ExcludedBSE, code)
			} else {
				rep.ExcludedUnknown = append(rep.ExcludedUnknown, code)
			}
			continue
		}
		if len(bars) < MinBars {
			rep.SkippedShort = append(rep.SkippedShort, ShortCode{Code: code, Bars: len(bars)})
			continue
		}
		rep.BarHistogram[len(bars)]++
		for _, b := range bars {
			dateSet[b.Date] = struct{}{}
		}
		series = append(series, &Series{Code: code, Board: board, Gain: gain, Bars: bars})
	}
	rep.Used = len(series)
	rep.Dates = make([]string, 0, len(dateSet))
	for d := range dateSet {
		rep.Dates = append(rep.Dates, d)
	}
	sort.Strings(rep.Dates)
	return series, rep, nil
}
