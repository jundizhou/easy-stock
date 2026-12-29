package resonance

import (
	"context"
	"fmt"
	"math"
	"sync/atomic"
	"testing"
	"time"

	"easy-stock/backend/internal/foundation"
)

func makeDailyBars(symbol string, days int, startPrice float64, retFn func(i int) float64, amtFn func(i int) float64) []foundation.KLine {
	baseDate := time.Date(2026, 6, 1, 15, 0, 0, 0, foundation.AStockLocation)
	bars := make([]foundation.KLine, 0, days)
	price := startPrice
	dayCursor := baseDate
	for i := 0; i < days; i++ {
		for dayCursor.Weekday() == time.Saturday || dayCursor.Weekday() == time.Sunday {
			dayCursor = dayCursor.AddDate(0, 0, 1)
		}
		r := retFn(i)
		prev := price
		next := prev * math.Exp(r)
		open := prev * math.Exp(r*0.2)
		high := math.Max(open, next) * 1.006
		low := math.Min(open, next) * 0.994
		amt := amtFn(i)
		bars = append(bars, foundation.KLine{
			Symbol:        symbol,
			Time:          dayCursor,
			Open:          open,
			High:          high,
			Low:           low,
			Close:         next,
			PreviousClose: prev,
			Volume:        amt / next,
			Amount:        amt,
			ChangePercent: (next/prev - 1) * 100,
			Meta:          foundation.SourceMeta{Source: "test:daily"},
		})
		price = next
		dayCursor = dayCursor.AddDate(0, 0, 1)
	}
	return bars
}

func TestParseDailyRange(t *testing.T) {
	def, err := ParseDailyRange("", "", "")
	if err != nil {
		t.Fatalf("default range failed: %v", err)
	}
	if def.Key != "1m" || def.TradingDays != 22 {
		t.Fatalf("expected default 1m / 22d, got %+v", def)
	}

	custom, err := ParseDailyRange("1m", "2026-10-01", "2026-12-28")
	if err != nil {
		t.Fatalf("custom range failed: %v", err)
	}
	if custom.Key != "custom" || custom.StartDate != "2026-10-01" || custom.EndDate != "2026-12-28" {
		t.Fatalf("unexpected custom range: %+v", custom)
	}

	if _, err := ParseDailyRange("", "2026-12-28", "2026-10-01"); err == nil {
		t.Fatal("expected error when start_date > end_date")
	}
	if _, err := ParseDailyRange("", "2026-10-01", ""); err == nil {
		t.Fatal("expected error when only start_date is given")
	}
	if _, err := ParseDailyRange("invalid", "", ""); err == nil {
		t.Fatal("expected error for unknown preset")
	}
}

func TestCompareDailyResonanceModes(t *testing.T) {
	const totalDays = 80
	benchRet := func(i int) float64 {
		base := 0.015*math.Sin(float64(i)/2.7) + 0.011*math.Cos(float64(i)/4.3)
		if i == 64 {
			return 0.048 // strong up impulse day
		}
		if i == 71 {
			return -0.042 // strong down impulse day
		}
		return base
	}
	benchAmt := func(i int) float64 {
		if i == 64 || i == 71 {
			return 2.6e8
		}
		return 1.0e8 * (1.0 + 0.15*math.Sin(float64(i)/3.0))
	}

	benchBars := makeDailyBars("000300.SH", totalDays, 4000, benchRet, benchAmt)
	syncBars := makeDailyBars("688220.SH", totalDays, 70, func(i int) float64 {
		r := benchRet(i)
		if r > 0 {
			return 1.35 * r
		}
		return 0.72 * r
	}, func(i int) float64 {
		if i == 64 || i == 71 {
			return 3.1e8
		}
		return 1.0e8 * (1.0 + 0.14*math.Sin(float64(i)/3.0))
	})

	spec1m, _ := ParseDailyRange("1m", "", "")
	res, err := CompareDaily(syncBars, benchBars, DailyCompareOptions{
		Range:           spec1m,
		TargetSymbol:    "688220.SH",
		TargetName:      "翱捷科技-U",
		BenchmarkSymbol: "000300.SH",
		BenchmarkName:   "沪深300",
	})
	if err != nil {
		t.Fatalf("CompareDaily sync failed: %v", err)
	}
	if res.TradingDays != 22 {
		t.Fatalf("expected 22 trading days for 1m preset, got %d", res.TradingDays)
	}
	if res.PeriodScore < 75 || res.SignedCorr < 0.85 {
		t.Fatalf("expected strong daily resonance, got score=%d corr=%.3f", res.PeriodScore, res.SignedCorr)
	}
	if res.Asymmetry.Label != "跟涨抗跌" {
		t.Fatalf("expected 跟涨抗跌 asymmetry label, got %q (up=%.2f dn=%.2f)", res.Asymmetry.Label, res.Asymmetry.UpsideCapture, res.Asymmetry.DownsideCapture)
	}
	if res.LeadLag.RoleKey != "sync" || res.LeadLag.LagDays != 0 {
		t.Fatalf("expected sync lag=0, got %+v", res.LeadLag)
	}
	if res.Impulses.BenchmarkCount == 0 || res.Impulses.FollowedCount == 0 {
		t.Fatalf("expected impulse day follow detection, got %+v", res.Impulses)
	}
	if len(res.Chart) != 22 {
		t.Fatalf("expected 22 chart points, got %d", len(res.Chart))
	}

	// Lagging +1 trading day test.
	lagBars := makeDailyBars("688081.SH", totalDays, 25, func(i int) float64 {
		if i == 0 {
			return 0
		}
		return 1.1 * benchRet(i-1)
	}, benchAmt)
	lagRes, err := CompareDaily(lagBars, benchBars, DailyCompareOptions{
		Range:           spec1m,
		TargetSymbol:    "688081.SH",
		TargetName:      "兴图新科",
		BenchmarkSymbol: "000300.SH",
		BenchmarkName:   "沪深300",
	})
	if err != nil {
		t.Fatalf("CompareDaily lag failed: %v", err)
	}
	if lagRes.LeadLag.LagDays != 1 || lagRes.LeadLag.RoleKey != "lag" {
		t.Fatalf("expected lag +1 day, got %+v", lagRes.LeadLag)
	}

	// Inverse seesaw test.
	seesawBars := makeDailyBars("000568.SZ", totalDays, 120, func(i int) float64 {
		return -1.05 * benchRet(i)
	}, benchAmt)
	seesawRes, err := CompareDaily(seesawBars, benchBars, DailyCompareOptions{
		Range:           spec1m,
		TargetSymbol:    "000568.SZ",
		TargetName:      "泸州老窖",
		BenchmarkSymbol: "000300.SH",
		BenchmarkName:   "沪深300",
	})
	if err != nil {
		t.Fatalf("CompareDaily seesaw failed: %v", err)
	}
	if seesawRes.SignedCorr >= -0.25 || seesawRes.LeadLag.RoleKey != "seesaw" {
		t.Fatalf("expected seesaw detection, got corr=%.3f role=%+v", seesawRes.SignedCorr, seesawRes.LeadLag)
	}

	// Short 1w window sets low confidence and custom date slice honors bounds.
	spec1w, _ := ParseDailyRange("1w", "", "")
	shortRes, err := CompareDaily(syncBars, benchBars, DailyCompareOptions{
		Range:           spec1w,
		TargetSymbol:    "688220.SH",
		BenchmarkSymbol: "000300.SH",
	})
	if err != nil {
		t.Fatalf("CompareDaily 1w failed: %v", err)
	}
	if shortRes.TradingDays != 5 || shortRes.Confidence != "low" {
		t.Fatalf("expected 5 days low confidence, got days=%d conf=%s", shortRes.TradingDays, shortRes.Confidence)
	}

	startCustom := benchBars[50].Time.Format("2006-01-02")
	endCustom := benchBars[69].Time.Format("2006-01-02")
	specCustom, err := ParseDailyRange("custom", startCustom, endCustom)
	if err != nil {
		t.Fatalf("ParseDailyRange custom failed: %v", err)
	}
	customRes, err := CompareDaily(syncBars, benchBars, DailyCompareOptions{
		Range:           specCustom,
		TargetSymbol:    "688220.SH",
		BenchmarkSymbol: "000300.SH",
	})
	if err != nil {
		t.Fatalf("CompareDaily custom failed: %v", err)
	}
	if customRes.StartDate != startCustom || customRes.EndDate != endCustom || customRes.TradingDays != 20 {
		t.Fatalf("unexpected custom window result: %s..%s (%d days)", customRes.StartDate, customRes.EndDate, customRes.TradingDays)
	}
}

type countingDailyProvider struct {
	bars  map[string][]foundation.KLine
	calls atomic.Int32
}

func (p *countingDailyProvider) KLine(_ context.Context, symbol, _ string, _ int) ([]foundation.KLine, error) {
	p.calls.Add(1)
	if b, ok := p.bars[symbol]; ok {
		return b, nil
	}
	return nil, fmt.Errorf("missing bars for %s", symbol)
}

func TestDailyKLineCacheReusedAcrossRangeSwitches(t *testing.T) {
	wave := func(i int) float64 { return 0.014 * math.Sin(float64(i)/3.0) }
	amt := func(int) float64 { return 1e8 }
	provider := &countingDailyProvider{
		bars: map[string][]foundation.KLine{
			"688220.SH": makeDailyBars("688220.SH", 150, 70, wave, amt),
			"000300.SH": makeDailyBars("000300.SH", 150, 4000, wave, amt),
		},
	}
	svc := NewService(ServiceConfig{DailyKLine: provider})

	spec1m, _ := ParseDailyRange("1m", "", "")
	if _, err := svc.CompareDaily(context.Background(), "688220.SH", "000300.SH", spec1m); err != nil {
		t.Fatalf("first CompareDaily failed: %v", err)
	}
	firstCalls := provider.calls.Load()
	if firstCalls != 2 {
		t.Fatalf("expected 2 upstream KLine fetches, got %d", firstCalls)
	}

	// Switching to 3m and 1w must hit in-memory cache with zero additional provider calls.
	spec3m, _ := ParseDailyRange("3m", "", "")
	res3m, err := svc.CompareDaily(context.Background(), "688220.SH", "000300.SH", spec3m)
	if err != nil {
		t.Fatalf("3m CompareDaily failed: %v", err)
	}
	if res3m.TradingDays != 63 {
		t.Fatalf("expected 63 days for 3m, got %d", res3m.TradingDays)
	}
	spec1w, _ := ParseDailyRange("1w", "", "")
	if _, err := svc.CompareDaily(context.Background(), "688220.SH", "000300.SH", spec1w); err != nil {
		t.Fatalf("1w CompareDaily failed: %v", err)
	}
	if provider.calls.Load() != firstCalls {
		t.Fatalf("expected range switches to hit cache, calls grew from %d to %d", firstCalls, provider.calls.Load())
	}
}
