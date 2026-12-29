package stockanalysis

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"easy-stock/backend/internal/agent"
)

func TestDeepCorePackRetainsAllMandatoryBuySideCardsAndAnnouncements(t *testing.T) {
	_, snapshot := researchFixture(t)
	// Build a realistic ~28KB dual-source f-financial payload with zero cross-check conflicts.
	period := func(date string, rev float64) map[string]any {
		return map[string]any{
			"report_date": date, "revenue": rev, "net_profit": rev * 0.08,
			"deducted_net_profit": rev * 0.03, "gross_margin": 30.8,
			"operating_cash_flow": -2.37e8, "inventory": 26.13e8, "contract_liabilities": 8.87e8,
			"research_expense": rev * 0.24, "cash_and_equivalents": 27.43e8, "total_debt": 4.53e8,
			"extra_notes": strings.Repeat("披露明细科目说明字段 ", 40),
		}
	}
	history := []any{
		period("2026-09-30", 38.14e8), period("2026-06-30", 24.51e8), period("2026-03-31", 11.20e8),
		period("2025-12-31", 38.20e8), period("2025-09-30", 28.80e8), period("2025-06-30", 18.10e8),
		period("2024-12-31", 33.90e8), period("2024-09-30", 25.10e8),
	}
	checks := []any{
		map[string]any{"report_date": "2026-09-30", "status": "matched", "tolerance": "±2%"},
		map[string]any{"report_date": "2025-09-30", "status": "matched", "tolerance": "±2%"},
	}
	finJSON, _ := json.Marshal(map[string]any{
		"data": period("2026-09-30", 38.14e8), "history": history,
		"supplemental_history": history, "cross_checks": checks,
	})
	foundFinancial := false
	for i := range snapshot.Sources {
		if snapshot.Sources[i].ID == "f-financial" {
			snapshot.Sources[i].Content = string(finJSON)
			foundFinancial = true
		}
	}
	if !foundFinancial {
		snapshot.Sources = append(snapshot.Sources, ResearchSource{ID: "f-financial", Kind: "disclosure", Title: "财务披露快照", Content: string(finJSON)})
	}
	// Add v2.0 buy-side cards + a massive 450KB m-sector payload.
	snapshot.Sources = append(snapshot.Sources,
		ResearchSource{ID: "f-valuation", Kind: "calculation", Title: "估值快照", Content: `{"ps_ttm":6.04,"ev_sales_ttm":5.56,"pb":4.78,"net_cash":22.9e8}`},
		ResearchSource{ID: "f-financial-signals", Kind: "calculation", Title: "单季拐点信号", Content: `{"signals":["2026Q3单季扣非转正1.44亿元"]}`},
		ResearchSource{ID: "f-segments", Kind: "disclosure", Title: "分部构成", Content: `{"products":[{"name":"芯片定制","revenue_ratio":13.1,"gross_margin":37.0}]}`},
	)
	peers := make([]any, 0, 24)
	for i := 0; i < 24; i++ {
		peers = append(peers, map[string]any{
			"symbol": fmt.Sprintf("688%03d.SH", i), "name": fmt.Sprintf("半导体同行%d", i),
			"date_aligned": true, "end_date": "2026-12-29", "daily_bars": strings.Repeat("日线行情数据", 800),
		})
	}
	sectorJSON, _ := json.Marshal(map[string]any{
		"as_of": "2026-12-29", "peer_group": "半导体", "selection_scope": "industry_directory",
		"available_peer_count": 24, "peers": peers,
		"stock_max_drawdown_before_last_5_sessions_percent": -48.18,
		"prior_drawdown_sample_size":                        24,
		"windows": map[string]any{
			"1d": map[string]any{"base_date": "2026-12-28", "start_date": "2026-12-29", "end_date": "2026-12-29", "sample_size": 24, "rising_count": 18, "equal_weight_mean_return_percent": 0.77, "stock_return_percent": 5.1, "stock_excess_percentage_points": 4.33},
		},
	})
	snapshot.Sources = append(snapshot.Sources, ResearchSource{ID: "m-sector", Kind: "calculation", Title: "同业对照", Content: string(sectorJSON)})

	// Add routine governance noise + high-value announcements + web supplement.
	for i := 0; i < 6; i++ {
		snapshot.Sources = append(snapshot.Sources, NewResearchSource("announcement", fmt.Sprintf("公司董事会议事规则(草案)%d", i), strings.Repeat("治理条款正文。", 80), "eastmoney", fmt.Sprintf("https://example.com/gov/%d", i), snapshot.CutoffAt.Add(-time.Hour), snapshot.CapturedAt))
	}
	capitalNotice := NewResearchSource("announcement", "关于控股子公司增资扩股引入战略投资者的公告", "控股子公司拟引入长鑫芯越9亿元现金增资，投后估值45亿元，持股比例20%。", "eastmoney", "https://example.com/cap", snapshot.CutoffAt.Add(-2*time.Hour), snapshot.CapturedAt)
	webSource := NewResearchSource("news", "长鑫增资翱捷创芯详情报道", "公开报道披露增资估值与订单协同方向。", "web:search", "https://example.com/web", snapshot.CutoffAt.Add(-time.Hour), snapshot.CapturedAt)
	snapshot.Sources = append(snapshot.Sources, capitalNotice, webSource)

	pack := buildResearchCoreEvidencePack(snapshot, ResearchRequest{AnalysisLevel: ResearchLevelDeep}, ResearchOutline{})
	cardByID := map[string]researchEvidenceCard{}
	for _, card := range pack.Evidence {
		cardByID[card.ID] = card
	}
	for _, mustID := range []string{"m-quote", "m-price", "m-sector", "f-valuation", "f-financial-signals", "f-financial", "f-segments", "f-business", capitalNotice.ID, webSource.ID} {
		if _, ok := cardByID[mustID]; !ok {
			t.Fatalf("deep core pack starved essential source %q (selected=%d, bytes=%d)", mustID, len(pack.Evidence), pack.Stats.SelectedContentBytes)
		}
	}
	if !strings.Contains(cardByID["m-sector"].Text, `"rising_count":18`) {
		t.Fatalf("m-sector lost 1d peer aggregate in deep core pack: %s", cardByID["m-sector"].Text)
	}
	if strings.Contains(cardByID["f-financial"].Text, "supplemental_history") {
		t.Fatalf("deep f-financial retained redundant matched supplemental_history")
	}
}

func TestAppendResearchSourcesDeduplicatesAndUpgradesTitleOnlyAnnouncements(t *testing.T) {
	_, snapshot := researchFixture(t)
	pub := snapshot.CutoffAt.Add(-3 * time.Hour)
	titleOnly := NewResearchSource("announcement", "关于首次回购公司股份的公告", "关于首次回购公司股份的公告", "eastmoney", "https://data.eastmoney.com/notices/detail/688220/AN001.html", pub, snapshot.CapturedAt)
	bodyCopy := NewResearchSource("announcement", "关于首次回购公司股份的公告", "公司首次回购100万股，成交总金额6800万元，回购价格区间65至70元。", "eastmoney", "https://data.eastmoney.com/notices/detail/688220/AN001.html", pub, snapshot.CapturedAt)
	dupTitleOnly := NewResearchSource("announcement", "关于首次回购公司股份的公告", "关于首次回购公司股份的公告", "sina:announcement", "", pub.Add(2*time.Hour), snapshot.CapturedAt)

	if added := AppendResearchSources(&snapshot, []ResearchSource{titleOnly}); added != 1 {
		t.Fatalf("expected 1 added title_only, got %d", added)
	}
	// Body arrives later: must upgrade title_only in place rather than keeping both.
	if added := AppendResearchSources(&snapshot, []ResearchSource{bodyCopy}); added != 1 {
		t.Fatalf("expected upgrade to count as 1 added, got %d", added)
	}
	// Subsequent title_only copy with different URL/provider must be ignored.
	if added := AppendResearchSources(&snapshot, []ResearchSource{dupTitleOnly}); added != 0 {
		t.Fatalf("expected redundant title_only to be skipped, got %d", added)
	}
	count := 0
	for _, s := range snapshot.Sources {
		if s.Kind == "announcement" && strings.Contains(s.Title, "首次回购") {
			count++
			if !ResearchSourceHasBody(s) {
				t.Fatalf("expected hydrated body announcement, got title_only: %+v", s)
			}
		}
	}
	if count != 1 {
		t.Fatalf("expected exactly 1 deduplicated announcement, got %d", count)
	}
}

func TestDeepResearchReportsCorePackCompressionStats(t *testing.T) {
	analysis, snapshot := researchFixture(t)
	capitalNotice := NewResearchSource("announcement", "关于控股子公司增资扩股引入战略投资者的公告", "控股子公司拟引入长鑫芯越9亿元现金增资，投后估值45亿元。", "eastmoney", "https://example.com/cap", snapshot.CutoffAt.Add(-time.Hour), snapshot.CapturedAt)
	AppendResearchSources(&snapshot, []ResearchSource{capitalNotice})

	outlineResp := `{"questions":[],"hypotheses":[],"missing_facts":[]}`
	coreResp := `{"headline":"主营稳健增长，核心增资公告已核实","thesis":{"text":"主营稳健，增资估值明确。","kind":"inference","source_ids":["m-price","f-business"]},"support":[{"text":"主营业务清晰","kind":"fact","source_ids":["f-business"]}],"counter":[],"alternatives":[],"main_conflict":"估值消化节奏","evidence_level":"sufficient","limitations":[],"baseline_relation":"agree","baseline_reason":"与量化趋势一致","trading_logic":{"business":{"text":"芯片设计","kind":"fact","source_ids":["f-business"]},"mainlines":[],"secondary":[],"catalysts":[],"gaps":[]}}`
	tradeResp := `{"conditions":[{"id":"c1","text":"跌破20日均价观察失效","metric":"close","operator":"lte","anchor_id":"ma20","window":"next_5_sessions","source_ids":["m-price"],"status":"pending"}],"invalidation_ids":["c1"],"scenarios":[{"key":"base","name":"基准","description":"震荡","condition_ids":["c1"],"response":"跟踪"}],"decision":{"status":"observe","mode":"non_short","horizon":"medium","new_position":"等待确认","existing_position":"按条件跟踪","reason":"观察验证","price_plan":null}}`
	prompter := &scriptedResearchPrompter{responses: []string{outlineResp, coreResp, tradeResp}}

	err := RunResearch(context.Background(), prompter, &snapshot, &analysis, ResearchRequest{
		Symbol: snapshot.Symbol, Purpose: "holding", Horizon: "medium", AnalysisLevel: ResearchLevelDeep,
	}, "test-model", nil, nil)
	if err != nil {
		t.Fatalf("RunResearch failed: %v", err)
	}
	if analysis.ResearchReport == nil || analysis.ResearchReport.Compression.Version == "" {
		t.Fatalf("missing research report compression stats")
	}
	if analysis.ResearchReport.EvidenceLevel != "sufficient" {
		t.Fatalf("expected sufficient research report, got %+v", analysis.ResearchReport)
	}
	if analysis.ResearchReport.Compression.SelectedSourceCount < 4 {
		t.Fatalf("expected core pack compression stats (>=4 cards), got %+v", analysis.ResearchReport.Compression)
	}
}

type scriptedResearchPrompter struct {
	responses []string
	idx       int
}

func (p *scriptedResearchPrompter) Prompt(_ context.Context, _ string) (agent.PromptResult, error) {
	if p.idx >= len(p.responses) {
		return agent.PromptResult{}, fmt.Errorf("unexpected extra prompt call #%d", p.idx+1)
	}
	resp := p.responses[p.idx]
	p.idx++
	return agent.PromptResult{Content: resp}, nil
}
