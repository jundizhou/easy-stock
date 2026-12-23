package stockanalysis

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"easy-stock/backend/internal/foundation"
)

func fixtureTradingLogic() *ResearchTradingLogic {
	return &ResearchTradingLogic{
		Business:  &ResearchClaim{Text: "公司研发端侧NPU与SoC产品", Kind: "fact", SourceIDs: []string{"f-business"}},
		Mainlines: []ResearchLogicItem{{Name: "端侧AI", Explanation: ResearchClaim{Text: "端侧NPU新品提供增长预期，是否主导近期价格仍待核实", Kind: "fact", SourceIDs: []string{"f-business"}}, EvidenceLevel: "sufficient", MarketStatus: "supported", MarketEvidence: &ResearchClaim{Text: "个股上涨不能证明端侧AI板块共振", Kind: "inference", SourceIDs: []string{"m-price"}}}},
		Secondary: []ResearchLogicItem{}, Catalysts: []ResearchClaim{}, Gaps: []string{},
	}
}

func TestTradingLogicSurvivesEveryResearchLevelWithoutExtraModelCalls(t *testing.T) {
	for _, level := range []ResearchLevel{ResearchLevelQuick, ResearchLevelStandard, ResearchLevelDeep} {
		t.Run(string(level), func(t *testing.T) {
			analysis, snapshot := researchFixture(t)
			for i := range snapshot.Sources {
				if snapshot.Sources[i].ID == "f-business" {
					snapshot.Sources[i].Content = "公司研发端侧NPU与SoC产品"
				}
			}
			baseline := analysis.Scorecard
			result := validResearch()
			result.TradingLogic = fixtureTradingLogic()
			encoded, _ := json.Marshal(result)
			prompter := &researchTestPrompter{respond: func(call int, prompt string) (string, error) {
				if level == ResearchLevelDeep && call == 1 {
					return `{"questions":[{"question":"核实新品进展","why":"影响增长预期","tool":"news","query":"端侧AI"}]}`, nil
				}
				return string(encoded), nil
			}}
			supplements := 0
			err := RunResearch(context.Background(), prompter, &snapshot, &analysis, ResearchRequest{Symbol: analysis.Symbol, Purpose: "observe", Horizon: "swing", AnalysisLevel: level}, "fixture", func(context.Context, ResearchSnapshot, ResearchQuestion) ([]ResearchSource, error) {
				supplements++
				return nil, nil
			}, nil)
			if err != nil {
				t.Fatal(err)
			}
			want := map[ResearchLevel]int{ResearchLevelQuick: 1, ResearchLevelStandard: 2, ResearchLevelDeep: 3}[level]
			if prompter.calls != want || (level == ResearchLevelDeep && supplements != 1) {
				t.Fatalf("calls=%d supplements=%d", prompter.calls, supplements)
			}
			logic := analysis.ResearchReport.TradingLogic
			if logic == nil || len(logic.Mainlines) != 1 || logic.Mainlines[0].Name != "端侧AI" || logic.Mainlines[0].MarketStatus != "unverified" || logic.Mainlines[0].EvidenceLevel != "sufficient" || logic.Mainlines[0].Explanation.Kind != "inference" {
				t.Fatalf("lost or overstated logic: %+v", logic)
			}
			if !reflect.DeepEqual(baseline, analysis.Scorecard) {
				t.Fatal("AI changed quantitative scores")
			}
		})
	}
}

func TestTradingLogicDropsBadReferencesWithoutDiscardingGoodReport(t *testing.T) {
	_, snapshot := researchFixture(t)
	result := validResearch()
	result.TradingLogic = fixtureTradingLogic()
	result.TradingLogic.Secondary = []ResearchLogicItem{{Name: "CPO", Explanation: ResearchClaim{Text: "无证据业务映射", SourceIDs: []string{"made-up"}}}}
	result.TradingLogic.Catalysts = []ResearchClaim{{Text: "不存在的上市事件", SourceIDs: []string{"made-up"}}}
	if _, err := validateResearch(&result, snapshot); err != nil {
		t.Fatal(err)
	}
	if len(result.TradingLogic.Secondary) != 0 || len(result.TradingLogic.Catalysts) != 0 || len(result.TradingLogic.Gaps) == 0 || len(result.TradingLogic.Mainlines) != 1 {
		t.Fatalf("invalid optional logic contaminated report: %+v", result.TradingLogic)
	}
	news := NewResearchSource("news", "新品报道", "端侧NPU新品进展", "test", "", snapshot.CutoffAt.Add(-time.Hour), snapshot.CutoffAt)
	AppendResearchSources(&snapshot, []ResearchSource{news})
	result = validResearch()
	result.TradingLogic = fixtureTradingLogic()
	result.TradingLogic.Mainlines[0].Explanation.SourceIDs = []string{news.ID}
	if _, err := validateResearch(&result, snapshot); err != nil {
		t.Fatal(err)
	}
	if result.TradingLogic.Mainlines[0].EvidenceLevel != "limited" {
		t.Fatal("untraceable news treated as usable company evidence")
	}
}

func TestTradingLogicMarketConfirmationRequiresMatchingFreshUsableTopic(t *testing.T) {
	cutoff := time.Date(2026, 10, 3, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name, date          string
		usable, carry, want bool
	}{
		{"端侧AI", "2026-09-30", true, false, true},
		{"集成电路", "2026-09-30", true, false, false},
		{"端侧AI", "2026-09-30", true, true, false},
		{"端侧AI", "2026-09-30", false, false, false},
		{"端侧AI", "2026-09-01", true, false, false},
		{"端侧AI", "2026-10-04", true, false, false},
	} {
		source := ResearchSource{ID: "m-themes", Content: fmt.Sprintf(`[{"name":%q,"trade_date":%q,"usable_for_current_move":%t,"carry_forward":%t}]`, tc.name, tc.date, tc.usable, tc.carry)}
		if got := tradingLogicMarketUsable(source, "端侧AI", cutoff); got != tc.want {
			t.Fatalf("%+v got=%v", tc, got)
		}
	}
	source := ResearchSource{ID: "m-sector", Content: `{"as_of":"2026-09-30","peer_group":"行业目录：集成电路","selection_scope":"industry_directory","windows":{"2d":{"sample_size":10,"end_date":"2026-09-30"}}}`}
	if tradingLogicMarketUsable(source, "端侧AI", cutoff) {
		t.Fatal("broad industry confirmed specific AI theme")
	}
}

func TestTargetedNewsSurvivesEvidenceCompressionAndPrompt(t *testing.T) {
	_, snapshot := researchFixture(t)
	for i := 0; i < 18; i++ {
		AppendResearchSources(&snapshot, []ResearchSource{NewResearchSource("announcement", fmt.Sprintf("公告%d", i), "公司项目经营风险与投资公告正文。", "fixture", fmt.Sprintf("https://example.com/a%d", i), snapshot.CutoffAt.Add(-time.Hour), snapshot.CutoffAt)})
	}
	news := NewResearchSource("news", "新品研发", "测试股票端侧NPU新品研发进展。新闻检索摘要非全文。", "eastmoney:stock-news-search:fixture", "https://example.com/npu", snapshot.CutoffAt.Add(-time.Hour), snapshot.CutoffAt)
	AppendResearchSources(&snapshot, []ResearchSource{news})
	for _, level := range []ResearchLevel{ResearchLevelStandard, ResearchLevelDeep} {
		pack := buildResearchCoreEvidencePack(snapshot, ResearchRequest{AnalysisLevel: level}, ResearchOutline{})
		found := false
		for _, card := range pack.Evidence {
			found = found || card.ID == news.ID
		}
		if !found {
			t.Fatalf("%s discarded targeted company story", level)
		}
	}
	if prompt := ResearchSynthesisPrompt(snapshot, ResearchRequest{}, ResearchOutline{}); !strings.Contains(prompt, `"trading_logic"`) || !strings.Contains(prompt, "不能自动等同") {
		t.Fatal("missing structured logic instructions")
	}
}

func TestTradingLogicMatchesIndustryPrefixProxyAndFundamentalMainlines(t *testing.T) {
	cutoff := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	sector := ResearchSource{
		ID:      "m-sector",
		Content: `{"as_of":"2026-12-22","peer_group":"行业：公路铁路","selection_scope":"industry_directory","windows":{"1d":{"sample_size":24,"end_date":"2026-12-22"}}}`,
	}
	if matched, proxy := tradingLogicMarketMatch(sector, "公路铁路温和共振", cutoff); !matched || proxy {
		t.Fatalf("expected industry prefix + substring match, got matched=%v proxy=%v", matched, proxy)
	}
	intersection := ResearchSource{
		ID:      "m-sector",
		Content: `{"as_of":"2026-12-22","peer_group":"行业概念：电力设备 / 锂电池","selection_scope":"industry_business_concept_intersection","windows":{"2d":{"sample_size":12,"end_date":"2026-12-22"}}}`,
	}
	if matched, proxy := tradingLogicMarketMatch(intersection, "锂电池景气修复", cutoff); !matched || proxy {
		t.Fatalf("expected intersection concept match, got matched=%v proxy=%v", matched, proxy)
	}
	broad := ResearchSource{
		ID:      "m-sector",
		Content: `{"as_of":"2026-12-22","peer_group":"行业：电力设备","selection_scope":"broad_industry_fallback","windows":{"2d":{"sample_size":24,"end_date":"2026-12-22"}}}`,
	}
	if matched, proxy := tradingLogicMarketMatch(broad, "电力设备板块修复", cutoff); !matched || !proxy {
		t.Fatalf("expected broad industry proxy match, got matched=%v proxy=%v", matched, proxy)
	}
	if matched, _ := tradingLogicMarketMatch(broad, "端侧AI", cutoff); matched {
		t.Fatal("broad industry must still reject unrelated theme")
	}

	_, snapshot := researchFixture(t)
	result := validResearch()
	result.TradingLogic = &ResearchTradingLogic{
		Mainlines: []ResearchLogicItem{
			{
				Name:          "京沪线客运盈利稳增",
				LogicType:     "fundamental",
				Explanation:   ResearchClaim{Text: "三季报营收与净利稳步增长", Kind: "inference", SourceIDs: []string{"f-business"}},
				EvidenceLevel: "sufficient",
				MarketStatus:  "fundamental_only",
				Gaps:          []string{},
			},
		},
		Secondary: []ResearchLogicItem{},
		Catalysts: []ResearchClaim{},
		Gaps:      []string{},
	}
	if _, err := validateResearch(&result, snapshot); err != nil {
		t.Fatal(err)
	}
	item := result.TradingLogic.Mainlines[0]
	if item.MarketStatus != "fundamental_only" {
		t.Fatalf("expected fundamental_only, got %q", item.MarketStatus)
	}
	if len(item.Gaps) != 0 {
		t.Fatalf("fundamental mainline should not get forced resonance gap: %+v", item.Gaps)
	}
}

func TestMoveAttributionGateAndDisclosureSeparation(t *testing.T) {
	// Normal fluctuation (+1.32% vs peers +0.11%, 2d excess -0.07pp) must gate off single-day attribution rules.
	bars := make([]AIDailyBar, 25)
	for i := range bars {
		bars[i] = AIDailyBar{Date: fmt.Sprintf("2026-11-%02d", i+1), Close: 5.30, Volume: 1000}
	}
	bars[24].Close = 5.37
	bars[24].Volume = 1100
	normal := classifyResearchMoveRegime("601816.SH", bars, map[string]float64{"1d": 1.32, "2d": 1.13}, map[string]researchPeerWindow{
		"1d": {SampleSize: 24, RisingCount: 14, MeanReturn: 0.11, StockReturn: 1.32, StockExcess: 1.21},
		"2d": {SampleSize: 24, RisingCount: 15, MeanReturn: 1.20, StockReturn: 1.13, StockExcess: -0.07},
	}, false)
	if normal.Regime != "normal_fluctuation" || normal.NeedsCatalyst {
		t.Fatalf("expected normal_fluctuation, got %+v", normal)
	}
	resonance := classifyResearchMoveRegime("601816.SH", bars, map[string]float64{"1d": 3.8, "2d": 5.4}, map[string]researchPeerWindow{
		"1d": {SampleSize: 24, RisingCount: 20, MeanReturn: 3.1, StockReturn: 3.8, StockExcess: 0.7},
		"2d": {SampleSize: 24, RisingCount: 21, MeanReturn: 4.5, StockReturn: 5.4, StockExcess: 0.9},
	}, false)
	if resonance.Regime != "sector_resonance" || resonance.NeedsCatalyst {
		t.Fatalf("expected sector_resonance, got %+v", resonance)
	}
	idiosyncratic := classifyResearchMoveRegime("601816.SH", bars, map[string]float64{"1d": 6.2}, map[string]researchPeerWindow{
		"1d": {SampleSize: 24, RisingCount: 10, MeanReturn: 0.3, StockReturn: 6.2, StockExcess: 5.9},
	}, false)
	if idiosyncratic.Regime != "idiosyncratic_move" || !idiosyncratic.NeedsCatalyst {
		t.Fatalf("expected idiosyncratic_move, got %+v", idiosyncratic)
	}

	_, snapshot := researchFixture(t)
	sectorJSON, _ := json.Marshal(map[string]any{"as_of": "2026-11-25", "move_regime": normal})
	snapshot.Sources = append(snapshot.Sources, ResearchSource{ID: "m-sector", Kind: "calculation", Content: string(sectorJSON)})
	prompt := ResearchSynthesisPrompt(snapshot, ResearchRequest{Purpose: "holding", Horizon: "swing"}, ResearchOutline{})
	if !strings.Contains(prompt, "normal_fluctuation") || !strings.Contains(prompt, "严禁") {
		t.Fatal("normal fluctuation prompt missing move gate or headline discipline")
	}
	if strings.Contains(prompt, "核心判断或替代解释必须比较") {
		t.Fatal("normal fluctuation should not force single-day abnormal move comparison")
	}

	result := validResearch()
	result.Counter = nil
	result.Limitations = []string{
		"新闻与公告为有限检索结果；未检索到不能推断不存在风险",
		"中期分红实施公告正文暂未取得",
	}
	if _, err := validateResearch(&result, snapshot); err != nil {
		t.Fatal(err)
	}
	joinedLimitations := strings.Join(result.Limitations, "\n")
	if !strings.Contains(joinedLimitations, "中期分红实施公告正文暂未取得") {
		t.Fatalf("expected material gap preserved in Limitations, got %+v", result.Limitations)
	}
	if strings.Contains(joinedLimitations, "有限检索结果") || strings.Contains(joinedLimitations, "尚未取得直接反证") || strings.Contains(joinedLimitations, "不证明因果") {
		t.Fatalf("standard disclosures leaked into Limitations: %+v", result.Limitations)
	}
	if len(result.StandardDisclosures) < 3 {
		t.Fatalf("expected standard disclosures preserved separately, got %+v", result.StandardDisclosures)
	}
}

func TestSnapshotValuationSourceAndStandardAnchors(t *testing.T) {
	pe, pb := 20.4, 1.38
	now := time.Date(2026, 12, 22, 15, 30, 0, 0, foundation.AStockLocation)
	lines := make([]foundation.KLine, 70)
	for i := range lines {
		price := 5.0 + float64(i%10)*0.05
		lines[i] = foundation.KLine{
			Symbol: "601816.SH",
			Time:   now.AddDate(0, 0, -(70 - i)),
			Open:   price,
			High:   price + 0.12,
			Low:    price - 0.10,
			Close:  price,
			Volume: 10000,
			Amount: 50000,
		}
	}
	input := Input{
		Symbol: "601816.SH",
		Quote: foundation.Quote{
			Symbol:    "601816.SH",
			Name:      "京沪高铁",
			Price:     5.37,
			TradeTime: now,
			Valuation: &foundation.StockValuation{Symbol: "601816.SH", PETTM: &pe, PB: &pb, TradeTime: now, Meta: foundation.SourceMeta{Source: "tencent:stock-valuation"}},
		},
		KLines: lines,
	}
	analysis, err := Analyze(input)
	if err != nil {
		t.Fatal(err)
	}
	snapshot := BuildResearchSnapshot(input, analysis, now)
	foundVal := false
	for _, src := range snapshot.Sources {
		if src.ID == "f-valuation" && strings.Contains(src.Content, `"pe_ttm":20.4`) && strings.Contains(src.Content, `"pb":1.38`) {
			foundVal = true
		}
	}
	if !foundVal {
		t.Fatalf("expected f-valuation source in snapshot, got %+v", snapshot.Sources)
	}
	pack := buildResearchEvidencePack(snapshot, ResearchRequest{AnalysisLevel: ResearchLevelStandard}, researchPromptSynthesis, nil)
	hasValCard := false
	for _, card := range pack.Evidence {
		if card.ID == "f-valuation" {
			hasValCard = true
		}
	}
	if !hasValCard {
		t.Fatal("standard evidence pack dropped f-valuation")
	}
	anchorIDs := map[string]bool{}
	for _, a := range pack.Anchors {
		anchorIDs[a.ID] = true
	}
	for _, want := range []string{"last_close", "ma20", "ma60", "range_high", "range_low"} {
		if !anchorIDs[want] {
			t.Fatalf("standard anchors missing %s: %+v", want, pack.Anchors)
		}
	}
	// Prefetched high-value announcements with real body text must survive into
	// the standard evidence pack ahead of title-only notices.
	divNotice := NewResearchSource("announcement", "京沪高铁:2026年中期权益分派实施公告", "本次利润分配每股派发现金红利0.0789元（含税），除权（息）日2026/12/3。", "eastmoney:announcement", "https://data.eastmoney.com/notices/detail/601816/AN1.html", now.AddDate(0, 0, -20), now)
	titleNotice := NewResearchSource("announcement", "京沪高铁:内幕信息管理办法", "京沪高铁:内幕信息管理办法", "eastmoney:announcement", "https://data.eastmoney.com/notices/detail/601816/AN2.html", now.AddDate(0, 0, -1), now)
	AppendResearchSources(&snapshot, []ResearchSource{titleNotice, divNotice})
	packWithNotices := buildResearchEvidencePack(snapshot, ResearchRequest{AnalysisLevel: ResearchLevelStandard}, researchPromptSynthesis, nil)
	foundDiv := false
	for _, card := range packWithNotices.Evidence {
		if card.ID == divNotice.ID && strings.Contains(card.Text, "0.0789元") {
			foundDiv = true
		}
	}
	if !foundDiv {
		t.Fatalf("standard evidence pack dropped prefetched dividend notice body: %+v", packWithNotices.Evidence)
	}
}
