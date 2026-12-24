package review

import (
	"reflect"
	"testing"
)

func TestNormalizeDailySummaryModelResolvesAuthorAliasesAndScenarios(t *testing.T) {
	viewpoints := []DailyAuthorView{
		{
			Author: "张三 (@zhangsan)",
			TomorrowFocus: []DailyStockView{
				{Name: "中际旭创", Symbol: "300308.SZ"},
			},
		},
		{
			Author: "李四（@lisi）",
			TodaySurprises: []DailyStockView{
				{Name: "新易盛", Symbol: "300502.SZ"},
			},
		},
		{Author: "老王 (@wang_a)"},
		{Author: "老王 (@wang_b)"},
	}
	model := &dailySummaryModel{
		Consensus: []DailyConsensus{
			{
				Topic:      "算力修复",
				Conclusion: "两位作者均认为光模块承接偏强",
				// Alias + handle + duplicate of same canonical author
				Authors: []string{"张三", "@zhangsan", "李四"},
			},
			{
				Topic:      "歧义别名不误归属",
				Conclusion: "老王同时对应两个作者，不能误匹配",
				Authors:    []string{"老王", "张三"},
			},
		},
		Disagreements: []DailyDisagreement{
			{
				Topic: "节奏判断",
				Positions: []DailyDisagreementPosition{
					{Author: "zhangsan", Stance: "偏多", View: "看延续"},
					{Author: "@wang_b", Stance: "谨慎", View: "看兑现"},
				},
			},
		},
		Directions: []DailyDirectionView{
			{
				Name:              "光模块",
				Summary:           "主线聚焦",
				SupportingAuthors: []string{"张三", "lisi"},
				Stocks:            []string{"中际旭创"},
			},
		},
		Scenarios: []DailyScenario{
			{Key: "bear", Summary: "走弱应对"},
			{Key: "bull", Summary: "走强应对"},
			{Key: "neutral", Summary: "震荡应对"},
		},
	}

	normalizeDailySummaryModel(model, viewpoints)

	if len(model.Consensus) != 1 {
		t.Fatalf("expected 1 valid consensus (ambiguous alias excluded), got %+v", model.Consensus)
	}
	wantConsensusAuthors := []string{"张三 (@zhangsan)", "李四（@lisi）"}
	if !reflect.DeepEqual(model.Consensus[0].Authors, wantConsensusAuthors) || model.Consensus[0].SupportCount != 2 {
		t.Fatalf("expected canonical deduplicated authors %v, got %+v", wantConsensusAuthors, model.Consensus[0])
	}
	if len(model.Disagreements) != 1 || len(model.Disagreements[0].Positions) != 2 {
		t.Fatalf("expected disagreement preserved via aliases, got %+v", model.Disagreements)
	}
	if model.Disagreements[0].Positions[0].Author != "张三 (@zhangsan)" || model.Disagreements[0].Positions[1].Author != "老王 (@wang_b)" {
		t.Fatalf("expected canonical position authors, got %+v", model.Disagreements[0].Positions)
	}
	if len(model.Directions) != 1 || !reflect.DeepEqual(model.Directions[0].SupportingAuthors, wantConsensusAuthors) {
		t.Fatalf("expected direction supporting authors resolved, got %+v", model.Directions)
	}
	if len(model.Scenarios) != 3 || model.Scenarios[0].Key != "base" || model.Scenarios[1].Key != "strong" || model.Scenarios[2].Key != "weak" {
		t.Fatalf("expected scenario aliases normalized and ordered, got %+v", model.Scenarios)
	}
}
