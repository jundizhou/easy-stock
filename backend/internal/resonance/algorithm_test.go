package resonance

import (
	"math"
	"testing"

	"easy-stock/backend/internal/foundation"
)

// makeSyntheticSeries creates a 3-day intraday series (2 baseline days + today)
// covering `count` trading minutes starting from 09:30 (skipping lunch break).
func makeSyntheticSeries(
	symbol, name, instType string,
	preClose float64,
	count int,
	retFn func(slot int) float64,
	amtMultFn func(slot int) float64,
) foundation.IntradaySeries {
	buildDay := func(tradeDate string, dayPre float64, useLive bool) foundation.IntradayDay {
		pts := make([]foundation.IntradayPoint, 0, count)
		price := dayPre
		cumAmt := 0.0
		cumVal := 0.0
		for i := 0; i < count; i++ {
			slot := i
			if slot >= MaxSlots {
				break
			}
			r := 0.0
			mult := 1.0
			if useLive {
				r = retFn(slot)
				mult = amtMultFn(slot)
			} else {
				r = 0.0002 * math.Sin(float64(slot)/7.0)
			}
			open := price
			price = math.Max(0.01, price*math.Exp(r))
			baseAmt := 1e7 * intradayUWeight(slot)
			amt := math.Max(1e5, baseAmt*mult)
			cumAmt += amt
			cumVal += amt * price
			vwap := price
			if cumAmt > 0 {
				vwap = cumVal / cumAmt
			}
			pts = append(pts, foundation.IntradayPoint{
				Time:          slotClock(slot),
				TradeDate:     tradeDate,
				Open:          open,
				High:          math.Max(open, price),
				Low:           math.Min(open, price),
				Close:         price,
				Volume:        amt / price,
				Amount:        amt,
				Average:       vwap,
				ChangePercent: (price/dayPre - 1) * 100,
			})
		}
		return foundation.IntradayDay{TradeDate: tradeDate, PreClose: dayPre, Points: pts}
	}

	d1 := buildDay("2026-12-24", preClose*0.99, false)
	d2 := buildDay("2026-12-25", preClose, false)
	d3 := buildDay("2026-12-28", preClose, true)
	return foundation.IntradaySeries{
		Symbol:         symbol,
		Name:           name,
		InstrumentType: instType,
		PreClose:       preClose,
		TradeDate:      "2026-12-28",
		Days:           []foundation.IntradayDay{d1, d2, d3},
	}
}

func benchmarkWave(slot int) float64 {
	// Rich multi-wave intraday signal with clear impulses at slots 20, 55, 95, 145.
	base := 0.0006*math.Sin(float64(slot)/6.0) + 0.0004*math.Cos(float64(slot)/11.0)
	if slot >= 19 && slot <= 22 {
		base += 0.0045
	}
	if slot >= 54 && slot <= 57 {
		base -= 0.0042
	}
	if slot >= 94 && slot <= 97 {
		base += 0.0052
	}
	if slot >= 144 && slot <= 147 {
		base += 0.0048
	}
	return base
}

func benchmarkVolMult(slot int) float64 {
	if (slot >= 19 && slot <= 23) || (slot >= 54 && slot <= 58) || (slot >= 94 && slot <= 98) || (slot >= 144 && slot <= 148) {
		return 2.8
	}
	return 0.95
}

func TestCompareStrongSyncPriceAndVolume(t *testing.T) {
	bench := makeSyntheticSeries("512480.SH", "半导体ETF", "etf", 1.0, 170, benchmarkWave, benchmarkVolMult)
	target := makeSyntheticSeries("688981.SH", "中芯国际", "stock", 50.0, 170,
		func(slot int) float64 { return 1.45 * benchmarkWave(slot) },
		func(slot int) float64 { return benchmarkVolMult(slot) * 1.1 },
	)

	res, err := Compare(target, bench, CompareOptions{})
	if err != nil {
		t.Fatalf("Compare failed: %v", err)
	}
	if res.SessionScore < 80 {
		t.Fatalf("expected strong session score >= 80, got %d (dims=%+v)", res.SessionScore, res.Dimensions)
	}
	if res.LeadLag.RoleKey != "sync" || res.LeadLag.LagMinutes != 0 {
		t.Fatalf("expected synchronous role, got %+v", res.LeadLag)
	}
	if res.Dimensions.VolumeRatioSync < 70 {
		t.Fatalf("expected strong volume ratio sync >= 70, got %d (%+v)", res.Dimensions.VolumeRatioSync, res.Volume)
	}
	if res.Impulses.BenchmarkCount == 0 || res.Impulses.FollowedCount == 0 {
		t.Fatalf("expected detected and followed impulses, got %+v", res.Impulses)
	}
	if res.Volume.HistoryBaselineDays != 2 {
		t.Fatalf("expected 2 history baseline days, got %d", res.Volume.HistoryBaselineDays)
	}
}

func TestCompareDetectsLaggedFollowerAndLeadingStock(t *testing.T) {
	bench := makeSyntheticSeries("300750.SZ", "宁德时代", "stock", 200.0, 170, benchmarkWave, benchmarkVolMult)

	// Target lags benchmark by +2 minutes within same half-session.
	lagged := makeSyntheticSeries("002074.SZ", "国轩高科", "stock", 25.0, 170,
		func(slot int) float64 {
			src := slot - 2
			if src < 0 || (src <= amEndSlot) != (slot <= amEndSlot) {
				return 0
			}
			return 1.2 * benchmarkWave(src)
		},
		func(slot int) float64 {
			src := slot - 2
			if src < 0 || (src <= amEndSlot) != (slot <= amEndSlot) {
				return 1.0
			}
			return benchmarkVolMult(src)
		},
	)
	lagRes, err := Compare(lagged, bench, CompareOptions{})
	if err != nil {
		t.Fatalf("Compare lagged failed: %v", err)
	}
	if lagRes.LeadLag.LagMinutes != 2 || lagRes.LeadLag.RoleKey != "lag" {
		t.Fatalf("expected lag +2m follower, got lag=%d role=%s (curve=%+v)", lagRes.LeadLag.LagMinutes, lagRes.LeadLag.Role, lagRes.LeadLag.Curve)
	}

	// Target leads benchmark by 2 minutes (lag = -2).
	leading := makeSyntheticSeries("300014.SZ", "亿纬锂能", "stock", 45.0, 170,
		func(slot int) float64 {
			src := slot + 2
			if src >= 170 || (src <= amEndSlot) != (slot <= amEndSlot) {
				return 0
			}
			return 1.2 * benchmarkWave(src)
		},
		func(slot int) float64 {
			src := slot + 2
			if src >= 170 || (src <= amEndSlot) != (slot <= amEndSlot) {
				return 1.0
			}
			return benchmarkVolMult(src)
		},
	)
	leadRes, err := Compare(leading, bench, CompareOptions{})
	if err != nil {
		t.Fatalf("Compare leading failed: %v", err)
	}
	if leadRes.LeadLag.LagMinutes != -2 || leadRes.LeadLag.RoleKey != "lead" {
		t.Fatalf("expected lead -2m, got lag=%d role=%s", leadRes.LeadLag.LagMinutes, leadRes.LeadLag.Role)
	}
}

func TestCompareGatesSeesawNegativeCorrelationEvenWhenBothSurgeVolume(t *testing.T) {
	bench := makeSyntheticSeries("600519.SH", "贵州茅台", "stock", 1500.0, 170, benchmarkWave, benchmarkVolMult)
	// Opposite price direction with simultaneous heavy volume (capital rotation / seesaw).
	seesaw := makeSyntheticSeries("000858.SZ", "五粮液", "stock", 130.0, 170,
		func(slot int) float64 { return -1.1 * benchmarkWave(slot) },
		func(slot int) float64 { return benchmarkVolMult(slot) * 1.2 },
	)

	res, err := Compare(seesaw, bench, CompareOptions{})
	if err != nil {
		t.Fatalf("Compare seesaw failed: %v", err)
	}
	if res.SessionScore > 18 {
		t.Fatalf("expected price gate to crush seesaw score <= 18, got %d", res.SessionScore)
	}
	if res.LeadLag.RoleKey != "seesaw" {
		t.Fatalf("expected seesaw role, got %+v", res.LeadLag)
	}
	if res.Volume.Status != "资金反向背离" {
		t.Fatalf("expected 资金反向背离 volume status, got %q", res.Volume.Status)
	}
}

func TestCompareDistinguishesWeakVolumeFromVolumeResonance(t *testing.T) {
	bench := makeSyntheticSeries("512480.SH", "半导体ETF", "etf", 1.0, 170, benchmarkWave, benchmarkVolMult)
	strongVol := makeSyntheticSeries("688981.SH", "放量跟", "stock", 50.0, 170,
		func(slot int) float64 { return 1.2 * benchmarkWave(slot) },
		func(slot int) float64 { return benchmarkVolMult(slot) },
	)
	dryVol := makeSyntheticSeries("688982.SH", "缩量跟", "stock", 50.0, 170,
		func(slot int) float64 { return 1.2 * benchmarkWave(slot) },
		func(slot int) float64 { return 0.55 }, // persistently shrinking volume
	)

	strongRes, err := Compare(strongVol, bench, CompareOptions{})
	if err != nil {
		t.Fatalf("strongVol Compare failed: %v", err)
	}
	dryRes, err := Compare(dryVol, bench, CompareOptions{})
	if err != nil {
		t.Fatalf("dryVol Compare failed: %v", err)
	}
	if strongRes.Dimensions.VolumeRatioSync <= dryRes.Dimensions.VolumeRatioSync+15 {
		t.Fatalf("expected strong volume sync (%d) clearly above dry volume (%d)",
			strongRes.Dimensions.VolumeRatioSync, dryRes.Dimensions.VolumeRatioSync)
	}
	if dryRes.Volume.Status != "无量弱跟" {
		t.Fatalf("expected 无量弱跟 for shrinking volume follower, got %q", dryRes.Volume.Status)
	}
}

func TestCompareAsymmetryUpsideVsDownside(t *testing.T) {
	bench := makeSyntheticSeries("000300.SH", "沪深300", "index", 4000.0, 170, benchmarkWave, benchmarkVolMult)
	resilient := makeSyntheticSeries("600001.SH", "跟涨抗跌股", "stock", 20.0, 170,
		func(slot int) float64 {
			w := benchmarkWave(slot)
			if w >= 0 {
				return 2.0 * w
			}
			return 0.35 * w
		},
		benchmarkVolMult,
	)
	fragile := makeSyntheticSeries("600002.SH", "跟跌不跟涨股", "stock", 20.0, 170,
		func(slot int) float64 {
			w := benchmarkWave(slot)
			if w >= 0 {
				return 0.30 * w
			}
			return 2.1 * w
		},
		benchmarkVolMult,
	)

	upRes, _ := Compare(resilient, bench, CompareOptions{})
	dnRes, _ := Compare(fragile, bench, CompareOptions{})
	if upRes.Asymmetry.Label != "跟涨抗跌" {
		t.Fatalf("expected 跟涨抗跌, got %+v", upRes.Asymmetry)
	}
	if dnRes.Asymmetry.Label != "跟跌不跟涨" {
		t.Fatalf("expected 跟跌不跟涨, got %+v", dnRes.Asymmetry)
	}
}

func TestCompareProtectsLimitUpSealedSession(t *testing.T) {
	bench := makeSyntheticSeries("512480.SH", "半导体ETF", "etf", 1.0, 160, benchmarkWave, benchmarkVolMult)
	// Target strongly follows for first 50 minutes, then hits +10% limit at slot 50 and stays sealed flat.
	pre := 10.0
	limitUp := foundation.PriceAtLimit(pre, 10)
	target := makeSyntheticSeries("600111.SH", "连板龙头", "stock", pre, 160,
		func(slot int) float64 { return 1.8 * benchmarkWave(slot) },
		benchmarkVolMult,
	)
	todayPts := target.Days[len(target.Days)-1].Points
	for i := 50; i < len(todayPts); i++ {
		todayPts[i].Open = limitUp
		todayPts[i].High = limitUp
		todayPts[i].Low = limitUp
		todayPts[i].Close = limitUp
		todayPts[i].ChangePercent = 10.0
		todayPts[i].Amount = 5e5
	}

	res, err := Compare(target, bench, CompareOptions{})
	if err != nil {
		t.Fatalf("Compare sealed failed: %v", err)
	}
	if !res.LimitStatus.TargetSealed || res.LimitStatus.TargetSealedAt != slotClock(50) {
		t.Fatalf("expected sealed detection at %s, got %+v", slotClock(50), res.LimitStatus)
	}
	if res.EffectiveMinutes > 55 {
		t.Fatalf("expected post-seal flat bars excluded from effective minutes, got %d", res.EffectiveMinutes)
	}
	if res.SessionScore < 65 {
		t.Fatalf("expected pre-seal score protected (>=65), got %d", res.SessionScore)
	}
}

func TestCompareFlagsMarketDrivenCoMovement(t *testing.T) {
	market := makeSyntheticSeries("000300.SH", "沪深300", "index", 4000.0, 170, benchmarkWave, benchmarkVolMult)
	// Stock A and Stock B both copy market + independent orthogonal noise -> raw corr high, partial corr near 0.
	stockA := makeSyntheticSeries("600010.SH", "大盘股A", "stock", 20.0, 170,
		func(slot int) float64 { return 1.1*benchmarkWave(slot) + 0.0012*math.Sin(float64(slot)*1.7) },
		benchmarkVolMult,
	)
	stockB := makeSyntheticSeries("600020.SH", "大盘股B", "stock", 30.0, 170,
		func(slot int) float64 { return 1.0*benchmarkWave(slot) + 0.0012*math.Cos(float64(slot)*2.3) },
		benchmarkVolMult,
	)

	res, err := Compare(stockA, stockB, CompareOptions{MarketSeries: &market})
	if err != nil {
		t.Fatalf("Compare market control failed: %v", err)
	}
	if res.MarketControl == nil {
		t.Fatal("expected MarketControl populated")
	}
	if !res.MarketControl.MarketDriven {
		t.Fatalf("expected MarketDriven=true, got %+v", res.MarketControl)
	}
	if res.MarketControl.ExcessPriceCorr >= res.MarketControl.RawPriceCorr-0.25 {
		t.Fatalf("expected excess corr significantly below raw corr: %+v", res.MarketControl)
	}
}

func TestCompareHandlesEarlyColdStartGracefully(t *testing.T) {
	bench := makeSyntheticSeries("000300.SH", "沪深300", "index", 4000.0, 6, benchmarkWave, benchmarkVolMult)
	target := makeSyntheticSeries("600519.SH", "贵州茅台", "stock", 1500.0, 6,
		func(slot int) float64 { return 1.3 * benchmarkWave(slot) },
		benchmarkVolMult,
	)
	res, err := Compare(target, bench, CompareOptions{})
	if err != nil {
		t.Fatalf("Compare cold start failed: %v", err)
	}
	if res.Confidence != "low" {
		t.Fatalf("expected low confidence for 6m sample, got %q", res.Confidence)
	}
	if res.SessionScore < 0 || res.SessionScore > 100 {
		t.Fatalf("score out of bounds: %d", res.SessionScore)
	}
}
