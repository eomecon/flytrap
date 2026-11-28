package indicator

import (
	"math"
	"testing"

	"github.com/eomecon/flytrap/market"
)

func almostEqual(a, b, tol float64) bool {
	if math.IsNaN(a) || math.IsNaN(b) {
		return math.IsNaN(a) && math.IsNaN(b)
	}
	return math.Abs(a-b) <= tol
}

func requireSeries(t *testing.T, name string, got, want []float64, tol float64) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s: len=%d, want %d", name, len(got), len(want))
	}
	for i := range want {
		if !almostEqual(got[i], want[i], tol) {
			t.Fatalf("%s[%d]=%v, want %v", name, i, got[i], want[i])
		}
	}
}

func TestSMA(t *testing.T) {
	got := SMA([]float64{1, 2, 3, 4, 5}, 3)
	want := []float64{math.NaN(), math.NaN(), 2, 3, 4}
	requireSeries(t, "SMA", got, want, 1e-12)

	short := SMA([]float64{1, 2}, 3)
	requireSeries(t, "SMA short", short, []float64{math.NaN(), math.NaN()}, 1e-12)
}

func TestEMA(t *testing.T) {
	got := EMA([]float64{1, 2, 3, 4, 5}, 3)
	want := []float64{math.NaN(), math.NaN(), 2, 3, 4}
	requireSeries(t, "EMA", got, want, 1e-12)

	withNaN := EMA([]float64{math.NaN(), math.NaN(), 1, 2, 3, 4, 5}, 3)
	wantNaN := []float64{math.NaN(), math.NaN(), math.NaN(), math.NaN(), 2, 3, 4}
	requireSeries(t, "EMA NaN prefix", withNaN, wantNaN, 1e-12)
}

func TestMACD(t *testing.T) {
	closes := make([]float64, 80)
	for i := range closes {
		closes[i] = 50 + 5*math.Sin(float64(i)/4) + float64(i)*0.05
	}
	m := MACD(closes, 12, 26, 9)
	emaFast := EMA(closes, 12)
	emaSlow := EMA(closes, 26)
	deaWant := EMA(m.DIF, 9)
	for i := range closes {
		if !almostEqual(m.DIF[i], emaFast[i]-emaSlow[i], 1e-12) {
			t.Fatalf("DIF[%d]=%v, want %v", i, m.DIF[i], emaFast[i]-emaSlow[i])
		}
		if !almostEqual(m.DEA[i], deaWant[i], 1e-12) {
			t.Fatalf("DEA[%d]=%v, want %v", i, m.DEA[i], deaWant[i])
		}
		if !almostEqual(m.HIST[i], 2*(m.DIF[i]-m.DEA[i]), 1e-12) {
			t.Fatalf("HIST[%d]=%v, want %v", i, m.HIST[i], 2*(m.DIF[i]-m.DEA[i]))
		}
	}
	if !math.IsNaN(m.DEA[32]) || math.IsNaN(m.DEA[33]) {
		t.Fatalf("DEA warmup boundary wrong: DEA[32]=%v DEA[33]=%v", m.DEA[32], m.DEA[33])
	}
}

func TestKDJ(t *testing.T) {
	candles := []market.Candle{
		{High: 10, Low: 8, Close: 9},
		{High: 11, Low: 9, Close: 10},
		{High: 12, Low: 10, Close: 11},
		{High: 13, Low: 11, Close: 12},
	}
	got := KDJ(candles, 3, 3, 3)
	wantK := []float64{math.NaN(), math.NaN(), 58.3333333333, 63.8888888889}
	wantD := []float64{math.NaN(), math.NaN(), 52.7777777778, 56.4814814815}
	wantJ := []float64{math.NaN(), math.NaN(), 69.4444444444, 78.7037037037}
	requireSeries(t, "K", got.K, wantK, 1e-9)
	requireSeries(t, "D", got.D, wantD, 1e-9)
	requireSeries(t, "J", got.J, wantJ, 1e-9)
}

func TestBOLL(t *testing.T) {
	got := BOLL([]float64{1, 2, 3, 4, 5}, 5, 2)
	wantUpper := []float64{math.NaN(), math.NaN(), math.NaN(), math.NaN(), 5.82842712474619}
	wantMid := []float64{math.NaN(), math.NaN(), math.NaN(), math.NaN(), 3}
	wantLower := []float64{math.NaN(), math.NaN(), math.NaN(), math.NaN(), 0.17157287525381}
	requireSeries(t, "Upper", got.Upper, wantUpper, 1e-12)
	requireSeries(t, "Middle", got.Middle, wantMid, 1e-12)
	requireSeries(t, "Lower", got.Lower, wantLower, 1e-12)
}

func TestTrueRangeAndATR(t *testing.T) {
	candles := []market.Candle{
		{High: 10, Low: 8, Close: 9},
		{High: 12, Low: 9, Close: 11},
		{High: 11.5, Low: 10, Close: 10.5},
		{High: 12, Low: 10.5, Close: 11.5},
		{High: 13, Low: 11, Close: 12.5},
	}
	tr := TrueRange(candles)
	requireSeries(t, "TR", tr, []float64{2, 3, 1.5, 1.5, 2}, 1e-12)

	atr := ATR(candles, 3)
	want := []float64{math.NaN(), math.NaN(), 2.1666666667, 1.9444444444, 1.9629629630}
	requireSeries(t, "ATR", atr, want, 1e-9)
}

func TestRSIWilderReference(t *testing.T) {
	closes := []float64{
		44.3389, 44.0902, 44.1497, 43.6124, 44.3278, 44.8264, 45.0955,
		45.4245, 45.8433, 46.0826, 45.8931, 46.0328, 45.6140, 46.2820,
		46.2820, 46.0028, 46.0328, 46.4116, 46.2222, 45.6439, 46.2122,
		46.2521, 45.7137, 46.4515, 45.7835, 45.3548, 44.0288, 44.1783,
		44.2181, 44.5672, 43.4205, 42.6628, 43.1314,
	}
	got := RSI(closes, 14)
	requireSeries(t, "RSI first", got[:5], []float64{math.NaN(), math.NaN(), math.NaN(), math.NaN(), math.NaN()}, 0)
	if !almostEqual(got[14], 70.5328, 1e-3) {
		t.Fatalf("RSI[14]=%v, want 70.5328", got[14])
	}
	wantTail := []float64{66.3186, 66.5498, 69.4063, 66.3552, 57.9749}
	requireSeries(t, "RSI tail", got[15:20], wantTail, 1e-3)

	rising := make([]float64, 20)
	for i := range rising {
		rising[i] = 10 + float64(i)
	}
	if v := RSI(rising, 14)[19]; !almostEqual(v, 100, 1e-12) {
		t.Fatalf("rising RSI=%v, want 100", v)
	}
	falling := make([]float64, 20)
	for i := range falling {
		falling[i] = 10 - float64(i)
	}
	if v := RSI(falling, 14)[19]; !almostEqual(v, 0, 1e-12) {
		t.Fatalf("falling RSI=%v, want 0", v)
	}
}

func TestOBV(t *testing.T) {
	candles := []market.Candle{
		{Close: 10, Volume: 100},
		{Close: 11, Volume: 200},
		{Close: 10.5, Volume: 300},
		{Close: 10.5, Volume: 400},
	}
	requireSeries(t, "OBV", OBV(candles), []float64{0, 200, -100, -100}, 1e-12)
}

func TestSAR(t *testing.T) {
	up := []market.Candle{
		{High: 10, Low: 8, Close: 9},
		{High: 11, Low: 9, Close: 10},
		{High: 12, Low: 10, Close: 11},
		{High: 13, Low: 11, Close: 12},
	}
	got := SAR(up, 0.02, 0.2)
	requireSeries(t, "SAR up", got, []float64{8, 8, 8, 8.24}, 1e-9)

	flip := []market.Candle{
		{High: 10, Low: 8, Close: 9},
		{High: 11, Low: 9, Close: 10},
		{High: 10.5, Low: 5, Close: 6},
	}
	if v := SAR(flip, 0.02, 0.2)[2]; !almostEqual(v, 11, 1e-9) {
		t.Fatalf("SAR flip=%v, want 11", v)
	}

	trend := make([]market.Candle, 60)
	for i := range trend {
		close := 10 + float64(i)*0.2
		trend[i] = market.Candle{High: close + 0.5, Low: close - 0.5, Close: close}
	}
	sar := SAR(trend, 0.02, 0.2)
	for i := 2; i < len(trend); i++ {
		if sar[i] > trend[i-1].Low+1e-9 {
			t.Fatalf("uptrend SAR[%d]=%v above prior low %v", i, sar[i], trend[i-1].Low)
		}
	}
}
