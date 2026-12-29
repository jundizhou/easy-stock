package stockanalysis

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	notificationCondIDPattern = regexp.MustCompile(`(^|[^A-Za-z0-9_])(c[1-9])([^A-Za-z0-9_]|$)`)
	notificationFieldRewrites = []struct {
		pattern *regexp.Regexp
		chinese string
	}{
		{regexp.MustCompile(`(?i)\bprice_plan\b`), "价格计划"},
		{regexp.MustCompile(`(?i)\brule_baseline\b`), "量化基线"},
		{regexp.MustCompile(`(?i)\binvalidation_ids\b`), "失效条件"},
	}
)

// NotificationMarkdown renders a structured, Chinese-only Markdown summary
// tailored for DingTalk and Feishu bots. It deliberately enumerates result
// fields and never includes source bodies, quotes, provider errors, model
// attempts, or credentials.
func NotificationMarkdown(job ResearchJob) string {
	var b strings.Builder
	isETF := job.Request.InstrumentType == "etf"
	instrumentLabel := "股票"
	if isETF {
		instrumentLabel = "ETF"
	}

	status := "完成"
	if job.Status != "succeeded" {
		status = "未完成（以下为已生成结果）"
	}

	a := job.Analysis
	if a == nil {
		var meta []string
		if sym := strings.TrimSpace(job.Request.Symbol); sym != "" {
			meta = append(meta, fmt.Sprintf("> **%s**：%s  ", instrumentLabel, sym))
		}
		meta = append(meta, fmt.Sprintf("> **研究状态**：%s  ", status))
		if id := strings.TrimSpace(job.ID); id != "" {
			meta = append(meta, fmt.Sprintf("> **任务**：`%s`", id))
		}
		b.WriteString(strings.Join(meta, "\n"))
		b.WriteString("\n\n研究报告尚未生成，请在应用中查看任务并继续研究或重试。\n")
		return b.String()
	}

	subject := formatInstrumentSubject(a.Name, job.Request.Symbol)
	r := a.ResearchReport
	if r == nil {
		var meta []string
		meta = append(meta, fmt.Sprintf("> **%s**：%s ｜ **状态**：%s", instrumentLabel, subject, status))
		b.WriteString(strings.Join(meta, "\n"))
		b.WriteString("\n\n")
		writeBulletField(&b, "阶段结论", a.Conclusion.Headline)
		writeBulletField(&b, "阶段摘要", a.Conclusion.Summary)
		writeBulletField(&b, "动作", a.Conclusion.Action)
		writeBulletField(&b, "观察路径", a.Conclusion.BestPath)
		writeBulletField(&b, "主要风险", a.Conclusion.MainRisk)
		if len(a.Risks) > 0 {
			b.WriteString("\n#### ⚠️ 风险提示\n\n")
			writeBullets(&b, dedupeNonEmpty(a.Risks))
		}
		b.WriteString("\n---\n\n")
		writeNotificationFooter(&b, job.ID, "AI 研究报告尚未生成，以上为已保存的分析结果。")
		return b.String()
	}

	// Build condition reference labels up front so prose sanitization can turn
	// stray internal IDs ("c1", "c2") into readable Chinese labels ("失效条件1").
	invalid := map[string]bool{}
	for _, id := range r.InvalidationIDs {
		invalid[strings.TrimSpace(id)] = true
	}
	condRefByID := map[string]string{}
	condTextByID := map[string]string{}
	invalidIdx, watchIdx := 0, 0
	for _, c := range r.Conditions {
		id := strings.TrimSpace(c.ID)
		var tag string
		if invalid[id] {
			invalidIdx++
			tag = fmt.Sprintf("失效条件%d", invalidIdx)
		} else {
			watchIdx++
			tag = fmt.Sprintf("观察条件%d", watchIdx)
		}
		if id != "" {
			condRefByID[id] = tag
			condTextByID[id] = strings.TrimSpace(c.Text)
		}
	}
	clean := func(text string) string {
		return humanizeNotificationProse(text, condRefByID)
	}

	// 1. Top summary callout card
	var headerLines []string
	if headline := clean(r.Headline); headline != "" {
		headerLines = append(headerLines, fmt.Sprintf("> **📌 研究结论**：%s  ", headline))
		headerLines = append(headerLines, ">")
	}
	row1 := []string{fmt.Sprintf("**%s**：%s", instrumentLabel, subject)}
	if job.Status != "succeeded" {
		row1 = append(row1, fmt.Sprintf("**状态**：%s", status))
	}
	if lvl := notificationAnalysisLevelLabel(firstNonEmpty(string(r.AnalysisLevel), string(job.Request.AnalysisLevel))); lvl != "" {
		row1 = append(row1, fmt.Sprintf("**深度**：%s", lvl))
	}
	if ctxTag := formatRequestContext(job.Request); ctxTag != "" {
		row1 = append(row1, ctxTag)
	}
	if !r.GeneratedAt.IsZero() {
		row1 = append(row1, fmt.Sprintf("**时间**：%s", r.GeneratedAt.In(time.FixedZone("CST", 8*3600)).Format("2006-01-02 15:04")))
	}
	headerLines = append(headerLines, "> "+strings.Join(row1, " ｜ ")+"  ")

	var row2 []string
	if ds := notificationDecisionStatusLabel(r.Decision.Status); ds != "" {
		row2 = append(row2, fmt.Sprintf("**计划**：%s", ds))
	}
	if ev := notificationEvidenceLevelLabel(r.EvidenceLevel); ev != "" {
		row2 = append(row2, fmt.Sprintf("**证据**：%s", ev))
	}
	if !isETF {
		if br := notificationBaselineRelationLabel(r.BaselineRelation); br != "" {
			row2 = append(row2, fmt.Sprintf("**量化对照**：%s", br))
		}
	}
	if len(row2) > 0 {
		headerLines = append(headerLines, "> "+strings.Join(row2, " ｜ "))
	}
	b.WriteString(strings.Join(headerLines, "\n"))
	b.WriteString("\n\n")

	// 2. Core thesis (and ETF judgments when applicable)
	if thesis := clean(r.Thesis.Text); thesis != "" {
		b.WriteString("#### 🎯 核心判断\n\n")
		b.WriteString(thesis)
		b.WriteString("\n\n")
	}
	if j := r.ETFJudgments; j != nil {
		b.WriteString("#### 📦 ETF 多维拆解\n\n")
		if j.Technical != nil {
			writeBulletField(&b, "方向技术面", clean(j.Technical.Text))
		}
		if j.News != nil {
			writeBulletField(&b, "方向消息面", clean(j.News.Text))
		}
		writeBulletField(&b, "底层资产", clean(j.Underlying.Text))
		writeBulletField(&b, "基金产品", clean(j.Product.Text))
		writeBulletField(&b, "当前介入条件", clean(j.Entry.Text))
		b.WriteString("\n")
	}

	// Track already-printed items to eliminate verbatim duplication in footer risks/limitations.
	seenItems := map[string]bool{}
	markSeen := func(items []string) {
		for _, item := range items {
			if key := normalizeDedupKey(item); key != "" {
				seenItems[key] = true
			}
		}
	}

	// 3. Bull / bear evidence & main conflict
	supportItems := cleanClaims(r.Support, clean)
	counterItems := cleanClaims(r.Counter, clean)
	altItems := cleanClaims(r.Alternatives, clean)
	conflict := clean(r.MainConflict)
	if len(supportItems) > 0 || len(counterItems) > 0 || len(altItems) > 0 || conflict != "" {
		b.WriteString("---\n\n#### ⚖️ 多空核心依据\n\n")
		if len(supportItems) > 0 {
			b.WriteString("**✅ 支持判断**\n")
			writeBullets(&b, supportItems)
			b.WriteString("\n")
		}
		if len(counterItems) > 0 {
			b.WriteString("**⚠️ 反向判断**\n")
			writeBullets(&b, counterItems)
			b.WriteString("\n")
			markSeen(counterItems)
		}
		if len(altItems) > 0 {
			b.WriteString("**🔄 替代解释**\n")
			writeBullets(&b, altItems)
			b.WriteString("\n")
		}
		if conflict != "" {
			fmt.Fprintf(&b, "> **⚡ 主要分歧**：%s\n\n", conflict)
		}
	}

	// 4. Buy-side valuation framework (v2.0+)
	if v := r.Valuation; v != nil {
		hasVal := strings.TrimSpace(v.Method) != "" || strings.TrimSpace(v.CurrentSummary) != "" || len(v.Segments) > 0 || len(v.ScenarioBands) > 0
		if hasVal {
			b.WriteString("---\n\n#### 📐 估值框架\n\n")
			methodHead := strings.TrimSpace(v.Method)
			if arch := strings.TrimSpace(v.Archetype); arch != "" && !strings.Contains(methodHead, arch) {
				if methodHead != "" {
					methodHead = arch + " · " + methodHead
				} else {
					methodHead = arch
				}
			}
			writeBulletField(&b, "估值方法", clean(methodHead))
			writeBulletField(&b, "方法依据", clean(v.MethodRationale))
			writeBulletField(&b, "当前估值", clean(v.CurrentSummary))
			writeBulletField(&b, "同业对照", clean(v.PeerComparison))
			if len(v.Segments) > 0 {
				b.WriteString("\n**分部估值拆解**\n")
				for _, seg := range v.Segments {
					parts := compactNonEmpty(
						prefixMetricLabel("营收占比", seg.RevenueShare),
						prefixMetricLabel("毛利率", seg.GrossMargin),
						seg.ValuationLens,
						clean(seg.Notes),
					)
					if len(parts) > 0 {
						fmt.Fprintf(&b, "- **%s**：%s\n", strings.TrimSpace(seg.Name), strings.Join(parts, " ｜ "))
					}
				}
			}
			if len(v.ScenarioBands) > 0 {
				b.WriteString("\n**估值情景区间**\n")
				for _, band := range v.ScenarioBands {
					label := firstNonEmpty(band.Label, notificationScenarioBandLabel(band.Key))
					meta := compactNonEmpty(
						strings.TrimSpace(band.HorizonBasis),
						prefixMetricLabel("条件参考价", band.ImpliedPrice),
						prefixMetricLabel("隐含市值", band.ImpliedCap),
						strings.TrimSpace(band.Valuation),
					)
					fmt.Fprintf(&b, "- **%s**（%s）：%s\n", label, strings.Join(meta, " · "), clean(band.Assumptions))
				}
			}
			b.WriteString("\n")
		}
	}

	// 5. Buy-side red flags (v2.0+)
	if len(r.RedFlags) > 0 {
		b.WriteString("---\n\n#### 🛡️ 买方排雷清单\n\n")
		for _, flag := range r.RedFlags {
			sev := notificationRedFlagSeverityLabel(flag.Severity)
			line := fmt.Sprintf("- **【%s】%s**：%s", sev, strings.TrimSpace(flag.Title), clean(flag.Detail))
			if metric := clean(flag.VerificationMetric); metric != "" {
				line += fmt.Sprintf("（核验指标：%s）", metric)
			}
			b.WriteString(line + "\n")
			markSeen([]string{flag.Detail, flag.Title})
		}
		b.WriteString("\n")
	}

	// 6. Business & trading logic
	if logic := r.TradingLogic; logic != nil {
		hasLogic := (logic.Business != nil && strings.TrimSpace(logic.Business.Text) != "") ||
			len(logic.Mainlines) > 0 || len(logic.Secondary) > 0 || len(logic.Catalysts) > 0 || len(logic.Gaps) > 0
		if hasLogic {
			b.WriteString("---\n\n#### 🔍 主营业务与交易主线\n\n")
			if logic.Business != nil && strings.TrimSpace(logic.Business.Text) != "" {
				fmt.Fprintf(&b, "- **主营业务**：%s\n", clean(logic.Business.Text))
			}
			for _, group := range []struct {
				tag   string
				items []ResearchLogicItem
			}{{"主线", logic.Mainlines}, {"次线", logic.Secondary}} {
				for _, item := range group.items {
					tags := compactNonEmpty(
						notificationMarketStatusLabel(item.MarketStatus),
						"逻辑"+notificationShortEvidenceLabel(item.EvidenceLevel),
					)
					fmt.Fprintf(&b, "- **%s · %s**（%s）：%s", group.tag, strings.TrimSpace(item.Name), strings.Join(tags, " · "), clean(item.Explanation.Text))
					if gaps := dedupeNonEmpty(item.Gaps); len(gaps) > 0 {
						fmt.Fprintf(&b, " ｜ *待核实*：%s", strings.Join(gaps, "；"))
						markSeen(gaps)
					}
					b.WriteString("\n")
				}
			}
			if catalysts := cleanClaims(logic.Catalysts, clean); len(catalysts) > 0 {
				b.WriteString("\n**催化因素**\n")
				writeBullets(&b, catalysts)
			}
			if gaps := filterUnseen(dedupeNonEmpty(logic.Gaps), seenItems); len(gaps) > 0 {
				b.WriteString("\n**交易逻辑限制**\n")
				writeBullets(&b, gaps)
				markSeen(gaps)
			}
			b.WriteString("\n")
		}
	}

	// 7. Position plan & price anchors
	d := r.Decision
	hasPlan := strings.TrimSpace(d.NewPosition) != "" || strings.TrimSpace(d.ExistingPosition) != "" || strings.TrimSpace(d.Reason) != "" || len(d.Blockers) > 0 || d.PricePlan != nil
	if hasPlan {
		b.WriteString("---\n\n#### 🧭 仓位计划与价格锚点\n\n")
		if p := d.PricePlan; p != nil {
			anchors := map[string]PriceAnchor{}
			for _, anchor := range r.Anchors {
				anchors[anchor.ID] = anchor
			}
			var anchorParts []string
			for _, spec := range []struct{ label, id string }{
				{"入场参考", p.EntryAnchor},
				{"止损参考", p.StopAnchor},
				{"目标参考", p.TargetAnchor},
			} {
				if anchor, ok := anchors[spec.id]; ok {
					anchorParts = append(anchorParts, fmt.Sprintf("**%s**：%s（%s）", spec.label, formatNotificationPrice(anchor.Price, isETF), anchor.Label))
				}
			}
			if len(anchorParts) > 0 {
				fmt.Fprintf(&b, "> %s", strings.Join(anchorParts, " ｜ "))
				if reason := clean(p.Reason); reason != "" {
					fmt.Fprintf(&b, "  \n> **价格计划说明**：%s", reason)
				}
				b.WriteString("\n\n")
			} else if reason := clean(p.Reason); reason != "" {
				fmt.Fprintf(&b, "> **价格计划说明**：%s\n\n", reason)
			}
		}
		if ds := notificationDecisionStatusLabel(d.Status); ds != "" {
			writeBulletField(&b, "计划状态", ds)
		}
		writeBulletField(&b, "新仓计划", clean(d.NewPosition))
		writeBulletField(&b, "已有仓位", clean(d.ExistingPosition))
		writeBulletField(&b, "计划说明", clean(d.Reason))
		if blockers := dedupeNonEmpty(d.Blockers); len(blockers) > 0 {
			writeBulletField(&b, "计划限制", strings.Join(blockers, "；"))
		}
		b.WriteString("\n")
	}

	// 8. Key verification & invalidation conditions (compact 1 bullet per condition)
	if len(r.Conditions) > 0 {
		b.WriteString("---\n\n#### 🚨 关键验证与失效条件\n\n")
		for _, c := range r.Conditions {
			id := strings.TrimSpace(c.ID)
			isInvalid := invalid[id]
			refLabel := condRefByID[id]
			icon := "🔎"
			if isInvalid {
				icon = "🔴"
			}
			if refLabel == "" {
				if isInvalid {
					refLabel = "失效条件"
				} else {
					refLabel = "观察条件"
				}
			}
			meta := compactNonEmpty(
				notificationConditionStatusLabel(c.Status),
				notificationConditionWindowLabel(c.Window),
				formatConditionThreshold(c, isETF),
			)
			text := clean(c.Text)
			if len(meta) > 0 {
				fmt.Fprintf(&b, "- %s **%s**（%s）：%s\n", icon, refLabel, strings.Join(meta, " · "), text)
			} else {
				fmt.Fprintf(&b, "- %s **%s**：%s\n", icon, refLabel, text)
			}
			markSeen([]string{c.Text, text})
		}
		b.WriteString("\n")
	}

	// 9. Scenarios (referencing condition tags instead of re-pasting full paragraphs)
	if len(r.Scenarios) > 0 {
		b.WriteString("---\n\n#### 🔀 情景推演\n\n")
		for _, scenario := range r.Scenarios {
			var refs []string
			for _, id := range scenario.ConditionIDs {
				id = strings.TrimSpace(id)
				if label, ok := condRefByID[id]; ok {
					refs = append(refs, label)
				} else if txt := condTextByID[id]; txt != "" {
					refs = append(refs, txt)
				}
			}
			head := fmt.Sprintf("- **%s**", strings.TrimSpace(scenario.Name))
			if len(refs) > 0 {
				head += fmt.Sprintf("（触发：%s）", strings.Join(refs, "、"))
			}
			b.WriteString(head + "\n")
			if desc := clean(scenario.Description); desc != "" {
				fmt.Fprintf(&b, "  - 假设：%s\n", desc)
			}
			if resp := clean(scenario.Response); resp != "" {
				fmt.Fprintf(&b, "  - **应对**：%s\n", resp)
			}
		}
		b.WriteString("\n")
	}

	// 10. Quantitative baseline comparison, deduplicated limitations & residual risks
	baselineReason := clean(r.BaselineReason)
	mergedGaps := dedupeNonEmpty(append(append([]string{}, r.EvidenceReasons...), r.Limitations...))
	markSeen(mergedGaps)
	residualRisks := filterUnseen(dedupeNonEmpty(a.Risks), seenItems)

	if (!isETF && baselineReason != "") || len(mergedGaps) > 0 || len(residualRisks) > 0 {
		b.WriteString("---\n\n#### ℹ️ 量化对照与研究限制\n\n")
		if !isETF && baselineReason != "" {
			rel := notificationBaselineRelationLabel(r.BaselineRelation)
			if rel != "" {
				fmt.Fprintf(&b, "- **量化基线对照（%s）**：%s\n", rel, baselineReason)
			} else {
				fmt.Fprintf(&b, "- **量化基线对照**：%s\n", baselineReason)
			}
		}
		if len(mergedGaps) > 0 {
			b.WriteString("\n**研究限制与信息缺口**\n")
			writeBullets(&b, mergedGaps)
		}
		if len(residualRisks) > 0 {
			b.WriteString("\n**其他风险提示**\n")
			writeBullets(&b, residualRisks)
		}
		b.WriteString("\n")
	}

	b.WriteString("---\n\n")
	writeNotificationFooter(&b, job.ID, "以上省略原始证据与来源明细，仅用于研究与复盘。")
	return b.String()
}

func formatInstrumentSubject(name, symbol string) string {
	n := strings.TrimSpace(name)
	s := strings.TrimSpace(symbol)
	switch {
	case n != "" && s != "":
		return fmt.Sprintf("%s（%s）", n, s)
	case n != "":
		return n
	default:
		return s
	}
}

func formatRequestContext(req ResearchRequest) string {
	parts := compactNonEmpty(
		notificationPurposeLabel(req.Purpose),
		notificationHorizonLabel(req.Horizon),
	)
	if len(parts) == 0 {
		return ""
	}
	return fmt.Sprintf("**视角**：%s", strings.Join(parts, "·"))
}

func notificationEvidenceLevelLabel(level string) string {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "sufficient":
		return "证据较充分"
	case "limited":
		return "证据有限"
	case "insufficient":
		return "证据不足"
	case "":
		return ""
	default:
		return strings.TrimSpace(level)
	}
}

func notificationShortEvidenceLabel(level string) string {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "sufficient":
		return "较充分"
	case "limited":
		return "有限"
	case "insufficient":
		return "不足"
	case "":
		return "待核实"
	default:
		return strings.TrimSpace(level)
	}
}

func notificationMarketStatusLabel(status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "supported":
		return "盘面对照支持"
	case "mixed":
		return "盘面对照有分歧"
	case "proxy_supported":
		return "行业样本参考"
	case "fundamental_only":
		return "基本面主线"
	case "unverified":
		return "盘面待验证"
	case "":
		return ""
	default:
		return strings.TrimSpace(status)
	}
}

func notificationConditionStatusLabel(status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "pending":
		return "待观察"
	case "met":
		return "已满足"
	case "not_met":
		return "窗口结束未满足"
	case "not_yet":
		return "尚未满足"
	case "unavailable":
		return "数据不足"
	case "manual_review":
		return "需人工核实"
	case "":
		return ""
	default:
		return strings.TrimSpace(status)
	}
}

func notificationConditionWindowLabel(window string) string {
	switch strings.ToLower(strings.TrimSpace(window)) {
	case "next_close":
		return "下一交易日收盘"
	case "next_disclosure":
		return "后续公告披露"
	case "next_5_sessions":
		return "未来5个交易日"
	case "next_10_sessions":
		return "未来10个交易日"
	case "next_20_sessions":
		return "未来20个交易日"
	case "":
		return ""
	default:
		return strings.TrimSpace(window)
	}
}

func formatConditionThreshold(c ResearchCondition, isETF bool) string {
	if c.Threshold == nil {
		return ""
	}
	metric := strings.ToLower(strings.TrimSpace(c.Metric))
	metricLabel := map[string]string{
		"close":        "收盘价",
		"volume_ratio": "5/20日量比",
		"disclosure":   "公告披露",
		"auction":      "集合竞价",
		"opening":      "开盘表现",
	}[metric]
	if metricLabel == "" {
		metricLabel = strings.TrimSpace(c.Metric)
	}
	op := strings.ToLower(strings.TrimSpace(c.Operator))
	opLabel := map[string]string{
		"gte":       "≥",
		"lte":       "≤",
		"gt":        ">",
		"lt":        "<",
		"eq":        "=",
		"confirmed": "确认",
	}[op]
	if opLabel == "" {
		opLabel = strings.TrimSpace(c.Operator)
	}
	val := strconv.FormatFloat(*c.Threshold, 'f', -1, 64)
	suffix := ""
	if metric == "close" {
		val = formatNotificationPrice(*c.Threshold, isETF)
		suffix = " 元"
	}
	return fmt.Sprintf("%s %s %s%s", metricLabel, opLabel, val, suffix)
}

func formatNotificationPrice(price float64, isETF bool) string {
	if isETF {
		return fmt.Sprintf("%.3f", price)
	}
	return fmt.Sprintf("%.2f", price)
}

func notificationDecisionStatusLabel(status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "conditional":
		return "条件化执行"
	case "observe":
		return "继续观察"
	case "no_plan":
		return "暂不制定计划"
	case "actionable":
		return "可按计划执行"
	case "wait":
		return "等待确认"
	case "avoid":
		return "暂回避"
	case "":
		return ""
	default:
		return strings.TrimSpace(status)
	}
}

func notificationBaselineRelationLabel(relation string) string {
	switch strings.ToLower(strings.TrimSpace(relation)) {
	case "agree":
		return "与基线方向一致"
	case "disagree":
		return "与基线存在分歧"
	case "insufficient":
		return "暂不足以比较"
	case "":
		return ""
	default:
		return strings.TrimSpace(relation)
	}
}

func notificationPurposeLabel(purpose string) string {
	switch strings.ToLower(strings.TrimSpace(purpose)) {
	case "observe":
		return "观察"
	case "new_position":
		return "准备新开仓"
	case "existing_position", "holding":
		return "已有持仓"
	default:
		return ""
	}
}

func notificationHorizonLabel(horizon string) string {
	switch strings.ToLower(strings.TrimSpace(horizon)) {
	case "short":
		return "超短"
	case "swing":
		return "波段"
	case "medium":
		return "中期"
	default:
		return ""
	}
}

func notificationAnalysisLevelLabel(level string) string {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "quantitative":
		return "量化速览"
	case "quick":
		return "AI快速研判"
	case "standard":
		return "AI标准研判"
	case "deep":
		return "AI深度研究"
	default:
		return ""
	}
}

func notificationRedFlagSeverityLabel(severity string) string {
	switch strings.ToLower(strings.TrimSpace(severity)) {
	case "high", "critical":
		return "高风险"
	case "medium", "warning":
		return "中风险"
	case "watch":
		return "持续关注"
	case "low", "info":
		return "关注"
	default:
		if s := strings.TrimSpace(severity); s != "" {
			return s
		}
		return "提示"
	}
}

func prefixMetricLabel(prefix, value string) string {
	s := strings.TrimSpace(value)
	if s == "" {
		return ""
	}
	if strings.Contains(s, prefix) || strings.Contains(s, "占比") || strings.Contains(s, "毛利") {
		return s
	}
	return prefix + " " + s
}

func notificationScenarioBandLabel(key string) string {
	switch strings.ToLower(strings.TrimSpace(key)) {
	case "bear", "conservative":
		return "保守情景"
	case "bull", "optimistic":
		return "乐观情景"
	default:
		return "基准情景"
	}
}

func humanizeNotificationProse(text string, condRefByID map[string]string) string {
	out := strings.TrimSpace(text)
	if out == "" {
		return ""
	}
	for _, rw := range notificationFieldRewrites {
		out = rw.pattern.ReplaceAllString(out, rw.chinese)
	}
	if len(condRefByID) > 0 {
		// Apply twice to handle adjacent matches sharing a boundary character (e.g. "c1、c2").
		for range 2 {
			out = notificationCondIDPattern.ReplaceAllStringFunc(out, func(match string) string {
				parts := notificationCondIDPattern.FindStringSubmatch(match)
				if len(parts) != 4 {
					return match
				}
				if label, ok := condRefByID[parts[2]]; ok {
					return parts[1] + label + parts[3]
				}
				return match
			})
		}
	}
	return out
}

func cleanClaims(values []ResearchClaim, clean func(string) string) []string {
	out := make([]string, 0, len(values))
	for _, v := range values {
		if text := clean(v.Text); text != "" {
			out = append(out, text)
		}
	}
	return dedupeNonEmpty(out)
}

func writeBulletField(b *strings.Builder, label, value string) {
	if strings.TrimSpace(value) != "" {
		fmt.Fprintf(b, "- **%s**：%s\n", label, strings.TrimSpace(value))
	}
}

func writeBullets(b *strings.Builder, items []string) {
	for _, item := range items {
		if s := strings.TrimSpace(item); s != "" {
			fmt.Fprintf(b, "- %s\n", s)
		}
	}
}

func writeNotificationFooter(b *strings.Builder, jobID, note string) {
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

func compactNonEmpty(values ...string) []string {
	out := make([]string, 0, len(values))
	for _, v := range values {
		if s := strings.TrimSpace(v); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func normalizeDedupKey(value string) string {
	s := strings.TrimSpace(value)
	s = strings.TrimRight(s, "。；;，,")
	return s
}

func dedupeNonEmpty(items []string) []string {
	seen := make(map[string]bool, len(items))
	out := make([]string, 0, len(items))
	for _, item := range items {
		s := strings.TrimSpace(item)
		key := normalizeDedupKey(s)
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, s)
	}
	return out
}

func filterUnseen(items []string, seen map[string]bool) []string {
	out := make([]string, 0, len(items))
	for _, item := range items {
		key := normalizeDedupKey(item)
		if key == "" || seen[key] {
			continue
		}
		out = append(out, item)
	}
	return out
}
