package tdx

import (
	"testing"
	"time"

	"easy-stock/backend/internal/foundation"
)

func TestKlinesToIntradayDaysBuildsPreCloseVWAPAndChangePercent(t *testing.T) {
	loc := foundation.AStockLocation
	bars := []foundation.KLine{
		{
			Symbol: "688220.SH", Time: time.Date(2026, 12, 25, 15, 0, 0, 0, loc),
			Open: 79.5, High: 80.2, Low: 79.4, Close: 80.0, PreviousClose: 79.5, Volume: 100, Amount: 800_000,
		},
		{
			Symbol: "688220.SH", Time: time.Date(2026, 12, 28, 9, 31, 0, 0, loc),
			Open: 80.8, High: 81.6, Low: 80.8, Close: 81.6, PreviousClose: 80.0, Volume: 200, Amount: 1_620_000,
		},
		{
			Symbol: "688220.SH", Time: time.Date(2026, 12, 28, 9, 32, 0, 0, loc),
			Open: 81.6, High: 82.4, Low: 81.6, Close: 82.4, PreviousClose: 81.6, Volume: 300, Amount: 2_460_000,
		},
	}

	days := klinesToIntradayDays(bars, 5)
	if len(days) != 2 {
		t.Fatalf("expected 2 trading days, got %d", len(days))
	}
	today := days[1]
	if today.TradeDate != "2026-12-28" || today.PreClose != 80.0 {
		t.Fatalf("unexpected today header: %+v", today)
	}
	if len(today.Points) != 2 {
		t.Fatalf("expected 2 points today, got %d", len(today.Points))
	}
	// Bar 0: close 81.6 vs preClose 80.0 => +2.00%
	if today.Points[0].Time != "09:31" || today.Points[0].ChangePercent < 1.99 || today.Points[0].ChangePercent > 2.01 {
		t.Fatalf("unexpected first point: %+v", today.Points[0])
	}
	// Bar 1: close 82.4 vs preClose 80.0 => +3.00%, cumulative VWAP between 81.0 and 82.4
	if today.Points[1].ChangePercent < 2.99 || today.Points[1].ChangePercent > 3.01 {
		t.Fatalf("unexpected second change percent: %.4f", today.Points[1].ChangePercent)
	}
	if today.Points[1].Average < 81.0 || today.Points[1].Average > 82.4 {
		t.Fatalf("unexpected cumulative VWAP: %.4f", today.Points[1].Average)
	}
}

func TestPickHostRoundRobinsAndNeverBlackoutsAllCoolingHosts(t *testing.T) {
	c := &Client{
		hosts:      []string{"h0", "h1", "h2"},
		failures:   []int{0, 0, 0},
		retryAfter: make([]time.Time, 3),
	}
	tried := make([]bool, 3)
	first, ok := c.pickHost(tried)
	if !ok || first != 0 {
		t.Fatalf("expected host 0, got %d ok=%v", first, ok)
	}
	second, ok := c.pickHost(make([]bool, 3))
	if !ok || second != 1 {
		t.Fatalf("expected round-robin host 1, got %d ok=%v", second, ok)
	}

	// Put all hosts in cooldown: pickHost must still select the earliest retryAfter probe.
	now := time.Now()
	c.retryAfter[0] = now.Add(15 * time.Second)
	c.retryAfter[1] = now.Add(5 * time.Second)
	c.retryAfter[2] = now.Add(10 * time.Second)
	probe, ok := c.pickHost(make([]bool, 3))
	if !ok || probe != 1 {
		t.Fatalf("expected earliest-cooldown probe host 1, got %d ok=%v", probe, ok)
	}
}
