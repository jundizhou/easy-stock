package resonance

import (
	"fmt"
	"math"
	"testing"
	"time"

	"easy-stock/backend/internal/foundation"
)

func populateTestMatrix(stockCount, minutes int) *IntradayMatrix {
	matrix := NewIntradayMatrix()
	baseTime := time.Date(2026, 12, 28, 9, 30, 0, 0, foundation.AStockLocation)
	prices := make([]float64, stockCount)
	amts := make([]float64, stockCount)
	for i := 0; i < stockCount; i++ {
		prices[i] = 10.0 + float64(i%50)
	}

	rows := make([]foundation.MarketSnapshotRow, stockCount)
	for m := 0; m < minutes; m++ {
		slotTime := baseTime.Add(time.Duration(m) * time.Minute)
		if m > 120 {
			slotTime = time.Date(2026, 12, 28, 13, 0, 0, 0, foundation.AStockLocation).Add(time.Duration(m-121) * time.Minute)
		}
		marketMove := 0.0012 * math.Sin(float64(m)/7.0)
		// Independent thematic factor shared by target (idx 0) and true peers (idx 1, 2, 3), inverted for idx 4.
		themeMove := 0.0038*math.Cos(float64(m)/4.0) + 0.0022*math.Sin(float64(m)/2.5)
		themeLag1 := 0.0038*math.Cos(float64(m-1)/4.0) + 0.0022*math.Sin(float64(m-1)/2.5)

		for i := 0; i < stockCount; i++ {
			var r float64
			var volMult float64 = 1.0
			switch i {
			case 0: // Target
				r = marketMove + themeMove
				if themeMove > 0.003 {
					volMult = 3.0
				}
			case 1: // Sync true resonant peer
				r = marketMove + 1.15*themeMove
				if themeMove > 0.003 {
					volMult = 3.2
				}
			case 2: // Sync true resonant peer #2
				r = 0.8*marketMove + 0.95*themeMove
				if themeMove > 0.003 {
					volMult = 2.6
				}
			case 3: // 1-min lagged true peer
				r = marketMove + 1.05*themeLag1
				if themeLag1 > 0.003 {
					volMult = 2.5
				}
			case 4: // Strong seesaw negative peer
				r = marketMove - 1.1*themeMove
				if themeMove > 0.003 {
					volMult = 2.8
				}
			default:
				// Plain market-following noise stocks with unique phase
				phase := float64(i) * 0.73
				r = 1.15*marketMove + 0.0018*math.Sin(float64(m)/5.0+phase)
			}
			prices[i] *= math.Exp(r)
			amts[i] += 2e6 * volMult
			pre := 10.0 + float64(i%50)
			rows[i] = foundation.MarketSnapshotRow{
				Symbol:        fmt.Sprintf("%06d.SH", 600000+i),
				Name:          fmt.Sprintf("测试股%d", i),
				Price:         prices[i],
				PreviousClose: pre,
				ChangePercent: (prices[i]/pre - 1) * 100,
				Amount:        amts[i],
				VolumeRatio:   volMult,
				TradeDate:     "2026-12-28",
			}
		}
		matrix.RecordSnapshot(rows, foundation.SourceMeta{TradeDate: "2026-12-28"}, slotTime)
	}
	return matrix
}

func TestMatrixCoarseScanFindsOrthogonalResonantPeersAndSeesaw(t *testing.T) {
	matrix := populateTestMatrix(400, 60)
	status := matrix.Status()
	if !status.ReadyForScan || status.MinuteCount != 60 || status.StockCount != 400 {
		t.Fatalf("unexpected matrix status: %+v", status)
	}

	res := matrix.CoarseScan("600000.SH", CoarseScanOptions{
		OrthogonalMarket: true,
		PositiveLimit:    10,
		SeesawLimit:      3,
	})
	if !res.Ready {
		t.Fatalf("expected CoarseScan ready")
	}
	if len(res.Positive) < 3 {
		t.Fatalf("expected at least 3 positive hits, got %d", len(res.Positive))
	}
	top3 := map[string]bool{
		res.Positive[0].Symbol: true,
		res.Positive[1].Symbol: true,
		res.Positive[2].Symbol: true,
	}
	for _, want := range []string{"600001.SH", "600002.SH", "600003.SH"} {
		if !top3[want] {
			t.Fatalf("expected %s in top 3 resonant peers, got top 3: %+v", want, res.Positive[:3])
		}
	}
	if len(res.Seesaw) == 0 || res.Seesaw[0].Symbol != "600004.SH" {
		t.Fatalf("expected 600004.SH as top seesaw stock, got %+v", res.Seesaw)
	}
}

func TestMatrixCoarseScanSupportsExternalETFTargetSeries(t *testing.T) {
	matrix := populateTestMatrix(120, 45)
	// ETF not present in snapshot matrix, moving with the exact same thematic wave as 600000..600002.
	etfSeries := makeSyntheticSeries("512480.SH", "半导体ETF", "etf", 1.0, 45,
		func(slot int) float64 {
			return 0.0012*math.Sin(float64(slot)/7.0) + 0.0038*math.Cos(float64(slot)/4.0) + 0.0022*math.Sin(float64(slot)/2.5)
		},
		func(slot int) float64 { return 1.5 },
	)
	res := matrix.CoarseScan("512480.SH", CoarseScanOptions{
		TargetSeries:     &etfSeries,
		OrthogonalMarket: true,
		PositiveLimit:    5,
	})
	if !res.Ready || len(res.Positive) < 3 {
		t.Fatalf("expected external ETF scan to return >= 3 hits, got %+v", res)
	}
	top3 := map[string]bool{
		res.Positive[0].Symbol: true,
		res.Positive[1].Symbol: true,
		res.Positive[2].Symbol: true,
	}
	for _, want := range []string{"600000.SH", "600001.SH", "600002.SH"} {
		if !top3[want] {
			t.Fatalf("expected %s in top 3 ETF resonant peers, got %+v", want, res.Positive[:3])
		}
	}
}

func TestSnapshotRecallColdStartCombinesSectorAndCrossSector(t *testing.T) {
	rows := []foundation.MarketSnapshotRow{
		{Symbol: "600000.SH", Name: "目标股", Price: 10.5, Open: 10.1, High: 10.6, Low: 10.0, PreviousClose: 10.0, ChangePercent: 5.0, Amount: 5e8, VolumeRatio: 2.2},
		{Symbol: "600001.SH", Name: "同题材强跟", Price: 20.9, Open: 20.2, High: 21.0, Low: 20.0, PreviousClose: 20.0, ChangePercent: 4.5, Amount: 4e8, VolumeRatio: 2.0},
		{Symbol: "600002.SH", Name: "跨板块相似", Price: 15.7, Open: 15.1, High: 15.8, Low: 15.0, PreviousClose: 15.0, ChangePercent: 4.8, Amount: 6e8, VolumeRatio: 2.1},
		{Symbol: "600003.SH", Name: "反向大跌", Price: 9.4, Open: 10.0, High: 10.1, Low: 9.3, PreviousClose: 10.0, ChangePercent: -6.0, Amount: 5e8, VolumeRatio: 2.5},
	}
	pos, seesaw, _ := SnapshotRecall("600000.SH", rows, map[string]bool{"600001.SH": true}, false, 10)
	if len(pos) < 2 || pos[0].Symbol != "600001.SH" {
		t.Fatalf("expected same-sector peer first in cold-start recall, got %+v", pos)
	}
	if len(seesaw) == 0 || seesaw[0].Symbol != "600003.SH" {
		t.Fatalf("expected 600003.SH in cold-start seesaw list, got %+v", seesaw)
	}
}

func BenchmarkCoarseScan5000(b *testing.B) {
	matrix := populateTestMatrix(5000, 120)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		res := matrix.CoarseScan("600000.SH", CoarseScanOptions{
			OrthogonalMarket: true,
			PositiveLimit:    28,
			SeesawLimit:      3,
		})
		if !res.Ready || len(res.Positive) == 0 {
			b.Fatal("coarse scan failed in benchmark")
		}
	}
}
