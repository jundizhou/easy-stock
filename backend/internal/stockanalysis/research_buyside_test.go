package stockanalysis

import (
	"strings"
	"testing"
	"time"

	"easy-stock/backend/internal/foundation"
)

func TestDeepWebQuestionNormalizationEnforcesLevelAndCap(t *testing.T) {
	snapshot := ResearchSnapshot{
		Symbol: "688220.SH",
		Sources: []ResearchSource{
			{ID: "f-financial", Kind: "disclosure"},
			{ID: "f-valuation", Kind: "calculation"},
		},
	}
	raw := []ResearchQuestion{
		{Question: "核实调研纪要中的智能SoC出货指引", Why: "验证2027放量节奏", Tool: "web", Query: "翱捷科技 调研纪要 智能SoC 出货"},
		{Question: "核实翱捷创芯增资稀释股比", Why: "影响分部估值归母权益", Tool: "web", Query: "翱捷创芯 增资 少数股东权益"},
		{Question: "第三条联网问题应被截断", Why: "控制联网次数", Tool: "web", Query: "翱捷科技 第三方问题"},
		{Question: "核实最新存货构成公告", Why: "排雷存货跌价", Tool: "announcements", Query: "存货 跌价"},
		{Question: "核实券商最新业绩预期", Why: "校准一致预期", Tool: "reports", Query: "业绩 预测"},
	}

	// Standard level must reject all web questions and keep max 3 questions.
	std := normalizeResearchQuestionsForLevel(raw, snapshot, ResearchLevelStandard)
	for _, q := range std {
		if q.Tool == "web" {
			t.Fatalf("standard level must not accept web tool: %+v", std)
		}
	}
	if len(std) != 2 {
		t.Fatalf("expected 2 non-web questions in standard mode, got %d", len(std))
	}

	// Deep level accepts at most 2 web questions and up to 3 total questions.
	deep := normalizeResearchQuestionsForLevel(raw, snapshot, ResearchLevelDeep)
	webCount := 0
	for _, q := range deep {
		if q.Tool == "web" {
			webCount++
		}
	}
	if webCount != 2 || len(deep) != 3 {
		t.Fatalf("expected 2 web questions and 3 total in deep mode, got web=%d total=%d (%+v)", webCount, len(deep), deep)
	}
}

func TestValidateValuationAndRedFlagsRepairsAndFiltersGracefully(t *testing.T) {
	now := time.Date(2026, 12, 24, 15, 0, 0, 0, foundation.AStockLocation)
	sources := map[string]ResearchSource{
		"f-valuation":         {ID: "f-valuation", Kind: "calculation", Content: `{"ps_ttm":6.52}`},
		"f-financial-signals": {ID: "f-financial-signals", Kind: "calculation", Content: `{"inventory":2613000000}`},
		"f-segments":          {ID: "f-segments", Kind: "disclosure", Content: `{"products":[]}`},
		"m-price":             {ID: "m-price", Kind: "calculation", Content: `{}`},
		"s-abcdef1234":        {ID: "s-abcdef1234", Kind: "news", Content: "联网检索摘要（第三方公开报道，非公司公告原文）：调研纪要显示量产推进", Provider: "web_search:财联社", URL: "https://example.com/1", PublishedAt: now.AddDate(0, 0, -2), ContentStatus: "excerpt"},
	}
	synth := ResearchSynthesis{
		Headline: "盈利拐点确立，宜用PS+分部视角评估",
		Thesis:   ResearchClaim{Text: "高研发投入进入收获期", Kind: "inference", SourceIDs: []string{"f-valuation", "f-financial-signals"}},
		Valuation: &ResearchValuationAssessment{
			Archetype:       "高研发硬科技 / 成长拐点型",
			Method:          "PS-TTM / EV/Sales + 分部估值（SOTP）",
			MethodRationale: "扭亏初期静态PE失真，应结合PS与分部毛利拆解",
			CurrentSummary:  "当前总市值309.5亿，PS-TTM约6.5x",
			Segments: []ValuationSegmentBreakdown{
				{Name: "芯片产品销售", RevenueShare: "86.2%", GrossMargin: "27.8%", ValuationLens: "基带基本盘", SourceIDs: []string{"f-segments"}},
				{Name: "无来源分部", ValuationLens: "应被过滤", SourceIDs: []string{"does-not-exist"}},
			},
			ScenarioBands: []ValuationScenarioBand{
				{Key: "base", Label: "中性基准", Valuation: "参考同业PS中枢区间", Assumptions: "定制业务放量且存货去化", SourceIDs: []string{"f-valuation", "s-abcdef1235"}},
				{Key: "optimistic", Label: "违规保证", Valuation: "保证收益翻倍", Assumptions: "必涨", SourceIDs: []string{"f-valuation"}},
			},
			SourceIDs: []string{"f-valuation", "f-segments"},
		},
		RedFlags: []ResearchRedFlag{
			{Title: "存货同比+70%的跌价风险", Category: "financial", Severity: "high", Detail: "期末存货26.13亿占滚动营收55%", VerificationMetric: "年报存货跌价计提与去化率", SourceIDs: []string{"f-financial-signals"}},
			{Title: "无效来源排雷", Severity: "high", Detail: "应被过滤", SourceIDs: []string{"unknown-id"}},
		},
	}

	repairs := repairResearchSourceIDs(&synth, sources, nil)
	if len(repairs) != 1 || !strings.Contains(repairs[0], "s-abcdef1234") {
		t.Fatalf("expected one-edit repair on valuation scenario source_id, got %v", repairs)
	}
	notes := normalizeValuationAndRedFlags(&synth, sources)
	if synth.Valuation == nil {
		t.Fatal("valid valuation was unexpectedly stripped")
	}
	if len(synth.Valuation.Segments) != 1 || synth.Valuation.Segments[0].Name != "芯片产品销售" {
		t.Fatalf("unexpected cleaned segments: %+v", synth.Valuation.Segments)
	}
	if len(synth.Valuation.ScenarioBands) != 1 || synth.Valuation.ScenarioBands[0].Key != "base" {
		t.Fatalf("expected forbidden optimistic band stripped and base preserved: %+v", synth.Valuation.ScenarioBands)
	}
	if len(synth.RedFlags) != 1 || synth.RedFlags[0].Title != "存货同比+70%的跌价风险" {
		t.Fatalf("unexpected cleaned red flags: %+v", synth.RedFlags)
	}
	if len(notes) == 0 {
		t.Fatalf("expected validation note when invalid red flag was filtered")
	}
	if !researchNewsTraceable(sources["s-abcdef1234"]) {
		t.Fatal("expected traceable web_search news source to pass researchNewsTraceable")
	}
}
