package screener

import (
	"bufio"
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// CSVHeader is the exact header of the picks file.
const CSVHeader = "date,code,close,pct_chg,vol_ratio,is_new_high,plate,limit_pct,is_yiziban,reasons"

// WriteCSV writes picks with the fixed column set. Void (一字) rows stay in the
// file with is_yiziban=1 so the CSV is a complete audit trail.
func WriteCSV(w io.Writer, picks []Pick) error {
	bw := bufio.NewWriter(w)
	cw := csv.NewWriter(bw)
	if err := cw.Write(strings.Split(CSVHeader, ",")); err != nil {
		return err
	}
	for _, p := range picks {
		if err := cw.Write([]string{
			p.Date,
			p.Code,
			strconv.FormatFloat(p.Close, 'f', 3, 64),
			strconv.FormatFloat(p.PctChg, 'f', 2, 64),
			strconv.FormatFloat(p.VolRatio, 'f', 2, 64),
			b2s(p.IsNewHigh),
			p.Plate,
			strconv.FormatFloat(p.LimitPct, 'f', 1, 64),
			b2s(p.IsYiziban),
			p.Reasons,
		}); err != nil {
			return err
		}
	}
	cw.Flush()
	if err := cw.Error(); err != nil {
		return err
	}
	return bw.Flush()
}

// ReadPicks parses a picks file back, used by tests and by callers that want to
// post-process an existing run.
func ReadPicks(r io.Reader) ([]Pick, error) {
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1
	recs, err := cr.ReadAll()
	if err != nil {
		return nil, err
	}
	out := make([]Pick, 0, len(recs))
	for i, rec := range recs {
		if i == 0 || len(rec) < 10 {
			continue
		}
		f := func(k int) (float64, error) { return strconv.ParseFloat(rec[k], 64) }
		var p Pick
		p.Date, p.Code, p.Plate, p.Reasons = rec[0], rec[1], rec[6], rec[9]
		if p.Close, err = f(2); err != nil {
			return nil, fmt.Errorf("row %d close: %w", i+1, err)
		}
		if p.PctChg, err = f(3); err != nil {
			return nil, fmt.Errorf("row %d pct_chg: %w", i+1, err)
		}
		if p.VolRatio, err = f(4); err != nil {
			return nil, fmt.Errorf("row %d vol_ratio: %w", i+1, err)
		}
		if p.LimitPct, err = f(7); err != nil {
			return nil, fmt.Errorf("row %d limit_pct: %w", i+1, err)
		}
		p.IsNewHigh = rec[5] == "1"
		p.IsYiziban = rec[8] == "1"
		out = append(out, p)
	}
	return out, nil
}

func b2s(b bool) string {
	if b {
		return "1"
	}
	return "0"
}
