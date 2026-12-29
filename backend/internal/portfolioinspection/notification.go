package portfolioinspection

import (
	"fmt"
	"strings"
)

// NotificationMarkdown deliberately enumerates result fields in a structured,
// Chinese-only Markdown layout tailored for DingTalk and Feishu bots. It never
// walks research sources, evidence references, raw facts, or provider error strings.
func NotificationMarkdown(job Job) string {
	var b strings.Builder
	planName := firstNonEmpty(job.Request.PortfolioPlanName, "未命名方案")
	status := "完成"
	if job.Status != "succeeded" {
		status = "未完成（以下为已生成结果）"
	}
	coverage := fmt.Sprintf("完成 %d/%d 只（复用 %d · 新研 %d · 共享 %d）", job.CompletedStocks, job.TotalStocks, job.ReusedStocks, job.NewStocks, job.SharedStocks)

	if job.Report == nil {
		fmt.Fprintf(&b, "> **💼 方案**：%s ｜ **状态**：%s  \n", planName, status)
		fmt.Fprintf(&b, "> **标的研究**：%s\n\n", coverage)
		b.WriteString("组合报告尚未生成，已有标的报告已保留，请在应用中继续研究或重试组合评估。\n\n")
		b.WriteString("---\n\n")
		writePortfolioFooter(&b, job.ID, "仅用于研究与复盘。")
		return b.String()
	}

	r := job.Report
	ai := r.Conclusion
	score := "待完成"
	if ai.ScoreAvailable && ai.TotalScore != nil {
		score = fmt.Sprintf("%d / 100", *ai.TotalScore)
	}
	horizon := portfolioHorizonLabel(job.Request.Horizon)
	risk := portfolioRiskLabel(ai.RiskLevel)
	confidence := portfolioConfidenceLabel(ai.ConfidenceLevel)

	// 1. Top summary card
	var header []string
	row1 := []string{
		fmt.Sprintf("**💼 方案**：%s", planName),
		fmt.Sprintf("**综合评分**：%s", score),
	}
	if risk != "" {
		row1 = append(row1, fmt.Sprintf("**风险等级**：%s", risk))
	}
	if job.Status != "succeeded" {
		row1 = append(row1, fmt.Sprintf("**状态**：%s", status))
	}
	header = append(header, "> "+strings.Join(row1, " ｜ ")+"  ")

	var row2 []string
	if profile := strings.TrimSpace(r.Profile.Label); profile != "" {
		row2 = append(row2, fmt.Sprintf("**风格**：%s", profile))
	}
	if horizon != "" {
		row2 = append(row2, fmt.Sprintf("**周期**：%s", horizon))
	}
	if confidence != "" {
		row2 = append(row2, fmt.Sprintf("**置信度**：%s", confidence))
	}
	if !r.GeneratedAt.IsZero() {
		row2 = append(row2, fmt.Sprintf("**时间**：%s", r.GeneratedAt.In(scheduleZone).Format("2006-01-02 15:04")))
	}
	if len(row2) > 0 {
		header = append(header, "> "+strings.Join(row2, " ｜ ")+"  ")
	}
	header = append(header, fmt.Sprintf("> **标的研究**：%s", coverage))
	b.WriteString(strings.Join(header, "\n"))
	b.WriteString("\n\n")

	// 2. Executive summary & risk judgment
	if strings.TrimSpace(ai.ExecutiveSummary) != "" || strings.TrimSpace(ai.RiskReason) != "" || strings.TrimSpace(ai.StyleMatch) != "" {
		b.WriteString("#### 🎯 组合结论\n\n")
		if s := strings.TrimSpace(ai.ExecutiveSummary); s != "" {
			b.WriteString(s + "\n\n")
		}
		writePortfolioField(&b, "风险判断", ai.RiskReason)
		writePortfolioField(&b, "策略匹配", ai.StyleMatch)
		writePortfolioField(&b, "置信度说明", ai.ConfidenceReason)
		if r.AlgorithmVersion == AlgorithmVersion {
			if ETFPolicyFor(r.Holdings) != "" {
				b.WriteString("\n> 口径说明：评分评价股票与ETF组合，总仓位与现金比例不加扣分；内部配比按全部证券持仓衡量，ETF分散增益和有效溢价扣分由程序计算。\n")
			} else {
				b.WriteString("\n> 口径说明：评分只评价股票组合，总仓位与现金比例不加扣分；集中度按股票内部配比衡量。\n")
			}
		}
		b.WriteString("\n")
	}

	// 3. Four-dimensional scores & ETF adjustment
	if len(ai.Dimensions) > 0 || ai.ETFScoring != nil {
		b.WriteString("---\n\n#### 📊 四维评分\n\n")
		labels := map[string]string{
			"holding_logic":       "持仓逻辑质量",
			"portfolio_structure": "组合结构合理性",
			"risk_capacity":       "风险管理质量",
			"strategy_fit":        "策略匹配度",
		}
		for _, d := range ai.Dimensions {
			dimScore := "待完成"
			if d.Score != nil {
				dimScore = fmt.Sprintf("%d 分", *d.Score)
			}
			title := firstNonEmpty(d.Label, labels[d.Key], d.Key)
			fmt.Fprintf(&b, "- **%s**（%s · 权重 %d%%）", title, dimScore, d.Weight)
			if reason := strings.TrimSpace(d.Reason); reason != "" {
				fmt.Fprintf(&b, "：%s", reason)
			}
			b.WriteString("\n")
			for _, adj := range d.Adjustments {
				fmt.Fprintf(&b, "  - 评分调整：%+d 分 · %s\n", adj.Points, strings.TrimSpace(adj.Reason))
			}
			for _, lim := range d.Limitations {
				if s := strings.TrimSpace(lim); s != "" {
					fmt.Fprintf(&b, "  - 维度限制：%s\n", s)
				}
			}
		}
		if e := ai.ETFScoring; e != nil {
			b.WriteString("\n**ETF风险评分调整**\n")
			fmt.Fprintf(&b, "- 风险维度：基础 %d → 最终 %d（分散增益 +%.2f，溢价扣分 -%.2f，评估时点 %s）\n",
				e.BaseRiskScore, e.FinalRiskScore, e.DiversificationBonus, e.PremiumPenalty,
				e.EvaluatedAt.In(scheduleZone).Format("2006-01-02 15:04"))
			for _, a := range e.Adjustments {
				value := strings.TrimSpace(a.PremiumReason)
				if a.PremiumEligible && a.PremiumPercent != nil {
					value = fmt.Sprintf("参考溢价%.2f%%（观察 %s），%s", *a.PremiumPercent, a.ObservedAt.In(scheduleZone).Format("01-02 15:04"), value)
				}
				fmt.Fprintf(&b, "- **%s**：占证券持仓 %.2f%% ｜ 分散增益 +%.2f ｜ 溢价扣分 -%.2f ｜ %s\n",
					a.Symbol, a.WeightPercent, a.BonusContribution, a.PenaltyContribution, value)
			}
		}
		b.WriteString("\n")
	}

	// 4. Priority actions & primary risks
	if len(ai.AdjustmentOrder) > 0 || len(ai.PrimaryRisks) > 0 {
		b.WriteString("---\n\n#### 📋 处理顺序与主要风险\n\n")
		writePortfolioNumberedList(&b, "处理顺序", ai.AdjustmentOrder)
		writePortfolioNumberedList(&b, "主要风险", ai.PrimaryRisks)
	}

	// 5. Per-holding conclusions (compact single header line per stock)
	holdings := r.Holdings
	if len(holdings) == 0 {
		holdings = job.Results
	}
	names := map[string]string{}
	conclusions := map[string]HoldingConclusion{}
	for _, h := range ai.Holdings {
		conclusions[h.Symbol] = h
	}
	if len(holdings) > 0 {
		b.WriteString("---\n\n#### 🧾 逐标的持仓判断\n\n")
		for _, result := range holdings {
			h := result.Holding
			name := firstNonEmpty(h.Name, h.Symbol)
			names[h.Symbol] = name
			meta := []string{fmt.Sprintf("仓位 %d%%", h.Weight)}
			if h.CostPrice != nil {
				meta = append(meta, fmt.Sprintf("持仓成本 %g", *h.CostPrice))
			} else {
				meta = append(meta, "持仓成本 未填写")
			}
			for _, f := range []struct{ key, label, suffix string }{
				{"price", "报告行情价格", ""},
				{"pnl_percent", "成本盈亏", "%"},
			} {
				if fact, ok := r.Facts[h.Symbol+"."+f.key]; ok && fact.Available {
					meta = append(meta, fmt.Sprintf("%s %v%s", f.label, fact.Value, f.suffix))
				}
			}
			fmt.Fprintf(&b, "**%s（%s）** · %s\n", name, h.Symbol, strings.Join(meta, " ｜ "))
			if c, ok := conclusions[h.Symbol]; ok {
				var tags []string
				if role := portfolioRoleLabel(c.PortfolioRole); role != "" {
					tags = append(tags, "角色："+role)
				}
				if prio := portfolioPriorityLabel(c.ActionPriority); prio != "" {
					tags = append(tags, "优先级："+prio)
				}
				if len(tags) > 0 {
					fmt.Fprintf(&b, "- %s\n", strings.Join(tags, " ｜ "))
				}
				writePortfolioField(&b, "判断", c.Conclusion)
				writePortfolioField(&b, "动作", c.Action)
				writePortfolioField(&b, "确认条件", c.Confirmation)
				writePortfolioField(&b, "失效条件", c.Invalidation)
			} else {
				b.WriteString("- **判断**：组合逐标的判断尚未生成，请在应用中查看已完成的标的研究\n")
			}
			b.WriteString("\n")
		}
	}

	// 6. Structure, risk groups & scenarios
	if len(ai.ConcentrationFinding) > 0 || len(ai.RiskGroups) > 0 || len(ai.Scenarios) > 0 || len(ai.NextChecklist) > 0 {
		b.WriteString("---\n\n#### 🔗 组合结构与组合情景\n\n")
		writePortfolioBulletList(&b, "组合结构与联动", ai.ConcentrationFinding)
		if len(ai.RiskGroups) > 0 {
			b.WriteString("**风险分组**\n")
			for _, group := range ai.RiskGroups {
				members := make([]string, 0, len(group.Symbols))
				for _, symbol := range group.Symbols {
					members = append(members, firstNonEmpty(names[symbol], symbol))
				}
				fmt.Fprintf(&b, "- **%s**（仓位 %d%% · %s）：%s\n", strings.TrimSpace(group.Name), group.Weight, strings.Join(members, "、"), strings.TrimSpace(group.Reason))
			}
			if len(ai.RiskGroups) > 1 {
				b.WriteString("> 注：风险分组可能重叠，占比不可直接相加。\n")
			}
			b.WriteString("\n")
		}
		if len(ai.Scenarios) > 0 {
			b.WriteString("**组合情景**\n")
			for _, scenario := range ai.Scenarios {
				fmt.Fprintf(&b, "- **%s**", strings.TrimSpace(scenario.Name))
				if cond := strings.TrimSpace(scenario.Condition); cond != "" {
					fmt.Fprintf(&b, "（触发：%s）", cond)
				}
				if act := strings.TrimSpace(scenario.PortfolioAction); act != "" {
					fmt.Fprintf(&b, " → %s", act)
				}
				b.WriteString("\n")
			}
			b.WriteString("\n")
		}
		writePortfolioBulletList(&b, "下次检查", ai.NextChecklist)
	}

	// 7. Portfolio overview & limitations
	b.WriteString("---\n\n#### ℹ️ 组合概况与研究限制\n\n")
	fmt.Fprintf(&b, "- **组合配置**：持仓 %d%% ｜ 现金 %d%% ｜ AI 研究覆盖 %g%%\n",
		r.Metrics.TotalPositionPercent, r.Metrics.CashPercent, r.Metrics.AIResearchCoveragePercent)
	if r.Metrics.StopLossCoveragePercent > 0 {
		fmt.Fprintf(&b, "- **静态止损预算**：总资产损失估算 %.2f%%（覆盖 %g%% 持仓，不含跳空与滑点）\n",
			r.Metrics.StopLossRiskPercent, r.Metrics.StopLossCoveragePercent)
	} else {
		b.WriteString("- **静态止损预算**：未设置有效静态止损方案，无法估算（不代表零风险）\n")
	}
	if len(ai.DataLimitations) > 0 {
		b.WriteString("\n**数据限制**\n")
		for _, item := range ai.DataLimitations {
			if s := strings.TrimSpace(item); s != "" {
				fmt.Fprintf(&b, "- %s\n", s)
			}
		}
	}
	b.WriteString("\n---\n\n")
	writePortfolioFooter(&b, job.ID, "以上省略原始证据与来源明细，评分不代表胜率或预期收益，仅用于研究与复盘。")
	return b.String()
}

func writePortfolioField(b *strings.Builder, label, value string) {
	if s := strings.TrimSpace(value); s != "" {
		fmt.Fprintf(b, "- **%s**：%s\n", label, s)
	}
}

func writePortfolioNumberedList(b *strings.Builder, label string, items []string) {
	if len(items) == 0 {
		return
	}
	fmt.Fprintf(b, "**%s**\n", label)
	idx := 0
	for _, item := range items {
		if s := strings.TrimSpace(item); s != "" {
			idx++
			fmt.Fprintf(b, "%d. %s\n", idx, s)
		}
	}
	b.WriteString("\n")
}

func writePortfolioBulletList(b *strings.Builder, label string, items []string) {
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

func writePortfolioFooter(b *strings.Builder, jobID, note string) {
	var parts []string
	if id := strings.TrimSpace(jobID); id != "" {
		parts = append(parts, fmt.Sprintf("任务 `%s`", id))
	}
	if strings.TrimSpace(note) != "" {
		parts = append(parts, strings.TrimSpace(note))
	}
	if len(parts) > 0 {
		fmt.Fprintf(b, "> %s\n", strings.Join(parts, " ｜ "))
	}
}

func portfolioHorizonLabel(horizon string) string {
	switch strings.ToLower(strings.TrimSpace(horizon)) {
	case "short":
		return "超短"
	case "swing":
		return "波段"
	case "medium":
		return "中期"
	default:
		return strings.TrimSpace(horizon)
	}
}

func portfolioRiskLabel(level string) string {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "high", "critical":
		return "高"
	case "medium":
		return "中"
	case "low":
		return "低"
	default:
		return strings.TrimSpace(level)
	}
}

func portfolioConfidenceLabel(level string) string {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "high", "sufficient":
		return "较高"
	case "medium", "limited":
		return "中等"
	case "low", "insufficient":
		return "偏低"
	default:
		return strings.TrimSpace(level)
	}
}

func portfolioRoleLabel(role string) string {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case "core":
		return "核心仓"
	case "satellite":
		return "弹性仓"
	case "defensive":
		return "防守仓"
	case "hedge":
		return "对冲仓"
	case "watch":
		return "观察仓"
	case "trim", "exit":
		return "待减仓"
	default:
		return strings.TrimSpace(role)
	}
}

func portfolioPriorityLabel(priority string) string {
	switch strings.ToLower(strings.TrimSpace(priority)) {
	case "high", "urgent", "p0", "p1":
		return "优先处理"
	case "medium", "normal", "p2":
		return "常规跟踪"
	case "low", "p3":
		return "暂可观察"
	default:
		return strings.TrimSpace(priority)
	}
}
