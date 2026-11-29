package screener

// Board labels. The reference implementation (gobt/main.go:55) labels both
// 30* and 688* as "gem" with the same 19% threshold; there is no "star" value.
const (
	BoardMain    = "main"
	BoardGem     = "gem"
	BoardBSE     = "bse"     // 北交所: excluded from screening
	BoardUnknown = "unknown" // prefix matches no rule: excluded, reported by name
)

// Limit thresholds per board, as fractions (9.5% / 19%).
const (
	GainMain = 0.095
	GainGem  = 0.19
)

// stripBoardPrefix removes the exchange prefix (sh/sz/bj) the way the
// reference does: only when the string is longer than two characters.
func stripBoardPrefix(raw string) string {
	c := raw
	if len(c) > 2 && (c[:2] == "sh" || c[:2] == "sz" || c[:2] == "bj") {
		c = c[2:]
	}
	return c
}

// Classify ports gobt/main.go classify() verbatim: it returns the board label
// and the gain threshold for a code, or ("", 0) when the code is out of scope.
// 60/000/001/002/003 -> main 9.5%; 30/688 -> gem 19%; 920/8/4 -> excluded.
func Classify(raw string) (board string, gain float64) {
	c := stripBoardPrefix(raw)
	switch {
	case len(c) >= 3 && c[:3] == "920", len(c) > 0 && (c[0] == '8' || c[0] == '4'):
		return "", 0
	case len(c) >= 2 && c[:2] == "60",
		len(c) >= 3 && (c[:3] == "000" || c[:3] == "001" || c[:3] == "002" || c[:3] == "003"):
		return BoardMain, GainMain
	case len(c) >= 2 && c[:2] == "30", len(c) >= 3 && c[:3] == "688":
		return BoardGem, GainGem
	}
	return "", 0
}

// Exclusion names why Classify returned no board, so skipped codes can be
// reported by name and count instead of vanishing silently. It is only
// meaningful when Classify reports ("", 0).
func Exclusion(raw string) string {
	c := stripBoardPrefix(raw)
	switch {
	case len(c) >= 3 && c[:3] == "920", len(c) > 0 && (c[0] == '8' || c[0] == '4'):
		return BoardBSE
	}
	return BoardUnknown
}
