package review

import (
	"fmt"
	"strings"
	"time"
)

// DailySummaryMarkdown exports a structured, Chinese-only Markdown digest
// tailored for DingTalk and Feishu bots, excluding article bodies, raw
// evidence/source details, and generation errors.
func DailySummaryMarkdown(job DailySummaryJob, r *DailySummary) string {
	var b strings.Builder
	stamp := func(t time.Time) string {
		if t.IsZero() {
			return ""
		}
		return t.In(shanghaiLocation()).Format("2006-01-02 15:04")
	}

	status := "完成"
	if job.Status != "succeeded" {
		status = "未完成（以下为已生成结果）"
	}

	if r == nil {
		var meta []string
		if d := strings.TrimSpace(job.ScheduledTargetDate); d != "" {
			meta = append(meta, fmt.Sprintf("**目标交易日**：%s", d))
		}
		meta = append(meta, fmt.Sprintf("**复盘状态**：%s", status))
		fmt.Fprintf(&b, "> %s\n\n", strings.Join(meta, " ｜ "))
		b.WriteString("复盘报告尚未生成，请在应用内检查文章同步与模型配置后重试。\n")
		return b.String()
	}

	// 1. Top summary callout card
	var header []string
	if summary := strings.TrimSpace(r.ExecutiveSummary); summary != "" {
		header = append(header, fmt.Sprintf("> **📌 综合结论**：%s  ", summary))
		header = append(header, ">")
	}
	var row1 []string
	if d := strings.TrimSpace(job.ScheduledTargetDate); d != "" {
		row1 = append(row1, fmt.Sprintf("**目标交易日**：%s", d))
	}
	if td := strings.TrimSpace(r.TradeDate); td != "" && td != strings.TrimSpace(job.ScheduledTargetDate) {
		row1 = append(row1, fmt.Sprintf("**复盘日期**：%s", td))
	}
	if regime := strings.TrimSpace(r.MarketRegime); regime != "" {
		row1 = append(row1, fmt.Sprintf("**市场状态**：%s", regime))
	}
	if job.Status != "succeeded" {
		row1 = append(row1, fmt.Sprintf("**状态**：%s", status))
	}
	if len(row1) > 0 {
		header = append(header, "> "+strings.Join(row1, " ｜ ")+"  ")
	}
	var row2 []string
	if r.AuthorCount > 0 || r.ArticleCount > 0 {
		row2 = append(row2, fmt.Sprintf("**样本**：%d 位作者 / %d 篇文章", r.AuthorCount, r.ArticleCount))
	}
	if ws, we := stamp(r.WindowStart), stamp(r.WindowEnd); ws != "" && we != "" {
		row2 = append(row2, fmt.Sprintf("**窗口**：%s ~ %s", ws, we))
	}
	if gen := stamp(r.GeneratedAt); gen != "" {
		row2 = append(row2, fmt.Sprintf("**生成**：%s", gen))
	}
	if len(row2) > 0 {
		line := "> " + strings.Join(row2, " ｜ ")
		if len(r.Authors) > 0 {
			line += "  "
		}
		header = append(header, line)
	}
	if len(r.Authors) > 0 {
		header = append(header, fmt.Sprintf("> **覆盖作者**：%s", strings.Join(r.Authors, "、")))
	}
	b.WriteString(strings.Join(header, "\n"))
	b.WriteString("\n\n")

	// 2. Comprehensive judgment & 4-layer framework
	hasFramework := strings.TrimSpace(r.MarketAnalysis) != "" ||
		strings.TrimSpace(r.MarketFramework.Cycle) != "" ||
		strings.TrimSpace(r.MarketFramework.CapitalPricing) != "" ||
		strings.TrimSpace(r.MarketFramework.DirectionCompetition) != "" ||
		strings.TrimSpace(r.MarketFramework.TradingMethod) != ""
	if hasFramework {
		b.WriteString("#### 🎯 综合判断与市场四层框架\n\n")
		if s := strings.TrimSpace(r.MarketAnalysis); s != "" {
			b.WriteString(s + "\n\n")
		}
		writeReviewField(&b, "情绪周期", r.MarketFramework.Cycle)
		writeReviewField(&b, "资金定价", r.MarketFramework.CapitalPricing)
		writeReviewField(&b, "方向竞争", r.MarketFramework.DirectionCompetition)
		writeReviewField(&b, "交易方法", r.MarketFramework.TradingMethod)
		b.WriteString("\n")
	}

	// 3. US market & external context
	hasUS := strings.TrimSpace(r.USMarketSummary) != "" || len(r.USMarket.Indexes) > 0 || len(r.USMarket.LeadingSectors) > 0 || len(r.USMarket.LaggingSectors) > 0
	if hasUS {
		b.WriteString("---\n\n#### 🌍 美股与外部市场\n\n")
		if s := strings.TrimSpace(r.USMarketSummary); s != "" {
			b.WriteString(s + "\n\n")
		}
		for _, v := range r.USMarket.Indexes {
			meta := []string{fmt.Sprintf("%g（%+.2f%%）", v.Price, v.ChangePercent)}
			if ts := stamp(v.TradeTime); ts != "" {
				meta = append(meta, ts)
			}
			if st := reviewMarketStatusLabel(v.Status); st != "" {
				meta = append(meta, st)
			}
			fmt.Fprintf(&b, "- **%s**：%s\n", strings.TrimSpace(v.Name), strings.Join(meta, " · "))
		}
		for _, group := range []struct {
			label string
			items []DailyUSMarketSector
		}{{"领涨板块", r.USMarket.LeadingSectors}, {"领跌板块", r.USMarket.LaggingSectors}} {
			if len(group.items) == 0 {
				continue
			}
			parts := make([]string, 0, len(group.items))
			for _, v := range group.items {
				parts = append(parts, fmt.Sprintf("%s（%s）%+.2f%%", strings.TrimSpace(v.Name), strings.TrimSpace(v.ProxySymbol), v.ChangePercent))
			}
			fmt.Fprintf(&b, "- **%s**：%s\n", group.label, strings.Join(parts, " ｜ "))
		}
		b.WriteString("\n")
	}

	// 4. Consensus & disagreements
	if len(r.Consensus) > 0 || len(r.Disagreements) > 0 {
		b.WriteString("---\n\n#### ⚖️ 共识与分歧\n\n")
		if len(r.Consensus) > 0 {
			b.WriteString("**✅ 跨作者共识**\n")
			for _, v := range r.Consensus {
				topic := strings.TrimSpace(v.Topic)
				meta := ""
				if v.SupportCount > 0 {
					meta = fmt.Sprintf("（%d 位支持", v.SupportCount)
					if len(v.Authors) > 0 {
						meta += "：" + strings.Join(v.Authors, "、")
					}
					meta += "）"
				} else if len(v.Authors) > 0 {
					meta = fmt.Sprintf("（%s）", strings.Join(v.Authors, "、"))
				}
				if topic != "" {
					fmt.Fprintf(&b, "- **%s**%s：%s\n", topic, meta, strings.TrimSpace(v.Conclusion))
				} else {
					fmt.Fprintf(&b, "- %s%s\n", strings.TrimSpace(v.Conclusion), meta)
				}
			}
			b.WriteString("\n")
		}
		if len(r.Disagreements) > 0 {
			b.WriteString("**⚡ 核心分歧**\n")
			for _, v := range r.Disagreements {
				fmt.Fprintf(&b, "- **%s**", strings.TrimSpace(v.Topic))
				if len(v.Authors) > 0 {
					fmt.Fprintf(&b, "（涉及：%s）", strings.Join(v.Authors, "、"))
				}
				b.WriteString("\n")
				for _, view := range v.Views {
					if s := strings.TrimSpace(view); s != "" {
						fmt.Fprintf(&b, "  - %s\n", s)
					}
				}
				for _, p := range v.Positions {
					stance := reviewStanceLabel(p.Stance)
					if stance != "" {
						fmt.Fprintf(&b, "  - **%s（%s）**：%s\n", strings.TrimSpace(p.Author), stance, strings.TrimSpace(p.View))
					} else {
						fmt.Fprintf(&b, "  - **%s**：%s\n", strings.TrimSpace(p.Author), strings.TrimSpace(p.View))
					}
				}
			}
			b.WriteString("\n")
		}
	}

	// 5. Directions & highlighted stocks
	if len(r.Directions) > 0 || len(r.TodaySurprises) > 0 || len(r.TomorrowFocus) > 0 {
		b.WriteString("---\n\n#### 🧭 方向研判与重点标的\n\n")
		for _, v := range r.Directions {
			stance := reviewStanceLabel(v.Stance)
			head := fmt.Sprintf("- **%s**", strings.TrimSpace(v.Name))
			if stance != "" {
				head += fmt.Sprintf("（%s）", stance)
			}
			if summary := strings.TrimSpace(v.Summary); summary != "" {
				head += "：" + summary
			}
			b.WriteString(head + "\n")
			if len(v.SupportingAuthors) > 0 || len(v.OpposingAuthors) > 0 {
				var stances []string
				if len(v.SupportingAuthors) > 0 {
					stances = append(stances, "支持："+strings.Join(v.SupportingAuthors, "、"))
				}
				if len(v.OpposingAuthors) > 0 {
					stances = append(stances, "谨慎/反对："+strings.Join(v.OpposingAuthors, "、"))
				}
				fmt.Fprintf(&b, "  - 作者态度：%s\n", strings.Join(stances, " ｜ "))
			}
			if len(v.Stocks) > 0 {
				fmt.Fprintf(&b, "  - 涉及标的：%s\n", strings.Join(v.Stocks, "、"))
			}
			if s := strings.TrimSpace(v.Trigger); s != "" {
				fmt.Fprintf(&b, "  - 触发条件：%s\n", s)
			}
			if s := strings.TrimSpace(v.Invalidation); s != "" {
				fmt.Fprintf(&b, "  - 失效条件：%s\n", s)
			}
			if len(v.Risks) > 0 {
				fmt.Fprintf(&b, "  - 风险：%s\n", strings.Join(v.Risks, "；"))
			}
		}
		if len(r.Directions) > 0 {
			b.WriteString("\n")
		}
		writeReviewStockGroup(&b, "今日超预期", r.TodaySurprises)
		writeReviewStockGroup(&b, "明日关注", r.TomorrowFocus)
	}

	// 6. Tomorrow outlook, scenarios & trading playbook
	hasPlaybook := strings.TrimSpace(r.TomorrowOutlook) != "" || r.TomorrowPlanDegraded ||
		len(r.Scenarios) > 0 || len(r.TomorrowPlaybook.PreOpen) > 0 ||
		len(r.TomorrowPlaybook.Opening) > 0 || len(r.TomorrowPlaybook.Intraday) > 0 ||
		len(r.TomorrowPlaybook.Close) > 0
	if hasPlaybook {
		b.WriteString("---\n\n#### 🔀 明日展望与交易观察计划\n\n")
		if s := strings.TrimSpace(r.TomorrowOutlook); s != "" {
			b.WriteString(s + "\n\n")
		}
		if r.TomorrowPlanDegraded {
			b.WriteString("> ⚠️ 明日计划未完整生成，请结合研究限制阅读。\n\n")
		}
		if len(r.Scenarios) > 0 {
			b.WriteString("**次日情景推演**\n")
			for _, v := range r.Scenarios {
				fmt.Fprintf(&b, "- **%s**：%s\n", strings.TrimSpace(v.Name), strings.TrimSpace(v.Summary))
				if s := strings.TrimSpace(v.Trigger); s != "" {
					fmt.Fprintf(&b, "  - 触发条件：%s\n", s)
				}
				if s := strings.TrimSpace(v.Confirmation); s != "" {
					fmt.Fprintf(&b, "  - 确认条件：%s\n", s)
				}
				if s := strings.TrimSpace(v.Invalidation); s != "" {
					fmt.Fprintf(&b, "  - 失效条件：%s\n", s)
				}
				if len(v.Focus) > 0 {
					fmt.Fprintf(&b, "  - 观察方向：%s\n", strings.Join(v.Focus, "、"))
				}
			}
			b.WriteString("\n")
		}
		writeReviewPlaybookBlock(&b, "盘前", r.TomorrowPlaybook.PreOpen)
		writeReviewPlaybookBlock(&b, "开盘", r.TomorrowPlaybook.Opening)
		writeReviewPlaybookBlock(&b, "盘中", r.TomorrowPlaybook.Intraday)
		writeReviewPlaybookBlock(&b, "收盘", r.TomorrowPlaybook.Close)
	}

	// 7. Catalysts, risks, checklist & limitations
	if len(r.Catalysts) > 0 || len(r.Risks) > 0 || len(r.VerificationChecklist) > 0 || len(r.Limitations) > 0 {
		b.WriteString("---\n\n#### 📋 催化、风险与验证清单\n\n")
		writeReviewList(&b, "催化因素", r.Catalysts)
		writeReviewList(&b, "主要风险", r.Risks)
		writeReviewList(&b, "验证清单", r.VerificationChecklist)
		writeReviewList(&b, "研究限制", r.Limitations)
	}

	// 8. Per-author viewpoints
	if len(r.AuthorViews) > 0 {
		b.WriteString("---\n\n#### 👥 作者观点速览\n\n")
		for _, v := range r.AuthorViews {
			meta := []string{}
			if src := reviewSourceLabel(v.Source); src != "" {
				meta = append(meta, src)
			}
			if v.ArticleCount > 0 || v.AvailableArticleCount > 0 {
				meta = append(meta, fmt.Sprintf("%d/%d 篇", v.ArticleCount, v.AvailableArticleCount))
			}
			if tr := strings.TrimSpace(v.TimeRange); tr != "" {
				meta = append(meta, tr)
			}
			if conf := reviewConfidenceLabel(v.Confidence); conf != "" {
				meta = append(meta, "置信度："+conf)
			}
			if len(meta) > 0 {
				fmt.Fprintf(&b, "**%s**（%s）\n", strings.TrimSpace(v.Author), strings.Join(meta, " · "))
			} else {
				fmt.Fprintf(&b, "**%s**\n", strings.TrimSpace(v.Author))
			}
			writeReviewField(&b, "核心观点", v.CoreView)
			writeReviewField(&b, "市场解读", v.MarketInterpretation)
			if len(v.ViewEvolution) > 0 {
				writeReviewField(&b, "观点演变", strings.Join(v.ViewEvolution, "；"))
			}
			if len(v.Themes) > 0 {
				writeReviewField(&b, "关注题材", strings.Join(v.Themes, "、"))
			}
			writeReviewField(&b, "明日展望", v.TomorrowOutlook)
			if len(v.Catalysts) > 0 {
				writeReviewField(&b, "催化因素", strings.Join(v.Catalysts, "；"))
			}
			if len(v.Risks) > 0 {
				writeReviewField(&b, "风险", strings.Join(v.Risks, "；"))
			}
			writeReviewStockGroup(&b, "今日超预期", v.TodaySurprises)
			writeReviewStockGroup(&b, "明日关注", v.TomorrowFocus)
			b.WriteString("\n")
		}
	}

	b.WriteString("---\n\n> 以上为完整复盘分析结果，省略原文、具体证据与来源明细。作者观点不代表事实或投资建议，仅用于研究与复盘。\n")
	return b.String()
}

func writeReviewField(b *strings.Builder, label, value string) {
	if s := strings.TrimSpace(value); s != "" {
		fmt.Fprintf(b, "- **%s**：%s\n", label, s)
	}
}

func writeReviewList(b *strings.Builder, label string, items []string) {
	if len(items) == 0 {
		return
	}
	fmt.Fprintf(b, "**%s**\n", label)
	for _, item := range items {
		if s := strings.TrimSpace(item); s != "" {
			fmt.Fprintf(b, "- %s\n", s)
		}
	}
	b.WriteString("\n")
}

func writeReviewPlaybookBlock(b *strings.Builder, stage string, items []string) {
	if len(items) == 0 {
		return
	}
	fmt.Fprintf(b, "**%s**\n", stage)
	for _, item := range items {
		if s := strings.TrimSpace(item); s != "" {
			fmt.Fprintf(b, "- %s\n", s)
		}
	}
	b.WriteString("\n")
}

func writeReviewStockGroup(b *strings.Builder, label string, items []DailyStockView) {
	if len(items) == 0 {
		return
	}
	fmt.Fprintf(b, "**%s**\n", label)
	for _, v := range items {
		title := strings.TrimSpace(v.Name + " " + v.Symbol)
		meta := ""
		if v.SupportCount > 0 && len(v.Authors) > 0 {
			meta = fmt.Sprintf("（%d 位提及：%s）", v.SupportCount, strings.Join(v.Authors, "、"))
		} else if len(v.Authors) > 0 {
			meta = fmt.Sprintf("（%s）", strings.Join(v.Authors, "、"))
		} else if v.SupportCount > 0 {
			meta = fmt.Sprintf("（%d 位提及）", v.SupportCount)
		}
		fmt.Fprintf(b, "- **%s**%s", title, meta)
		if logic := strings.TrimSpace(v.Logic); logic != "" {
			fmt.Fprintf(b, "：%s", logic)
		}
		var extras []string
		if s := strings.TrimSpace(v.Trigger); s != "" {
			extras = append(extras, "触发："+s)
		}
		if s := strings.TrimSpace(v.Invalidation); s != "" {
			extras = append(extras, "失效："+s)
		}
		if s := strings.TrimSpace(v.Risk); s != "" {
			extras = append(extras, "风险："+s)
		}
		if len(extras) > 0 {
			fmt.Fprintf(b, " ｜ %s", strings.Join(extras, "；"))
		}
		b.WriteString("\n")
	}
	b.WriteString("\n")
}

func reviewSourceLabel(source string) string {
	switch strings.ToLower(strings.TrimSpace(source)) {
	case "xueqiu":
		return "雪球"
	case "taoguba":
		return "淘股吧"
	case "wechat":
		return "微信公众号"
	case "daily_review":
		return "每日复盘"
	case "zsxq":
		return "知识星球"
	case "x", "twitter":
		return "X"
	default:
		return strings.TrimSpace(source)
	}
}

func reviewMarketStatusLabel(status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "closed":
		return "已收盘"
	case "open", "trading":
		return "交易中"
	case "pre_market", "premarket":
		return "盘前"
	case "after_hours", "afterhours":
		return "盘后"
	case "stale":
		return "历史快照"
	default:
		return strings.TrimSpace(status)
	}
}

func reviewStanceLabel(stance string) string {
	switch strings.ToLower(strings.TrimSpace(stance)) {
	case "bullish", "positive":
		return "偏多"
	case "bearish", "negative":
		return "偏空"
	case "neutral":
		return "中性"
	case "cautious":
		return "谨慎"
	case "mixed":
		return "分歧"
	default:
		return strings.TrimSpace(stance)
	}
}

func reviewConfidenceLabel(conf string) string {
	switch strings.ToLower(strings.TrimSpace(conf)) {
	case "high", "sufficient":
		return "较高"
	case "medium", "limited":
		return "中等"
	case "low", "insufficient":
		return "偏低"
	default:
		return strings.TrimSpace(conf)
	}
}
