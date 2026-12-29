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
				{Key: "base", Label: "中性基准", HorizonBasis: "6-12个月条件情景", Valuation: "参考6.5-7.5x PS中枢", ImpliedCap: "330-390亿元", ImpliedPrice: "79-93元", Assumptions: "定制业务放量且存货去化", SourceIDs: []string{"f-valuation", "s-abcdef1235"}},
				{Key: "optimistic", Label: "违规保证", ImpliedPrice: "保证收益翻倍", Valuation: "10x PS", Assumptions: "必涨", SourceIDs: []string{"f-valuation"}},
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
	if synth.Valuation.ScenarioBands[0].ImpliedPrice != "79-93元" || synth.Valuation.ScenarioBands[0].ImpliedCap != "330-390亿元" || synth.Valuation.ScenarioBands[0].HorizonBasis != "6-12个月条件情景" {
		t.Fatalf("expected implied valuation fields preserved: %+v", synth.Valuation.ScenarioBands[0])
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

func TestApplyResearchLocalizesHorizonAndDeduplicatesHoldCard(t *testing.T) {
	analysis := Analysis{Symbol: "688220.SH", Name: "翱捷科技"}
	snapshot := ResearchSnapshot{
		ID: "snap-1",
		Anchors: []PriceAnchor{
			{ID: "last_close", Label: "最近日线收盘", Price: 72.10, SourceID: "m-price", AsOf: "2026-12-29"},
			{ID: "range_low", Label: "样本最近至多20日最低", Price: 67.99, SourceID: "m-price", AsOf: "2026-12-29"},
			{ID: "ma120", Label: "120日均价", Price: 92.03, SourceID: "m-price", AsOf: "2026-12-29"},
		},
	}
	report := ResearchReport{
		ResearchSynthesis: ResearchSynthesis{
			Headline:      "扭亏拐点成立",
			Thesis:        ResearchClaim{Text: "研发剪刀差释放", Kind: "inference", SourceIDs: []string{"m-price"}},
			EvidenceLevel: "sufficient",
			Conditions:    []ResearchCondition{{ID: "c1", Text: "跌破67.99元失效", Metric: "close", Operator: "lte", AnchorID: "range_low", Window: "next_5_sessions", SourceIDs: []string{"m-price"}, Status: "pending"}},
			InvalidationIDs: []string{"c1"},
			Decision: ResearchDecision{
				Status:           "conditional",
				Mode:             "non_short",
				Horizon:          "medium",
				NewPosition:      "等待右侧确认再介入",
				ExistingPosition: "继续持有观察，年报核验存货构成",
				Reason:           "左侧修复定位",
				PricePlan: &AnchoredPricePlan{
					EntryAnchor:  "last_close",
					StopAnchor:   "range_low",
					TargetAnchor: "ma120",
					Reason:       "以20日低点为止损、120日均价为中期压力参考",
					SourceIDs:    []string{"m-price"},
				},
			},
		},
		Request: ResearchRequest{Symbol: "688220.SH", Purpose: "holding", Horizon: "medium"},
	}

	ApplyResearch(&analysis, &report, snapshot)

	if analysis.ActionPlan.Horizon != "中期趋势" {
		t.Fatalf("expected localized horizon 中期趋势, got %q", analysis.ActionPlan.Horizon)
	}
	if analysis.ActionPlan.DecisionConfidence != 0 {
		t.Fatalf("expected zero DecisionConfidence on evidence research, got %v", analysis.ActionPlan.DecisionConfidence)
	}
	if analysis.ActionPlan.Hold.Reason == analysis.ActionPlan.Hold.Action {
		t.Fatalf("expected Hold.Reason and Hold.Action not to duplicate verbatim: %q", analysis.ActionPlan.Hold.Reason)
	}
	if !strings.Contains(analysis.ActionPlan.Hold.Reason, "67.99") {
		t.Fatalf("expected Hold.Reason to cite stop anchor price, got %q", analysis.ActionPlan.Hold.Reason)
	}
	if analysis.ActionPlan.TakeProfit.Label != "技术压力参考" || !strings.Contains(analysis.ActionPlan.TakeProfit.Reason, "非基本面估值目标") {
		t.Fatalf("expected TakeProfit to distinguish technical resistance from fundamental valuation target: %+v", analysis.ActionPlan.TakeProfit)
	}
}
