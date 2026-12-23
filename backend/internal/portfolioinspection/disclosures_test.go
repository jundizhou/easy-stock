package portfolioinspection

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestValidateScoringCandidatePartitionsStandardDisclosuresAndRemapsDetails(t *testing.T) {
	req, results, metrics, base, at := etfScoringFixture(0.2, 50)
	results[0].QuoteStatus = "refreshed"
	catalog := buildScoringCatalog(req, results, metrics, at)
	report := fixtureContractReport(base, catalog)

	// Pick a valid catalog evidence ID so ExplanationDetails passes strict validation.
	validEvID := catalog.Evidence[0].ID
	report.DataLimitations = []string{
		"双源转录不构成独立证据",
		"无资金流/次日竞价数据",
		"缺少某核心供应商订单明细，影响中期弹性判断",
		"历史相关性不保证未来联动",
	}
	report.Dimensions[0].Limitations = []string{
		"新闻为摘要非全文",
		"单票成本价缺失，无法评估浮盈缓冲",
	}
	report.ExplanationDetails = map[string]ExplanationDetail{
		"data_limitations[0]":                     {EvidenceRefs: []EvidenceRef{{EvidenceID: validEvID}}},
		"data_limitations[2]":                     {EvidenceRefs: []EvidenceRef{{EvidenceID: validEvID}}},
		"dimensions.holding_logic.limitations[1]": {EvidenceRefs: []EvidenceRef{{EvidenceID: validEvID}}},
	}

	raw, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	validated, issues := validateScoringOutput(string(raw), req, results, metrics, at)
	if len(issues) > 0 {
		t.Fatalf("unexpected validation issues: %v", issues)
	}

	wantLimitations := []string{
		"缺少某核心供应商订单明细，影响中期弹性判断",
		"510300.SH行情未确认实时，见原研究及行情时点",
	}
	if !reflect.DeepEqual(validated.DataLimitations, wantLimitations) {
		t.Fatalf("expected only material data limitations %v, got %v", wantLimitations, validated.DataLimitations)
	}
	wantDimLimitations := []string{"单票成本价缺失，无法评估浮盈缓冲"}
	if !reflect.DeepEqual(validated.Dimensions[0].Limitations, wantDimLimitations) {
		t.Fatalf("expected only material dimension limitations %v, got %v", wantDimLimitations, validated.Dimensions[0].Limitations)
	}
	if len(validated.StandardDisclosures) != 4 {
		t.Fatalf("expected 4 standard disclosures separated, got %v", validated.StandardDisclosures)
	}
	if _, ok := validated.ExplanationDetails["data_limitations[0]"]; !ok {
		t.Fatalf("expected material data_limitations[2] detail to remap to data_limitations[0], got %+v", validated.ExplanationDetails)
	}
	if _, ok := validated.ExplanationDetails["data_limitations[2]"]; ok {
		t.Fatalf("stale index data_limitations[2] should have been removed: %+v", validated.ExplanationDetails)
	}
	if _, ok := validated.ExplanationDetails["dimensions.holding_logic.limitations[0]"]; !ok {
		t.Fatalf("expected dimension limitation detail to remap to index 0, got %+v", validated.ExplanationDetails)
	}
	if _, ok := validated.ExplanationDetails["standard_disclosures[0]"]; !ok {
		t.Fatalf("expected displaced disclosure detail to remap to standard_disclosures[0], got %+v", validated.ExplanationDetails)
	}
}

func TestIsStandardPortfolioDisclosureKeepsMaterialGaps(t *testing.T) {
	material := []string{
		"601816.SH报告完成较近，但证据时点已超过24小时",
		"601816.SH行情未确认实时，见原研究及行情时点",
		"601816.SH原研究周期short，本次组合周期swing；未重新研究该周期",
		"510300.SH：溢价风险未核验；缺失不是零溢价",
		"部分标的缺少公告正文且新闻为摘要非全文",
		"600519.SH估值缺失，难以判断安全边际",
		"facts中仅三组配对相关性有值，其余配对相关性未知",
	}
	for _, line := range material {
		if isStandardPortfolioDisclosure(line) {
			t.Fatalf("material gap must NOT be classified as standard disclosure: %q", line)
		}
	}

	standard := []string{
		"有限检索结果；未检索到不能推断不存在风险",
		"价格和事件同时出现不证明因果",
		"可能转录同一披露，不构成独立经营证据",
		"历史窗口描述，不是未来最大损失预测",
		"语义或成交量条件未核验，刷新报价不代表研究条件已成立",
		"行业样本仅24家目录取样",
	}
	for _, line := range standard {
		if !isStandardPortfolioDisclosure(line) {
			t.Fatalf("expected standard disclosure classification for %q", line)
		}
	}
}
