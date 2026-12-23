package portfolioinspection

import (
	"fmt"
	"strings"

	"easy-stock/backend/internal/stockanalysis"
)

func containsAnyPortfolioPattern(text string, patterns ...string) bool {
	lower := strings.ToLower(strings.TrimSpace(text))
	if lower == "" {
		return false
	}
	for _, pattern := range patterns {
		if strings.Contains(lower, strings.ToLower(pattern)) {
			return true
		}
	}
	return false
}

// isMaterialGapLine ensures genuine run-specific evidence or staleness gaps
// never get reclassified as boilerplate disclosures even if they also mention
// a methodology caveat in the same sentence.
func isMaterialGapLine(text string) bool {
	return containsAnyPortfolioPattern(text,
		"超过24小时",
		"未确认实时",
		"原研究周期",
		"溢价风险未核验",
		"财报冲突",
		"口径冲突",
		"估值缺失",
		"缺少估值",
		"估值不可用",
		"无公告正文",
		"缺公告正文",
		"缺少公告正文",
		"未获取公告正文",
		"研究失败",
		"研究未完成",
		"缺少有效",
		"样本不足",
		"相关性未知",
		"配对相关性未知",
		"成本未填写",
		"未填写成本",
		"压缩摘要",
		"来源引用",
		"停牌",
		"退市",
	)
}

// isStandardPortfolioDisclosure identifies always-true methodology and scope
// disclaimers so they can be shown collapsed instead of crowding real gaps.
func isStandardPortfolioDisclosure(text string) bool {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" || isMaterialGapLine(trimmed) {
		return false
	}
	if stockanalysis.IsStandardResearchDisclosure(trimmed) {
		return true
	}
	if containsAnyPortfolioPattern(trimmed,
		"双源转录不构成独立",
		"同源转录不构成独立",
		"历史相关性不保证未来",
		"历史相关性不预测未来",
		"历史相关性不代表未来",
		"历史窗口描述，不是未来最大损失预测",
		"历史回撤非未来预测",
		"历史回撤不预测未来",
		"历史收盘最大回撤不预测未来",
		"不表示胜率或收益预测",
		"不表示胜率或预期收益",
		"评分非胜率或收益预测",
		"不代表未来收益",
		"刷新报价不代表研究条件已成立",
		"语义或成交量条件未核验",
		"新报价不是更新后的研究",
		"24家目录取样",
		"同业目录取样",
		"行业样本仅24",
		"同业样本仅24",
		"不含未知仓位、跳空和滑点",
		"不包含跳空、滑点",
		"产品集中度不等于底层证券集中度",
		"无资金流/次日竞价",
		"无次日竞价",
		"无逐笔资金",
	) {
		return true
	}
	if containsAnyPortfolioPattern(trimmed, "新闻为摘要", "新闻仅提供摘要", "仅基于新闻摘要") &&
		containsAnyPortfolioPattern(trimmed, "非全文", "不含全文", "无全文") {
		return true
	}
	if containsAnyPortfolioPattern(trimmed, "无资金流", "缺资金流", "无分时") &&
		containsAnyPortfolioPattern(trimmed, "竞价", "分时", "逐笔") {
		return true
	}
	return false
}

func partitionReportDisclosures(report *AIReport) {
	if report == nil {
		return
	}
	disclosures := append([]string(nil), report.StandardDisclosures...)
	seen := map[string]bool{}
	for _, item := range disclosures {
		if trimmed := strings.TrimSpace(item); trimmed != "" {
			seen[trimmed] = true
		}
	}
	addDisclosure := func(item string) int {
		trimmed := strings.TrimSpace(item)
		if trimmed == "" {
			return -1
		}
		if !seen[trimmed] {
			seen[trimmed] = true
			disclosures = append(disclosures, trimmed)
			return len(disclosures) - 1
		}
		for i, existing := range disclosures {
			if strings.TrimSpace(existing) == trimmed {
				return i
			}
		}
		return -1
	}

	partitionList := func(field string, items []string) []string {
		if len(items) == 0 {
			return items
		}
		material := make([]string, 0, len(items))
		remappedDetails := map[string]ExplanationDetail{}
		for i, item := range items {
			oldPath := fmt.Sprintf("%s[%d]", field, i)
			detail, hasDetail := report.ExplanationDetails[oldPath]
			if hasDetail {
				delete(report.ExplanationDetails, oldPath)
			}
			trimmed := strings.TrimSpace(item)
			if trimmed == "" {
				continue
			}
			if isStandardPortfolioDisclosure(trimmed) {
				idx := addDisclosure(trimmed)
				if hasDetail && idx >= 0 {
					remappedDetails[fmt.Sprintf("standard_disclosures[%d]", idx)] = detail
				}
				continue
			}
			newIdx := len(material)
			material = append(material, trimmed)
			if hasDetail {
				remappedDetails[fmt.Sprintf("%s[%d]", field, newIdx)] = detail
			}
		}
		if len(remappedDetails) > 0 {
			if report.ExplanationDetails == nil {
				report.ExplanationDetails = map[string]ExplanationDetail{}
			}
			for path, detail := range remappedDetails {
				report.ExplanationDetails[path] = detail
			}
		}
		return material
	}

	report.DataLimitations = partitionList("data_limitations", report.DataLimitations)
	for i := range report.Dimensions {
		field := "dimensions." + report.Dimensions[i].Key + ".limitations"
		report.Dimensions[i].Limitations = partitionList(field, report.Dimensions[i].Limitations)
	}
	report.StandardDisclosures = uniqueScoringStrings(disclosures)
}
