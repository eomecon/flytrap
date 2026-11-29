// Command screener picks the day's surge-breakout names from a directory of
// per-code OHLCV CSV files and prints the pick list with the reason each name
// was picked. It is a screening tool, not a backtest: no returns, no win rates.
//
// Scope: only branch B (volume surge + 20-day breakout) is implemented.
// Branch C (pullback after a surge) is not implemented; see README.
package main

import (
	"flag"
	"fmt"
	"os"
	"sort"
	"time"

	"github.com/eomecon/flytrap/screener"
)

func main() {
	var (
		dataDir = flag.String("data", "", "directory of per-code OHLCV CSV files (required)")
		date    = flag.String("date", "", "single trading day, YYYY-MM-DD (mutually exclusive with -from/-to)")
		from    = flag.String("from", "", "range start, YYYY-MM-DD (inclusive)")
		to      = flag.String("to", "", "range end, YYYY-MM-DD (inclusive)")
		withA   = flag.Bool("with-a", false, "also require the A trend filter: SMA5 > SMA20, SMA5 rising 3 bars, SMA20[t] >= SMA20[t-1]")
		out     = flag.String("out", "picks.csv", "output CSV path")
		stats   = flag.Bool("stats", false, "print the load report: bar histogram, skipped and excluded codes")
	)
	flag.Usage = usage
	flag.Parse()

	if err := run(*dataDir, *date, *from, *to, *withA, *out, *stats); err != nil {
		fmt.Fprintf(os.Stderr, "screener: %v\n", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintf(flag.CommandLine.Output(), `flytrap screener — daily pick list with reasons

本期只实现 B 支路（放量突破）；C（大涨后回踩企稳）未实现。
Only branch B is implemented (volume surge + 20-day breakout). Branch C
(pullback after a surge) is NOT implemented; no MACD/RSI/OBV confirmations are
evaluated.

usage:
  go run ./cmd/screener -data <dir> -date 2026-10-26
  go run ./cmd/screener -data <dir> -from 2026-09-01 -to 2026-10-26

flags:
`)
	flag.PrintDefaults()
}

func run(dataDir, date, from, to string, withA bool, outPath string, stats bool) error {
	if dataDir == "" {
		return fmt.Errorf("-data is required")
	}
	if date != "" && (from != "" || to != "") {
		return fmt.Errorf("-date cannot be combined with -from/-to")
	}
	if date == "" && from == "" && to == "" {
		return fmt.Errorf("give -date, or -from/-to")
	}
	for name, v := range map[string]string{"-date": date, "-from": from, "-to": to} {
		if v == "" {
			continue
		}
		if _, err := time.Parse("2006-01-02", v); err != nil {
			return fmt.Errorf("%s: want YYYY-MM-DD, got %q", name, v)
		}
	}
	if date != "" {
		from, to = date, date
	}
	if from != "" && to != "" && from > to {
		return fmt.Errorf("-from %s is after -to %s", from, to)
	}

	series, rep, err := screener.LoadDir(dataDir)
	if err != nil {
		return err
	}
	cfg := screener.DefaultConfig()
	cfg.WithA = withA

	inRange := func(d string) bool {
		if from != "" && d < from {
			return false
		}
		if to != "" && d > to {
			return false
		}
		return true
	}

	all := screener.ScreenAll(series, cfg) // sorted by (date, code)
	picks := make([]screener.Pick, 0, len(all))
	for _, p := range all {
		if inRange(p.Date) {
			picks = append(picks, p)
		}
	}

	days := make([]string, 0, len(rep.Dates))
	for _, d := range rep.Dates {
		if inRange(d) {
			days = append(days, d)
		}
	}

	fmt.Println("flytrap screener — 本期只实现 B 支路（放量突破）；C（大涨后回踩企稳）未实现 / branch B only")
	fmt.Printf("data=%s files=%d loaded=%d skipped_short=%d excluded_bse=%d excluded_unknown=%d\n",
		dataDir, rep.Files, rep.Used, len(rep.SkippedShort), len(rep.ExcludedBSE), len(rep.ExcludedUnknown))
	if stats {
		printLoadReport(rep)
	}
	if len(days) > 0 {
		fmt.Printf("days=%d %s..%s volK=%.2f with_a=%v\n", len(days), days[0], days[len(days)-1], cfg.VolK, cfg.WithA)
	}
	fmt.Println()

	byDay := map[string][]screener.Pick{}
	for _, p := range picks {
		byDay[p.Date] = append(byDay[p.Date], p)
	}

	var live, void int
	daysWithPicks := 0
	for _, d := range days {
		list := byDay[d]
		dayLive := make([]screener.Pick, 0, len(list))
		dayVoid := make([]screener.Pick, 0, 1)
		for _, p := range list {
			if p.IsYiziban {
				dayVoid = append(dayVoid, p)
			} else {
				dayLive = append(dayLive, p)
			}
		}
		if len(dayLive) == 0 && len(dayVoid) == 0 {
			fmt.Printf("%s  0 picks\n", d)
			continue
		}
		if len(dayLive) > 0 {
			daysWithPicks++
			fmt.Printf("%s  picks=%d\n", d, len(dayLive))
			fmt.Printf("  %-10s %9s %8s %7s  %-6s %s\n", "CODE", "CLOSE", "CHG%", "VOL", "PLATE", "REASONS")
			for _, p := range dayLive {
				fmt.Printf("  %-10s %9.3f %+7.2f%% %6.2fx  %-6s %s\n", p.Code, p.Close, p.PctChg, p.VolRatio, p.Plate, p.Reasons)
			}
			live += len(dayLive)
		}
		if len(dayVoid) > 0 {
			fmt.Printf("  作废 (一字, void) %s\n", d)
			for _, p := range dayVoid {
				fmt.Printf("  %-10s %9.3f %+7.2f%% %6.2fx  %-6s %s\n", p.Code, p.Close, p.PctChg, p.VolRatio, p.Plate, p.Reasons)
			}
			void += len(dayVoid)
		}
		fmt.Println()
	}

	f, err := os.Create(outPath)
	if err != nil {
		return err
	}
	if err := screener.WriteCSV(f, picks); err != nil {
		f.Close()
		return fmt.Errorf("write %s: %w", outPath, err)
	}
	if err := f.Close(); err != nil {
		return err
	}

	fmt.Printf("--- summary ---\n")
	fmt.Printf("range=%s..%s trading_days=%d days_with_picks=%d picks=%d void=%d csv_rows=%d\n",
		orDash(from), orDash(to), len(days), daysWithPicks, live, void, len(picks))
	fmt.Printf("csv=%s\n", outPath)
	return nil
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func printLoadReport(rep screener.LoadReport) {
	bars := make([]int, 0, len(rep.BarHistogram))
	for b := range rep.BarHistogram {
		bars = append(bars, b)
	}
	sort.Ints(bars)
	fmt.Printf("  bar histogram (bars:files):")
	for _, b := range bars {
		fmt.Printf(" %d:%d", b, rep.BarHistogram[b])
	}
	fmt.Println()
	if len(rep.Dates) > 0 {
		fmt.Printf("  date union: %d days, %s..%s\n", len(rep.Dates), rep.Dates[0], rep.Dates[len(rep.Dates)-1])
	}
	if len(rep.SkippedShort) > 0 {
		fmt.Printf("  skipped for <%d bars (%d):", screener.MinBars, len(rep.SkippedShort))
		for _, s := range rep.SkippedShort {
			fmt.Printf(" %s(%d)", s.Code, s.Bars)
		}
		fmt.Println()
	}
	fmt.Printf("  excluded 北交所 920*/8*/4*: %d %v\n", len(rep.ExcludedBSE), rep.ExcludedBSE)
	fmt.Printf("  excluded unknown prefix: %d %v\n", len(rep.ExcludedUnknown), rep.ExcludedUnknown)
}
