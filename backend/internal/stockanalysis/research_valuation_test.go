package stockanalysis

import (
	"math"
	"strings"
	"testing"
	"time"

	"easy-stock/backend/internal/foundation"
)

func TestQuarterlyFinancialsTTMValuationAndArchetypeForSemiconductorInflection(t *testing.T) {
	now := time.Date(2026, 12, 24, 15, 0, 0, 0, foundation.AStockLocation)
	allFields := []string{
		"revenue", "revenue_yoy", "net_profit", "net_profit_yoy",
		"deducted_net_profit", "deducted_net_profit_yoy",
		"gross_margin", "operating_cash_flow", "research_expense",
		"monetary_funds", "trading_financial_assets", "inventory", "inventory_yoy",
		"contract_liabilities", "contract_liabilities_yoy", "interest_bearing_debt", "parent_equity",
	}
	history := []foundation.StockFundamentals{
		{
			Symbol: "688220.SH", ReportDate: "2026-09-30", ReportName: "2026三季报", PublishedAt: now.AddDate(0, -1, 0),
			Revenue: 38.14e8, NetProfit: 3.58e8, DeductedNetProfit: 0.85e8, DeductedNetProfitAvailable: true,
			GrossMargin: 30.80, OperatingCashFlow: -2.37e8, ResearchExpense: 9.04e8,
			MonetaryFunds: 27.03e8, TradingFinancialAssets: 0.40e8, Inventory: 26.13e8, InventoryYearOverYear: 70.01,
			ContractLiabilities: 8.87e8, ContractLiabilitiesYearOverYear: 346.37, InterestBearingDebt: 4.53e8, ParentEquity: 60.04e8,
			Meta: foundation.SourceMeta{Source: "eastmoney:f10-financials", AvailableFields: allFields},
		},
		{
			Symbol: "688220.SH", ReportDate: "2026-06-30", ReportName: "2026中报", PublishedAt: now.AddDate(0, -3, 0),
			Revenue: 24.51e8, NetProfit: 1.50e8, DeductedNetProfit: -0.59e8, DeductedNetProfitAvailable: true,
			GrossMargin: 29.10, OperatingCashFlow: -3.77e8, ResearchExpense: 6.10e8,
			Meta: foundation.SourceMeta{Source: "eastmoney:f10-financials", AvailableFields: allFields},
		},
		{
			Symbol: "688220.SH", ReportDate: "2026-03-31", ReportName: "2026一季报", PublishedAt: now.AddDate(0, -7, 0),
			Revenue: 11.20e8, NetProfit: 0.30e8, DeductedNetProfit: -0.40e8, DeductedNetProfitAvailable: true,
			GrossMargin: 27.50, OperatingCashFlow: -2.10e8, ResearchExpense: 3.00e8,
			Meta: foundation.SourceMeta{Source: "eastmoney:f10-financials", AvailableFields: allFields},
		},
		{
			Symbol: "688220.SH", ReportDate: "2025-12-31", ReportName: "2025年报", PublishedAt: now.AddDate(0, -8, 0),
			Revenue: 38.17e8, NetProfit: -3.90e8, DeductedNetProfit: -5.79e8, DeductedNetProfitAvailable: true,
			GrossMargin: 23.40, ResearchExpense: 12.99e8,
			Meta: foundation.SourceMeta{Source: "eastmoney:f10-financials", AvailableFields: allFields},
		},
		{
			Symbol: "688220.SH", ReportDate: "2025-09-30", ReportName: "2025三季报", PublishedAt: now.AddDate(-1, -1, 0),
			Revenue: 28.80e8, NetProfit: -3.27e8, DeductedNetProfit: -4.88e8, DeductedNetProfitAvailable: true,
			GrossMargin: 23.10, ResearchExpense: 10.05e8,
			Meta: foundation.SourceMeta{Source: "eastmoney:f10-financials", AvailableFields: allFields},
		},
	}

	// Verify TTM revenue = 38.14 + 38.17 - 28.80 = 47.51 亿
	ttm := ComputeRevenueTTM(history)
	if ttm == nil || math.Abs(*ttm-47.51e8) > 1e5 {
		t.Fatalf("expected RevenueTTM ~47.51e8, got %v", ttm)
	}

	// Verify single-quarter decomposition: 2026Q3 deducted profit = 0.85 - (-0.59) = +1.44 亿
	signals := BuildFinancialSignals(history)
	if signals == nil || len(signals.Quarterly) < 3 {
		t.Fatalf("expected >=3 quarterly rows, got %+v", signals)
	}
	q3 := signals.Quarterly[0]
	if q3.Quarter != "2026Q3" || q3.DeductedNetProfit == nil || math.Abs(*q3.DeductedNetProfit-1.44e8) > 1e5 {
		t.Fatalf("expected 2026Q3 deducted net profit +1.44e8, got %+v", q3)
	}
	if signals.ResearchRatioDeltaPP == nil || *signals.ResearchRatioDeltaPP >= -5 {
		t.Fatalf("expected R&D ratio scissor drop > 5pp, got %+v", signals.ResearchRatioDeltaPP)
	}
	joinedSignals := strings.Join(signals.Signals, "\n")
	for _, want := range []string{"单季扣非归母净利转正", "研发费率下行剪刀差", "现金安全垫", "存货排雷重点", "合同负债"} {
		if !strings.Contains(joinedSignals, want) {
			t.Fatalf("expected signal %q in %s", want, joinedSignals)
		}
	}

	gm1, gm2, gm3 := 27.77, 36.96, 99.83
	segments := BuildBusinessSegmentsSnapshot([]foundation.StockBusinessSegment{
		{Symbol: "688220.SH", ReportDate: "2026-06-30", Classification: "product", Name: "芯片产品销售", Revenue: 21.14e8, RevenueRatio: 86.23, GrossMargin: &gm1},
		{Symbol: "688220.SH", ReportDate: "2026-06-30", Classification: "product", Name: "芯片定制业务", Revenue: 3.22e8, RevenueRatio: 13.13, GrossMargin: &gm2},
		{Symbol: "688220.SH", ReportDate: "2026-06-30", Classification: "product", Name: "半导体IP授权", Revenue: 0.16e8, RevenueRatio: 0.64, GrossMargin: &gm3},
	})
	if segments == nil || !strings.Contains(segments.Summary, "芯片产品销售") {
		t.Fatalf("unexpected segments snapshot: %+v", segments)
	}

	pe, pb, mcap := 104.71, 5.16, 309.54e8
	peerPE1, peerPE2, peerPB1, peerPB2 := 80.0, 120.0, 6.0, 10.0
	input := Input{
		Symbol:   "688220.SH",
		Industry: "半导体",
		Business: "蜂窝基带芯片、智能SoC及AI ASIC芯片定制",
		Quote: foundation.Quote{
			Symbol: "688220.SH", Name: "翱捷科技-U", Price: 74.00, TradeTime: now,
			Valuation: &foundation.StockValuation{
				Symbol: "688220.SH", PETTM: &pe, PB: &pb, TotalMarketCap: &mcap, TradeTime: now,
				Meta: foundation.SourceMeta{Source: "tencent:stock-valuation"},
			},
		},
		FinancialHistory: history,
		BusinessSegments: segments.Products,
		ResearchPeers: ResearchPeerGroup{
			Basis: "行业：半导体",
			Members: []ResearchPeerInput{
				{Symbol: "688521.SH", Name: "芯原股份", Valuation: &foundation.StockValuation{PETTM: &peerPE1, PB: &peerPB1}},
				{Symbol: "688008.SH", Name: "澜起科技", Valuation: &foundation.StockValuation{PETTM: &peerPE2, PB: &peerPB2}},
			},
		},
	}

	valSnap := BuildValuationSnapshot(input, now, signals, segments)
	if valSnap == nil {
		t.Fatal("expected non-nil ValuationSnapshot")
	}
	// PS-TTM = 309.54 / 47.51 ≈ 6.52x; EV = 309.54 - 27.43 + 4.53 = 286.64 -> EV/Sales ≈ 6.03x
	if valSnap.PSTTM == nil || math.Abs(*valSnap.PSTTM-6.52) > 0.05 {
		t.Fatalf("expected PS-TTM ~6.52, got %v", valSnap.PSTTM)
	}
	if valSnap.EVSalesTTM == nil || math.Abs(*valSnap.EVSalesTTM-6.03) > 0.05 {
		t.Fatalf("expected EV/Sales ~6.03, got %v", valSnap.EVSalesTTM)
	}
	if valSnap.Archetype.Key != "high_rd_growth" || !strings.Contains(strings.Join(valSnap.Archetype.PrimaryMethods, " "), "分部估值") {
		t.Fatalf("expected high_rd_growth with SOTP, got %+v", valSnap.Archetype)
	}
	if valSnap.Peers == nil || valSnap.Peers.PBMedian == nil || *valSnap.Peers.PBMedian != 8.0 {
		t.Fatalf("expected peer PB median 8.0, got %+v", valSnap.Peers)
	}
	// Quote.Price wasn't set above, so test explicit share/per-100yi math with price = 74.00:
	// 309.54e8 / 74 ≈ 4.183e8 shares -> 1e10 / 4.183e8 ≈ 23.91 yuan per 100yi cap.
	input.Quote.Price = 74.0
	valWithPrice := BuildValuationSnapshot(input, now, signals, segments)
	if valWithPrice.CurrentPrice == nil || *valWithPrice.CurrentPrice != 74.0 {
		t.Fatalf("expected CurrentPrice 74.0, got %v", valWithPrice.CurrentPrice)
	}
	if valWithPrice.ImpliedShares == nil || math.Abs(*valWithPrice.ImpliedShares-418297297) > 1000 {
		t.Fatalf("expected ImpliedShares ~4.183e8, got %v", valWithPrice.ImpliedShares)
	}
	if valWithPrice.PricePer100YiCap == nil || math.Abs(*valWithPrice.PricePer100YiCap-23.91) > 0.05 {
		t.Fatalf("expected PricePer100YiCap ~23.91, got %v", valWithPrice.PricePer100YiCap)
	}
}

func TestClassifyValuationArchetypesAcrossIndustries(t *testing.T) {
	divYield, lowPB, normalPE := 4.5, 0.78, 8.2
	bank := ClassifyValuationArchetype(
		Input{Symbol: "601398.SH", Industry: "银行"},
		&foundation.StockValuation{PETTM: &normalPE, PB: &lowPB, DividendYield: &divYield},
		nil, nil,
	)
	if bank.Key != "dividend_financial" {
		t.Fatalf("expected bank -> dividend_financial, got %+v", bank)
	}

	cyc := ClassifyValuationArchetype(
		Input{Symbol: "601899.SH", Industry: "有色金属"},
		&foundation.StockValuation{PETTM: &normalPE, PB: &lowPB},
		nil, nil,
	)
	if cyc.Key != "cyclical" {
		t.Fatalf("expected metals -> cyclical, got %+v", cyc)
	}

	maturePE, maturePB := 20.4, 6.2
	mature := ClassifyValuationArchetype(
		Input{
			Symbol: "600519.SH", Industry: "白酒",
			FinancialHistory: []foundation.StockFundamentals{{Revenue: 1500e8, NetProfit: 750e8, DeductedNetProfit: 748e8, DeductedNetProfitAvailable: true}},
		},
		&foundation.StockValuation{PETTM: &maturePE, PB: &maturePB},
		nil, nil,
	)
	if mature.Key != "mature_quality" {
		t.Fatalf("expected liquor -> mature_quality, got %+v", mature)
	}

	turnaround := ClassifyValuationArchetype(
		Input{
			Symbol: "000100.SZ", Industry: "消费电子",
			FinancialHistory: []foundation.StockFundamentals{{Revenue: 100e8, NetProfit: -2e8, DeductedNetProfit: -3e8, DeductedNetProfitAvailable: true}},
		},
		&foundation.StockValuation{PETTMNegative: true, PB: &lowPB},
		nil, nil,
	)
	if turnaround.Key != "turnaround" {
		t.Fatalf("expected unprofitable non-high-tech -> turnaround, got %+v", turnaround)
	}
}

func TestSnapshotAndEvidencePackKeepValuationSignalsAndSegments(t *testing.T) {
	now := time.Date(2026, 12, 24, 15, 0, 0, 0, foundation.AStockLocation)
	lines := make([]foundation.KLine, 30)
	for i := range lines {
		day := now.AddDate(0, 0, -(30 - i))
		lines[i] = foundation.KLine{Symbol: "688220.SH", Time: day, Open: 70, High: 75, Low: 69, Close: 74, Volume: 100000, Amount: 7.4e7}
	}
	pe, pb, mcap, gm := 104.71, 5.16, 309.54e8, 36.96
	input := Input{
		Symbol: "688220.SH", Industry: "半导体",
		Quote: foundation.Quote{
			Symbol: "688220.SH", Name: "翱捷科技-U", Price: 74, TradeTime: now,
			Valuation: &foundation.StockValuation{Symbol: "688220.SH", PETTM: &pe, PB: &pb, TotalMarketCap: &mcap, TradeTime: now, Meta: foundation.SourceMeta{Source: "tencent:stock-valuation"}},
		},
		KLines: lines,
		FinancialHistory: []foundation.StockFundamentals{{
			Symbol: "688220.SH", ReportDate: "2026-09-30", ReportName: "2026三季报", PublishedAt: now.AddDate(0, -1, 0),
			Revenue: 38.14e8, NetProfit: 3.58e8, ResearchExpense: 9.04e8, Inventory: 26.13e8, MonetaryFunds: 27.03e8,
			Meta: foundation.SourceMeta{Source: "eastmoney:f10-financials", AvailableFields: []string{"revenue", "net_profit", "research_expense", "inventory", "monetary_funds"}},
		}},
		BusinessSegments: []foundation.StockBusinessSegment{
			{Symbol: "688220.SH", ReportDate: "2026-06-30", Classification: "product", Name: "芯片定制业务", Revenue: 3.22e8, RevenueRatio: 13.13, GrossMargin: &gm},
		},
	}
	analysis, err := Analyze(input)
	if err != nil {
		t.Fatal(err)
	}
	snapshot := BuildResearchSnapshot(input, analysis, now)
	pack := buildResearchEvidencePack(snapshot, ResearchRequest{AnalysisLevel: ResearchLevelStandard}, researchPromptSynthesis, nil)
	present := map[string]bool{}
	for _, card := range pack.Evidence {
		present[card.ID] = true
	}
	for _, want := range []string{"f-valuation", "f-financial-signals", "f-segments"} {
		if !present[want] {
			t.Fatalf("standard evidence pack missing %s (got %v)", want, present)
		}
	}
}

func TestBuildResearchSnapshotIncludes120DayRangeAnchors(t *testing.T) {
	now := time.Date(2026, 12, 29, 15, 0, 0, 0, foundation.AStockLocation)
	lines := make([]foundation.KLine, 130)
	for i := range lines {
		day := now.AddDate(0, 0, -(130 - i))
		hi, lo, closePx := 82.0, 68.0, 72.1
		if i == 20 { // inside 120d window, outside 60d window
			hi = 133.5
		}
		if i == 25 { // inside 120d window, outside 60d window
			lo = 58.2
		}
		if i == 80 { // inside 60d window, outside 20d window
			hi = 118.43
			lo = 64.09
		}
		lines[i] = foundation.KLine{Symbol: "688220.SH", Time: day, Open: 71, High: hi, Low: lo, Close: closePx, Volume: 100000, Amount: 7.2e7}
	}
	input := Input{
		Symbol: "688220.SH",
		Quote:  foundation.Quote{Symbol: "688220.SH", Name: "翱捷科技-U", Price: 72.1, TradeTime: now},
		KLines: lines,
	}
	analysis, err := Analyze(input)
	if err != nil {
		t.Fatal(err)
	}
	snapshot := BuildResearchSnapshot(input, analysis, now)
	anchors := map[string]PriceAnchor{}
	for _, a := range snapshot.Anchors {
		anchors[a.ID] = a
	}
	if anchors["range_high_120"].Price != 133.5 {
		t.Fatalf("expected range_high_120=133.5, got %+v", anchors["range_high_120"])
	}
	if anchors["range_low_120"].Price != 58.2 {
		t.Fatalf("expected range_low_120=58.2, got %+v", anchors["range_low_120"])
	}
}
