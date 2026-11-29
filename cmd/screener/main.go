// Command screener picks the day's surge-breakout names from a directory of
// per-code OHLCV CSV files and prints the pick list with the reason each name
// was picked. It is a screening tool, not a backtest: no returns, no win rates.
//
// Branch C (pullback stabilisation) is not part of this tool; it lives in a
// separate change.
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
		withC   = flag.Bool("with-c", false, "add branch C (pullback off the 60-bar high, stabilising): B ∨ C")
		volk    = flag.Float64("volk", screener.DefaultVolK, "volume-ratio threshold: Volume[t] / mean(Volume[t-5..t-1])")
		out     = flag.String("out", "picks.csv", "output CSV path")
		stats   = flag.Bool("stats", false, "print the load report: bar histogram, skipped and excluded codes")
		showEx  = flag.Bool("show-excluded", false, "list the 一字 bars branch B dropped (terminal only; never in the CSV)")
	)
	flag.Usage = usage
	flag.Parse()

	if err := run(*dataDir, *date, *from, *to, *withA, *withC, *volk, *out, *stats, *showEx); err != nil {
		fmt.Fprintf(os.Stderr, "screener: %v\n", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintf(flag.CommandLine.Output(), `flytrap screener — daily pick list with reasons

Branch B (volume surge + 20-day breakout) is the default. -with-c adds branch C
(pullback off the 60-bar high, stabilising): B ∨ C. -with-a requires the A trend
filter: A ∧ B, or A ∧ (B ∨ C) with -with-c.

一字 (one-word limit-up) bars are excluded from the list and reported as
yiziban_hard / yiziban_soft; -show-excluded prints them for inspection. They are
never written to the CSV.

Default range: the last trading day in -data.

usage:
  go run ./cmd/screener -data <dir>
  go run ./cmd/screener -data <dir> -date 2026-10-26
  go run ./cmd/screener -data <dir> -from 2026-09-01 -to 2026-10-26 -with-c

flags:
`)
	flag.PrintDefaults()
}

func run(dataDir, date, from, to string, withA, withC bool, volk float64, outPath string, stats, showEx bool) error {
	if dataDir == "" {
		return fmt.Errorf("-data is required")
	}
	if date != "" && (from != "" || to != "") {
		return fmt.Errorf("-date cannot be combined with -from/-to")
	}
	if volk <= 0 {
		return fmt.Errorf("-volk must be > 0, got %v", volk)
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
	defaulted := false
	if from == "" && to == "" {
		// Contract §1: no date means the last trading day in the data.
		if len(rep.Dates) == 0 {
			return fmt.Errorf("no bars loaded from %s", dataDir)
		}
		from, to = rep.Dates[len(rep.Dates)-1], rep.Dates[len(rep.Dates)-1]
		defaulted = true
	}

	cfg := screener.DefaultConfig()
	cfg.WithA = withA
	cfg.WithC = withC
	cfg.VolK = volk
	cfg.From, cfg.To = from, to

	res := screener.ScreenAll(series, cfg)
	picks := res.Picks

	fmt.Println("flytrap screener — 支路 B（放量突破）默认；-with-c 并入 C（大涨后回踩企稳）")
	fmt.Printf("data=%s files=%d loaded=%d skipped_short=%d excluded_bse=%d excluded_unknown=%d\n",
		dataDir, rep.Files, rep.Used, len(rep.SkippedShort), len(rep.ExcludedBSE), len(rep.ExcludedUnknown))
	if stats {
		printLoadReport(rep)
	}
	if defaulted {
		fmt.Printf("no -date/-from/-to given: using the last trading day %s\n", from)
	}
	fmt.Printf("range=%s..%s volK=%.2f with_a=%v with_c=%v\n", from, to, cfg.VolK, cfg.WithA, cfg.WithC)
	fmt.Println()

	days := make([]string, 0, len(rep.Dates))
	for _, d := range rep.Dates {
		if d >= from && d <= to {
			days = append(days, d)
		}
	}
	byDay := map[string][]screener.Pick{}
	for _, p := range picks {
		byDay[p.Date] = append(byDay[p.Date], p)
	}
	daysWithPicks := 0
	for _, d := range days {
		list := byDay[d]
		if len(list) == 0 {
			if len(days) <= 40 {
				fmt.Printf("%s  0 picks\n", d)
			}
			continue
		}
		daysWithPicks++
		fmt.Printf("%s  picks=%d\n", d, len(list))
		fmt.Printf("  %-10s %8s %8s %7s  %-6s %s\n", "CODE", "CLOSE", "CHG%", "VOL", "PLATE", "REASONS")
		for _, p := range list {
			fmt.Printf("  %-10s %8.2f %+7.2f%% %6.2fx  %-6s %s\n", p.Code, p.Close, p.PctChg, p.VolRatio, p.Plate, p.Reasons)
		}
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

	if showEx && len(res.Excluded) > 0 {
		fmt.Println()
		fmt.Printf("--- excluded 一字 bars (branch B signals a one-word limit-up ate; not in the CSV) ---\n")
		fmt.Printf("  %-10s %-10s %8s  %-5s %s\n", "DATE", "CODE", "CHG%", "PLATE", "KIND")
		for _, e := range res.Excluded {
			kind := "soft"
			if e.Hard {
				kind = "hard"
			}
			fmt.Printf("  %-10s %-10s %+7.2f%%  %-5s %s\n", e.Date, e.Code, e.PctChg, e.Plate, kind)
		}
	}

	mainN, gemN := screener.Counts(picks)
	fmt.Println()
	fmt.Printf("--- summary ---\n")
	fmt.Printf("入选 %d 条 / 有入选的日子 %d / 主板 %d / 双创 %d\n", len(picks), daysWithPicks, mainN, gemN)
	fmt.Printf("yiziban_excluded=%d   (would-be picks blocked: %d hard + %d soft)\n",
		len(res.Excluded), res.YizibanHard, res.YizibanSoft)
	fmt.Printf("yiziban_market=%d     (all one-word bars in range: %d at/above threshold, %d below)\n",
		res.YizibanMarket, res.YizibanMarketAbove, res.YizibanMarketBelow)
	if n := len(picks) + len(res.Excluded); n > 0 {
		fmt.Printf("signals=%d (picks %d + one-word blocked %d), exclusion rate %.2f%%\n",
			n, len(picks), len(res.Excluded), 100*float64(len(res.Excluded))/float64(n))
	}
	fmt.Printf("range=%s..%s trading_days=%d csv_rows=%d\n", from, to, len(days), len(picks))
	fmt.Printf("csv=%s\n", outPath)
	return nil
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
