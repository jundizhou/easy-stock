package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"easy-stock/backend/internal/foundation"
	"easy-stock/backend/internal/resonance"
)

type stubIntradayTrendsProvider struct {
	series map[string]foundation.IntradaySeries
}

func (s stubIntradayTrendsProvider) IntradayTrends(_ context.Context, symbol string, _ int) (foundation.IntradaySeries, error) {
	resolved, _, err := foundation.ResolveBenchmarkSymbol(symbol)
	if err != nil {
		return foundation.IntradaySeries{}, err
	}
	if item, ok := s.series[resolved.Canonical]; ok {
		return item, nil
	}
	return foundation.IntradaySeries{}, fmt.Errorf("missing stub intraday series for %s", resolved.Canonical)
}

type stubResonanceSnapshot struct {
	rows []foundation.MarketSnapshotRow
}

func (s stubResonanceSnapshot) MarketSnapshot(context.Context) ([]foundation.MarketSnapshotRow, foundation.SourceMeta, error) {
	return s.rows, foundation.SourceMeta{Source: "stub", TradeDate: "2026-12-28", FetchedAt: time.Now()}, nil
}

type stubResonanceCatalog struct {
	entries []foundation.StockCatalogEntry
}

func (s stubResonanceCatalog) StockCatalog(context.Context) ([]foundation.StockCatalogEntry, error) {
	return s.entries, nil
}

func buildStubSeries(symbol, name, instType string, preClose float64, scale float64) foundation.IntradaySeries {
	makeDay := func(tradeDate string, live bool) foundation.IntradayDay {
		pts := make([]foundation.IntradayPoint, 0, 60)
		price := preClose
		for i := 0; i < 60; i++ {
			hh := 9 + (30+i)/60
			mm := (30 + i) % 60
			r := 0.0002 * math.Sin(float64(i)/5.0)
			amt := 1e7
			if live {
				wave := 0.0012*math.Sin(float64(i)/4.0) + 0.0008*math.Cos(float64(i)/7.0)
				if i >= 20 && i <= 23 {
					wave += 0.0045
					amt = 3.2e7
				}
				r = scale * wave
			}
			open := price
			price *= math.Exp(r)
			pts = append(pts, foundation.IntradayPoint{
				Time:          fmt.Sprintf("%02d:%02d", hh, mm),
				TradeDate:     tradeDate,
				Open:          open,
				High:          math.Max(open, price),
				Low:           math.Min(open, price),
				Close:         price,
				Volume:        amt / price,
				Amount:        amt,
				Average:       (open + price) / 2,
				ChangePercent: (price/preClose - 1) * 100,
			})
		}
		return foundation.IntradayDay{TradeDate: tradeDate, PreClose: preClose, Points: pts}
	}
	return foundation.IntradaySeries{
		Symbol:         symbol,
		Name:           name,
		InstrumentType: instType,
		PreClose:       preClose,
		TradeDate:      "2026-12-28",
		Days:           []foundation.IntradayDay{makeDay("2026-12-25", false), makeDay("2026-12-28", true)},
		Meta:           foundation.SourceMeta{Source: "stub:trends2", TradeDate: "2026-12-28", FetchedAt: time.Now()},
	}
}

func TestMarketResonanceCompareAndScanEndpoints(t *testing.T) {
	stubSeries := stubIntradayTrendsProvider{
		series: map[string]foundation.IntradaySeries{
			"600519.SH": buildStubSeries("600519.SH", "贵州茅台", "stock", 1500, 1.0),
			"000858.SZ": buildStubSeries("000858.SZ", "五粮液", "stock", 130, 1.15),
			"000568.SZ": buildStubSeries("000568.SZ", "泸州老窖", "stock", 120, -1.05),
			"000300.SH": buildStubSeries("000300.SH", "沪深300", "index", 4000, 0.35),
		},
	}

	// Build >= fullMarketMinRows rows so monitorSnapshotChain accepts the deterministic stub
	// without falling back to any live network provider.
	snapRows := make([]foundation.MarketSnapshotRow, 0, fullMarketMinRows+5)
	snapRows = append(snapRows,
		foundation.MarketSnapshotRow{Symbol: "600519.SH", Name: "贵州茅台", Price: 1530, Open: 1505, High: 1535, Low: 1500, PreviousClose: 1500, ChangePercent: 2.0, Amount: 5e9, VolumeRatio: 1.8, TradeDate: "2026-12-28"},
		foundation.MarketSnapshotRow{Symbol: "000858.SZ", Name: "五粮液", Price: 133, Open: 130.5, High: 133.5, Low: 130, PreviousClose: 130, ChangePercent: 2.3, Amount: 3e9, VolumeRatio: 1.9, TradeDate: "2026-12-28"},
		foundation.MarketSnapshotRow{Symbol: "000568.SZ", Name: "泸州老窖", Price: 117, Open: 120, High: 120.5, Low: 116.5, PreviousClose: 120, ChangePercent: -2.5, Amount: 2e9, VolumeRatio: 2.1, TradeDate: "2026-12-28"},
	)
	for i := 0; i < fullMarketMinRows; i++ {
		snapRows = append(snapRows, foundation.MarketSnapshotRow{
			Symbol:        fmt.Sprintf("%06d.SZ", 1000+i),
			Name:          fmt.Sprintf("填充股%d", i),
			Price:         10.0,
			Open:          10.0,
			High:          10.0,
			Low:           10.0,
			PreviousClose: 10.0,
			ChangePercent: 0,
			Amount:        1e6, // below liquidity filter
			VolumeRatio:   0.5,
			TradeDate:     "2026-12-28",
		})
	}

	catalog := stubResonanceCatalog{
		entries: []foundation.StockCatalogEntry{
			{BoardStock: foundation.BoardStock{Symbol: "600519.SH", Name: "贵州茅台"}, Industry: "白酒", Concepts: []string{"核心资产"}},
			{BoardStock: foundation.BoardStock{Symbol: "000858.SZ", Name: "五粮液"}, Industry: "白酒", Concepts: []string{"核心资产"}},
			{BoardStock: foundation.BoardStock{Symbol: "000568.SZ", Name: "泸州老窖"}, Industry: "白酒", Concepts: []string{"核心资产"}},
		},
	}

	server := NewServer(Config{
		IntradayTrends:  stubSeries,
		MonitorSnapshot: stubResonanceSnapshot{rows: snapRows},
		StockDirectory:  catalog,
	})
	defer server.Close()

	// 1. Status endpoint
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/market/resonance/status", nil)
	server.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status endpoint returned %d: %s", rec.Code, rec.Body.String())
	}

	// 2. Compare endpoint (including index alias "csi300")
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/market/resonance/compare?target=600519.SH&benchmark=csi300", nil)
	server.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("compare endpoint returned %d: %s", rec.Code, rec.Body.String())
	}
	var comparePayload struct {
		Data resonance.CompareResult `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &comparePayload); err != nil {
		t.Fatalf("decode compare response: %v", err)
	}
	if comparePayload.Data.Benchmark.Symbol != "000300.SH" || comparePayload.Data.SessionScore < 70 {
		t.Fatalf("unexpected compare payload: bench=%s score=%d", comparePayload.Data.Benchmark.Symbol, comparePayload.Data.SessionScore)
	}
	if len(comparePayload.Data.Chart) == 0 {
		t.Fatal("expected non-empty intraday chart series")
	}

	// 3. Same target and benchmark returns 400
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/market/resonance/compare?target=600519.SH&benchmark=600519.SH", nil)
	server.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for identical pair, got %d", rec.Code)
	}

	// 4. Scan endpoint (cold-start snapshot recall -> Stage 2 exact 4D refine)
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/market/resonance/scan?symbol=600519.SH&scope=market&limit=5&orthogonal=0", nil)
	server.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("scan endpoint returned %d: %s", rec.Code, rec.Body.String())
	}
	var scanPayload struct {
		Data resonance.ScanResult `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &scanPayload); err != nil {
		t.Fatalf("decode scan response: %v", err)
	}
	if scanPayload.Data.ScanMode != "cold_start_recall" {
		t.Fatalf("expected cold_start_recall mode initially, got %q", scanPayload.Data.ScanMode)
	}
	if len(scanPayload.Data.Items) == 0 || scanPayload.Data.Items[0].Symbol != "000858.SZ" {
		t.Fatalf("expected 000858.SZ ranked #1 resonant stock, got %+v", scanPayload.Data.Items)
	}
	foundIndex := false
	for _, item := range scanPayload.Data.Items {
		if item.Symbol == "000300.SH" && item.InstrumentType == "index" {
			foundIndex = true
			break
		}
	}
	if !foundIndex {
		t.Fatalf("expected major index 000300.SH included in unified scan ranking, got %+v", scanPayload.Data.Items)
	}
	if len(scanPayload.Data.SeesawItems) == 0 || scanPayload.Data.SeesawItems[0].Symbol != "000568.SZ" {
		t.Fatalf("expected 000568.SZ in seesaw_items, got %+v", scanPayload.Data.SeesawItems)
	}

	// 5. Matrix-powered fast scan after accumulating 20 trading minutes
	base := time.Date(2026, 12, 28, 9, 30, 0, 0, foundation.AStockLocation)
	pA, pB, pC := 1500.0, 130.0, 120.0
	aA, aB, aC := 0.0, 0.0, 0.0
	for m := 0; m < 25; m++ {
		w := 0.002 * math.Sin(float64(m)/3.0)
		pA *= math.Exp(w)
		pB *= math.Exp(1.1 * w)
		pC *= math.Exp(-1.1 * w)
		aA += 1e8
		aB += 8e7
		aC += 7e7
		server.resonanceMatrix.RecordSnapshot([]foundation.MarketSnapshotRow{
			{Symbol: "600519.SH", Name: "贵州茅台", Price: pA, PreviousClose: 1500, ChangePercent: (pA/1500 - 1) * 100, Amount: aA, VolumeRatio: 1.5, TradeDate: "2026-12-28"},
			{Symbol: "000858.SZ", Name: "五粮液", Price: pB, PreviousClose: 130, ChangePercent: (pB/130 - 1) * 100, Amount: aB, VolumeRatio: 1.6, TradeDate: "2026-12-28"},
			{Symbol: "000568.SZ", Name: "泸州老窖", Price: pC, PreviousClose: 120, ChangePercent: (pC/120 - 1) * 100, Amount: aC, VolumeRatio: 1.7, TradeDate: "2026-12-28"},
		}, foundation.SourceMeta{TradeDate: "2026-12-28"}, base.Add(time.Duration(m)*time.Minute))
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/market/resonance/scan?symbol=600519.SH&scope=sector&limit=5&orthogonal=0&fast=1", nil)
	server.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("fast matrix scan returned %d: %s", rec.Code, rec.Body.String())
	}
	var fastPayload struct {
		Data resonance.ScanResult `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &fastPayload); err != nil {
		t.Fatalf("decode fast scan: %v", err)
	}
	if fastPayload.Data.ScanMode != "intraday_matrix" || !fastPayload.Data.FastOnly {
		t.Fatalf("expected intraday_matrix fast_only scan, got %+v", fastPayload.Data)
	}
	if len(fastPayload.Data.Items) == 0 || fastPayload.Data.Items[0].Symbol != "000858.SZ" {
		t.Fatalf("expected 000858.SZ from matrix fast scan, got %+v", fastPayload.Data.Items)
	}
}
