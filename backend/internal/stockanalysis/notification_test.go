package stockanalysis

import (
	"strings"
	"testing"
)

func TestNotificationMarkdownFullAndPartialResults(t *testing.T) {
	body := strings.Repeat("完整研究结论", 1000)
	job := ResearchJob{ID: "task", Status: "succeeded", Error: "private-error", Message: "private-error", Request: ResearchRequest{Symbol: "600519.SH"}, Analysis: &Analysis{Name: "测试股票", ResearchReport: &ResearchReport{
		ResearchSynthesis: ResearchSynthesis{Headline: "研究标题", Thesis: ResearchClaim{Text: body, Quote: "private-quote", SourceIDs: []string{"private-source"}}, Conditions: []ResearchCondition{{ID: "c1", Text: "失效触发条件"}}, InvalidationIDs: []string{"c1"}, Scenarios: []ResearchScenario{{Name: "情景测试", ConditionIDs: []string{"c1"}, Response: "应对测试"}}, Decision: ResearchDecision{NewPosition: "新仓测试", ExistingPosition: "已有仓位测试"}, Limitations: []string{"限制测试"}}, Sources: []ResearchSource{{Content: "private-content", URL: "private-url"}}, Attempts: []ResearchAttempt{{Error: "private-attempt"}},
	}}}
	for _, status := range []string{"succeeded", "partial", "failed"} {
		job.Status = status
		got := NotificationMarkdown(job)
		for _, want := range []string{body, "task", "600519.SH", "研究标题", "失效条件", "失效触发条件", "情景测试", "应对测试", "新仓测试", "已有仓位测试", "限制测试"} {
			if !strings.Contains(got, want) {
				t.Fatalf("%s missing %q", status, want[:min(20, len(want))])
			}
		}
		if strings.Contains(got, "private-") {
			t.Fatal("private data leaked")
		}
		if status != "succeeded" && !strings.Contains(got, "未完成") {
			t.Fatal("partial report marked complete")
		}
	}
	job.Analysis = nil
	if got := NotificationMarkdown(job); !strings.Contains(got, "尚未生成") || strings.Contains(got, "private-") {
		t.Fatal("invalid empty failure notification")
	}
	job.Analysis = &Analysis{Conclusion: Conclusion{Summary: "阶段结果"}}
	if !strings.Contains(NotificationMarkdown(job), "阶段结果") {
		t.Fatal("lost available fallback results")
	}
}

func TestNotificationMarkdownLocalizesEnumsDeduplicatesAndIncludesBuySideSections(t *testing.T) {
	stopPrice := 64.09
	volRatio := 1.2
	job := ResearchJob{
		ID:     "job-688220",
		Status: "succeeded",
		Request: ResearchRequest{
			Symbol:        "688220.SH",
			Purpose:       "existing_position",
			Horizon:       "medium",
			AnalysisLevel: ResearchLevelDeep,
		},
		Analysis: &Analysis{
			Name: "翱捷科技",
			Risks: []string{
				"盈利质量偏弱：非经常项占比高",
				"收盘价不高于64.09元",
				"新增独立尾部风险项",
			},
			ResearchReport: &ResearchReport{
				Anchors: []PriceAnchor{
					{ID: "last_close", Label: "最近日线收盘", Price: 68.60},
					{ID: "low60", Label: "样本最近60日最低", Price: 64.09},
					{ID: "ma20", Label: "20日均价", Price: 76.37},
				},
				ResearchSynthesis: ResearchSynthesis{
					Headline:      "扭亏拐点成立但成色分化",
					Thesis:        ResearchClaim{Text: "单季扣非转正，研发费率进入下行剪刀差。"},
					Support:       []ResearchClaim{{Text: "单季扣非转正 1.44 亿元"}},
					Counter:       []ResearchClaim{{Text: "盈利质量偏弱：非经常项占比高"}},
					MainConflict:  "拐点成色与存货去化之争",
					EvidenceLevel: "limited",
					EvidenceReasons: []string{
						"存货26.13亿元明细与跌价准备未披露",
					},
					Limitations: []string{
						"存货26.13亿元明细与跌价准备未披露",
						"境外上市进展暂无来源",
					},
					Valuation: &ResearchValuationAssessment{
						Archetype:       "高研发成长",
						Method:          "PS-TTM / EV/Sales + 分部估值",
						MethodRationale: "拐点初期静态 PE 失真",
						CurrentSummary:  "PS-TTM 6.0x / EV/Sales 5.6x",
						Segments: []ValuationSegmentBreakdown{
							{Name: "芯片定制", RevenueShare: "占比20%", GrossMargin: "毛利率37%", ValuationLens: "6x PS"},
						},
						ScenarioBands: []ValuationScenarioBand{
							{Key: "base", Label: "基准", HorizonBasis: "6-12个月条件情景", Valuation: "6.5-7.5x PS", ImpliedCap: "330-390亿", ImpliedPrice: "79-93元", Assumptions: "扣非逐季为正"},
						},
					},
					RedFlags: []ResearchRedFlag{
						{Title: "存货高增", Severity: "high", Detail: "存货26.1亿元同比+70%", VerificationMetric: "年报跌价准备占比"},
						{Title: "估值溢价", Severity: "watch", Detail: "PB高于同业中位数", VerificationMetric: "PS消化节奏"},
					},
					TradingLogic: &ResearchTradingLogic{
						Business: &ResearchClaim{Text: "平台型芯片企业"},
						Mainlines: []ResearchLogicItem{
							{Name: "扭亏拐点", Explanation: ResearchClaim{Text: "研发费率下行"}, MarketStatus: "fundamental_only", EvidenceLevel: "sufficient"},
						},
					},
					Conditions: []ResearchCondition{
						{ID: "c1", Text: "Q4单季扣非再度转负", Metric: "disclosure", Operator: "confirmed", Window: "next_disclosure", Status: "pending"},
						{ID: "c2", Text: "收盘价不高于64.09元", Metric: "close", Operator: "lte", Threshold: &stopPrice, Window: "next_5_sessions", Status: "pending"},
						{ID: "c3", Text: "量比回升企稳", Metric: "volume_ratio", Operator: "gte", Threshold: &volRatio, Window: "next_5_sessions", Status: "pending"},
					},
					InvalidationIDs: []string{"c1", "c2"},
					Scenarios: []ResearchScenario{
						{Name: "失效情景", Description: "拐点证伪", ConditionIDs: []string{"c1", "c2"}, Response: "按price_plan失效参考执行纪律"},
					},
					Decision: ResearchDecision{
						Status:           "conditional",
						NewPosition:      "等待验证后按price_plan锚点评估",
						ExistingPosition: "若c1或c2任一触发则按price_plan失效参考处理",
						Reason:           "条件化持有",
						PricePlan: &AnchoredPricePlan{
							EntryAnchor:  "last_close",
							StopAnchor:   "low60",
							TargetAnchor: "ma20",
							Reason:       "以60日低点为结构失效位",
						},
					},
					BaselineRelation: "disagree",
					BaselineReason:   "基本面拐点与短期价格弱势周期不同",
				},
			},
		},
	}

	got := NotificationMarkdown(job)

	// Must contain localized Chinese labels, valuation, red flags, and residual unique risk.
	for _, want := range []string{
		"翱捷科技（688220.SH）",
		"AI深度研究",
		"已有持仓·中期",
		"证据有限",
		"条件化执行",
		"与基线存在分歧",
		"基本面主线",
		"逻辑较充分",
		"待观察",
		"后续公告披露",
		"未来5个交易日",
		"收盘价 ≤ 64.09 元",
		"5/20日量比 ≥ 1.2",
		"估值框架",
		"6-12个月条件情景",
		"条件参考价 79-93元",
		"隐含市值 330-390亿",
		"买方排雷清单",
		"【高风险】存货高增",
		"【持续关注】估值溢价",
		"若失效条件1或失效条件2任一触发则按价格计划失效参考处理",
		"按价格计划失效参考执行纪律",
		"新增独立尾部风险项",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("expected %q in notification markdown, got:\n%s", want, got)
		}
	}

	// Must NOT leak raw English enum codes or internal JSON schema names.
	for _, forbidden := range []string{
		"limited",
		"fundamental_only",
		"sufficient",
		"pending",
		"next_disclosure",
		"next_5_sessions",
		"close lte",
		"volume_ratio gte",
		"conditional",
		"disagree",
		"price_plan",
		"若c1或c2",
		"【watch】",
	} {
		if strings.Contains(got, forbidden) {
			t.Fatalf("raw english token %q leaked into notification markdown:\n%s", forbidden, got)
		}
	}

	// Shared limitation between EvidenceReasons and Limitations must appear only once.
	if count := strings.Count(got, "存货26.13亿元明细与跌价准备未披露"); count != 1 {
		t.Fatalf("expected deduplicated limitation once, got %d times", count)
	}
	// Counter item duplicated in Risks must appear only once.
	if count := strings.Count(got, "盈利质量偏弱：非经常项占比高"); count != 1 {
		t.Fatalf("expected deduplicated counter/risk once, got %d times", count)
	}
}
