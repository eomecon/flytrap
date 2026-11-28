package market

import "testing"

func TestSeriesExtractors(t *testing.T) {
	candles := []Candle{
		{Open: 1, High: 2, Low: 0.5, Close: 1.5, Volume: 100},
		{Open: 1.5, High: 3, Low: 1, Close: 2.5, Volume: 200},
	}
	opens := Opens(candles)
	highs := Highs(candles)
	lows := Lows(candles)
	closes := Closes(candles)
	volumes := Volumes(candles)

	if len(opens) != 2 || opens[0] != 1 || opens[1] != 1.5 {
		t.Fatalf("Opens: %v", opens)
	}
	if highs[1] != 3 || lows[0] != 0.5 {
		t.Fatalf("Highs/Lows: %v %v", highs, lows)
	}
	if closes[1] != 2.5 || volumes[1] != 200 {
		t.Fatalf("Closes/Volumes: %v %v", closes, volumes)
	}
}
