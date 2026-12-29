package stockanalysis

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"easy-stock/backend/internal/foundation"
)

func validateResearch(result *ResearchSynthesis, snapshot ResearchSnapshot) ([]string, error) {
	sources := map[string]ResearchSource{}
	anchors := map[string]PriceAnchor{}
	for _, source := range snapshot.Sources {
		sources[source.ID] = source
	}
	for _, anchor := range snapshot.Anchors {
		anchors[anchor.ID] = anchor
	}
	notes := []string{"已校验来源编号、引文和数字结构；语义解释仍属于AI判断，并非完整事实认证"}
	if repaired := repairResearchSourceIDs(result, sources, snapshot.Anchors); len(repaired) > 0 {
		notes = append(notes, repaired...)
	}
	if softenUnsupportedAttribution(result, sources) {
		notes = append(notes, "未提供直接资金流或板块因果证据，已将题材/资金归因降为待验证假设")
	}
	validateClaim := func(claim *ResearchClaim) error {
		claim.Text = truncateExactText(claim.Text, 560)
		if strings.TrimSpace(claim.Text) == "" {
			return fmt.Errorf("claim缺少text")
		}
		claim.SourceIDs = uniqueStrings(claim.SourceIDs, 6)
		if len(claim.SourceIDs) == 0 {
			return fmt.Errorf("claim缺少来源：%s", claim.Text)
		}
		switch claim.Kind {
		case "fact", "opinion", "inference":
		default:
			claim.Kind = "inference"
		}
		quoteMatches := claim.Quote == ""
		hasFactualSource := false
		for _, id := range claim.SourceIDs {
			source, ok := sources[id]
			if !ok {
				return fmt.Errorf("不存在的来源编号：%s", id)
			}
			if claim.Quote != "" && strings.Contains(source.Content, claim.Quote) {
				quoteMatches = true
			}
			hasFactualSource = hasFactualSource || researchSourceCanSupportFact(source)
		}
		// A secondary opinion must not erase a fact also supported by a usable
		// disclosure or report. Classification is independent of citation order.
		if claim.Kind == "fact" && !hasFactualSource {
			claim.Kind = "inference"
			notes = append(notes, "仅有观点、标题或出处不完整的材料，事实陈述按待核实推断处理")
		}
		if !quoteMatches {
			return fmt.Errorf("引文未匹配原文：%s", claim.Quote)
		}
		if containsAnyFold(claim.Text, "保证收益", "稳赚", "必然涨停", "必涨", "无风险套利") {
			return fmt.Errorf("不允许确定性收益承诺")
		}
		return nil
	}
	if strings.TrimSpace(result.Headline) == "" {
		return notes, fmt.Errorf("缺少headline")
	}
	if err := validateClaim(&result.Thesis); err != nil {
		return notes, err
	}
	notes = append(notes, normalizeTradingLogic(result.TradingLogic, snapshot, validateClaim)...)
	notes = append(notes, normalizeValuationAndRedFlags(result, sources)...)
	for _, claims := range []*[]ResearchClaim{&result.Support, &result.Counter, &result.Alternatives} {
		if len(*claims) > 5 {
			*claims = (*claims)[:5]
		}
		for i := range *claims {
			if err := validateClaim(&(*claims)[i]); err != nil {
				return notes, err
			}
		}
		if *claims == nil {
			*claims = []ResearchClaim{}
		}
	}
	result.Headline = truncateExactText(result.Headline, 80)
	result.MainConflict = truncateExactText(result.MainConflict, 260)
	result.BaselineReason = truncateExactText(result.BaselineReason, 260)
	switch result.BaselineRelation {
	case "agree", "disagree", "insufficient":
	default:
		result.BaselineRelation = "insufficient"
	}
	switch result.EvidenceLevel {
	case "sufficient", "limited", "insufficient":
	default:
		result.EvidenceLevel = "limited"
		result.EvidenceReasons = append(result.EvidenceReasons, "模型未返回有效的证据充分度，暂按有限处理")
	}
	if len(result.Support) == 0 {
		result.EvidenceLevel = "insufficient"
		result.EvidenceReasons = append(result.EvidenceReasons, "没有有效支持依据，尚不足以支撑核心判断")
	}
	if result.EvidenceLevel == "sufficient" {
		// Check evidence availability, not an arbitrary two-claim quota. The
		// model assesses whether the content supports this scoped judgment;
		// traceable reporting is not automatically a verified company disclosure.
		usableThesis := researchClaimHasUsableEvidence(result.Thesis, sources)
		usableSupport := false
		for _, claim := range result.Support {
			usableSupport = usableSupport || researchClaimHasUsableEvidence(claim, sources)
		}
		if !usableThesis || !usableSupport {
			result.EvidenceLevel = "limited"
			result.EvidenceReasons = append(result.EvidenceReasons, "核心判断或支持依据仅有观点、标题或出处不完整的第三方摘要，缺少可检查的事实内容")
			notes = append(notes, "核心判断存在具体来源缺口，证据充分度按有限处理；不代表相关消息为假")
		}
		coreSourceIDs := append([]string{}, result.Thesis.SourceIDs...)
		for _, claim := range result.Support {
			coreSourceIDs = append(coreSourceIDs, claim.SourceIDs...)
		}
		for _, id := range coreSourceIDs {
			if id != "f-financial" {
				continue
			}
			if reason := financialConflictReason(sources[id]); reason != "" {
				result.EvidenceLevel = "limited"
				result.EvidenceReasons = append(result.EvidenceReasons, reason)
				break
			}
		}
	}
	materialModelLimitations, modelDisclosures := partitionResearchLimitations(result.Limitations)
	materialSnapshotLimitations, snapshotDisclosures := partitionResearchLimitations(snapshot.Limitations)
	result.Limitations = uniqueStrings(append(materialSnapshotLimitations, materialModelLimitations...), 16)
	result.StandardDisclosures = uniqueStrings(append(append(append([]string{}, snapshot.StandardDisclosures...), snapshotDisclosures...), modelDisclosures...), 12)
	if len(result.Counter) == 0 {
		result.StandardDisclosures = uniqueStrings(append(result.StandardDisclosures, "尚未取得直接反证，不表示不存在反对理由"), 12)
	}
	if result.EvidenceLevel != "sufficient" {
		result.EvidenceReasons = uniqueStrings(append(result.EvidenceReasons, result.Limitations...), 4)
		if len(result.EvidenceReasons) == 0 && result.MainConflict != "" {
			result.EvidenceReasons = []string{result.MainConflict}
		}
	} else {
		result.EvidenceReasons = nil
	}
	conditionIDs := map[string]bool{}
	if len(result.Conditions) > 6 {
		result.Conditions = result.Conditions[:6]
	}
	for i := range result.Conditions {
		condition := &result.Conditions[i]
		if condition.ID == "" || conditionIDs[condition.ID] {
			return notes, fmt.Errorf("condition编号缺失或重复")
		}
		conditionIDs[condition.ID] = true
		condition.Status = "pending"
		condition.Text = truncateExactText(condition.Text, 220)
		if normalized, ok := normalizeResearchConditionOperator(condition.Operator); ok && normalized != condition.Operator {
			condition.Operator = normalized
			notes = append(notes, "已将交易条件中的同义比较词规范为协议枚举")
		}
		for _, id := range condition.SourceIDs {
			if _, ok := sources[id]; !ok {
				return notes, fmt.Errorf("条件引用了未知来源%s", id)
			}
		}
		if condition.Text == "" {
			return notes, fmt.Errorf("条件缺少观察描述")
		}
		switch condition.Window {
		case "next_close", "next_5_sessions", "next_disclosure":
		default:
			condition.Window = "next_5_sessions"
		}
		switch condition.Metric {
		case "close":
			anchor, ok := anchors[condition.AnchorID]
			if !ok {
				return notes, fmt.Errorf("价格条件引用了未知anchor_id %s", condition.AnchorID)
			}
			value := anchor.Price
			condition.Threshold = &value
			condition.SourceIDs = uniqueStrings(append(condition.SourceIDs, anchor.SourceID), 6)
			if condition.Operator != "gte" && condition.Operator != "lte" {
				return notes, fmt.Errorf("价格条件只允许gte/lte，收到%q", condition.Operator)
			}
			comparison := "不低于"
			if condition.Operator == "lte" {
				comparison = "不高于"
			}
			precision := 2
			if snapshot.InstrumentType == "etf" {
				precision = 3
			}
			condition.Text = fmt.Sprintf("收盘价%s%.*f元（%s）", comparison, precision, value, anchor.Label)
			if condition.Window == "next_disclosure" {
				return notes, fmt.Errorf("价格条件必须指定交易日窗口")
			}
		case "volume_ratio":
			if condition.Threshold == nil || !finite(*condition.Threshold) || *condition.Threshold < .2 || *condition.Threshold > 10 {
				return notes, fmt.Errorf("量比条件阈值不合法")
			}
			if condition.Operator != "gte" && condition.Operator != "lte" {
				return notes, fmt.Errorf("量比条件只允许gte/lte，收到%q", condition.Operator)
			}
			condition.SourceIDs = uniqueStrings(append(condition.SourceIDs, "m-price"), 6)
			if condition.Window == "next_disclosure" {
				return notes, fmt.Errorf("成交量条件必须指定交易日窗口")
			}
			notes = append(notes, "量比阈值为研究假设，并非已回测交易规则")
		case "disclosure", "auction", "opening":
			condition.Threshold = nil
			condition.AnchorID = ""
			condition.Operator = "confirmed"
		default:
			return notes, fmt.Errorf("不支持的观察指标%s", condition.Metric)
		}
	}
	if result.Conditions == nil {
		result.Conditions = []ResearchCondition{}
	}
	result.InvalidationIDs = uniqueStrings(result.InvalidationIDs, 6)
	for _, id := range result.InvalidationIDs {
		if !conditionIDs[id] {
			return notes, fmt.Errorf("失效条件编号不存在：%s", id)
		}
	}
	keys := map[string]bool{}
	for i := range result.Scenarios {
		scenario := &result.Scenarios[i]
		if (scenario.Key != "strong" && scenario.Key != "base" && scenario.Key != "weak") || keys[scenario.Key] {
			return notes, fmt.Errorf("情景key重复或无效")
		}
		keys[scenario.Key] = true
		for _, id := range scenario.ConditionIDs {
			if !conditionIDs[id] {
				return notes, fmt.Errorf("情景引用未知条件%s", id)
			}
		}
		scenario.Description = truncateExactText(scenario.Description, 260)
		scenario.Response = truncateExactText(scenario.Response, 220)
	}
	if result.Scenarios == nil {
		result.Scenarios = []ResearchScenario{}
	}
	decision := &result.Decision
	originalStatus := decision.Status
	decision.Blockers = nil // These are computed by validation, never trusted from the model.
	decision.ExecutionPrerequisites = nil
	switch decision.Status {
	case "observe", "conditional", "no_plan":
	default:
		decision.Status = "no_plan"
	}
	if decision.Mode != "short_term" {
		decision.Mode = "non_short"
	}
	if result.EvidenceLevel == "insufficient" || len(result.InvalidationIDs) == 0 {
		decision.Status = "no_plan"
		if result.EvidenceLevel == "insufficient" {
			decision.Blockers = append(decision.Blockers, "核心判断证据不足："+strings.Join(result.EvidenceReasons, "；"))
		}
		if len(result.InvalidationIDs) == 0 {
			decision.Blockers = append(decision.Blockers, "缺少可验证的核心判断失效条件")
		}
	}
	if len(snapshot.DailyBars) < 20 && decision.Status == "conditional" {
		decision.Status = "no_plan"
		decision.Blockers = append(decision.Blockers, "历史日线不足20个样本，不能生成趋势交易计划")
	}
	if researchPricesStale(snapshot) {
		decision.Status = "no_plan"
		decision.Blockers = append(decision.Blockers, researchPriceFreshnessReason(snapshot))
	}
	if decision.NewPosition == "" || decision.ExistingPosition == "" || decision.Reason == "" {
		return notes, fmt.Errorf("必须分别说明新仓、已有仓位和计划依据")
	}
	decision.NewPosition = truncateExactText(decision.NewPosition, 260)
	decision.ExistingPosition = truncateExactText(decision.ExistingPosition, 260)
	decision.Reason = truncateExactText(decision.Reason, 300)
	if decision.Status != "conditional" || decision.Mode == "short_term" {
		decision.PricePlan = nil
	}
	if p := decision.PricePlan; p != nil && p.EntryAnchor == "" && p.StopAnchor == "" && p.TargetAnchor == "" && strings.TrimSpace(p.Reason) == "" && len(p.SourceIDs) == 0 {
		decision.PricePlan = nil
	}
	if decision.PricePlan != nil {
		problem := validateAnchoredPlan(*decision.PricePlan, snapshot)
		if problem != "" {
			notes = append(notes, problem)
			decision.PricePlan = nil
			decision.Status = "no_plan"
			decision.Blockers = append(decision.Blockers, "价格依据校验未通过："+problem)
			decision.NewPosition = "暂不形成新仓计划，等待补充依据"
			decision.ExistingPosition = "价格方案未通过校验，不沿用其持有或止损结论；需重新核实已有仓位风险"
		}
	}
	if decision.Status == "no_plan" {
		decision.PricePlan = nil
		if len(decision.Blockers) > 0 {
			decision.Reason = truncateExactText(strings.Join(decision.Blockers, "；"), 500)
			notes = append(notes, decision.Blockers...)
		}
		if originalStatus != "no_plan" || len(decision.Blockers) > 0 {
			decision.ExistingPosition = "暂不沿用原计划的加仓、持有或止损判断；需要补齐资料后重新评估已有仓位风险"
		}
		decision.NewPosition = "暂不形成新仓计划；" + decision.Reason
	}
	return uniqueStrings(notes, 12), nil
}

func researchSourceCanSupportFact(s ResearchSource) bool {
	return s.Kind == "fund_profile" || s.Kind == "fund_data" || s.Kind == "disclosure" || s.Kind == "company_profile" || s.Kind == "calculation" ||
		(s.Kind == "announcement" && ResearchSourceHasBody(s)) || researchNewsTraceable(s)
}

func researchClaimHasUsableEvidence(claim ResearchClaim, sources map[string]ResearchSource) bool {
	if claim.Kind == "opinion" {
		return false
	}
	for _, id := range claim.SourceIDs {
		if researchSourceCanSupportFact(sources[id]) {
			return true
		}
	}
	return false
}

// sourceIDRepairAliases maps price-anchor ids (etf-close) and the anchors
// array name to the frozen source they identify. It only aliases a source that
// exists in this snapshot; "anchors" is aliased only when every anchor shares
// the same source.
func sourceIDRepairAliases(anchors []PriceAnchor, sources map[string]ResearchSource) map[string]string {
	aliases := map[string]string{}
	unique := ""
	for _, anchor := range anchors {
		if anchor.ID == "" || anchor.SourceID == "" {
			continue
		}
		if _, ok := sources[anchor.SourceID]; !ok {
			continue
		}
		aliases[anchor.ID] = anchor.SourceID
		if unique == "" {
			unique = anchor.SourceID
		} else if unique != anchor.SourceID {
			unique = "-"
		}
	}
	if unique != "" && unique != "-" {
		aliases["anchors"] = unique
	}
	return aliases
}

func repairSourceID(id string, sources map[string]ResearchSource, aliases map[string]string) (string, bool) {
	if _, ok := sources[id]; ok {
		return "", false
	}
	if alias, ok := aliases[id]; ok {
		return alias, true
	}
	if repaired, ok := repairNoticeSourceID(id, sources); ok {
		return repaired, true
	}
	if repaired, ok := repairOneEditSourceID(id, sources, "e-notice-"); ok {
		return repaired, true
	}
	if repaired, ok := repairOneEditSourceID(id, sources, "s-"); ok {
		return repaired, true
	}
	return "", false
}

// Models occasionally drop or alter one character while copying a long source
// id into JSON. Repair only a unique one-edit match for generated sources;
// ambiguous or unrelated ids remain validation errors.
func repairResearchSourceIDs(result *ResearchSynthesis, sources map[string]ResearchSource, anchors []PriceAnchor) []string {
	repairs := map[string]string{}
	aliases := sourceIDRepairAliases(anchors, sources)
	repairIDs := func(ids *[]string) {
		for index, id := range *ids {
			if repaired, ok := repairSourceID(id, sources, aliases); ok {
				(*ids)[index] = repaired
				repairs[id] = repaired
			}
		}
	}
	repairClaim := func(claim *ResearchClaim) { repairIDs(&claim.SourceIDs) }
	repairClaim(&result.Thesis)
	if logic := result.TradingLogic; logic != nil {
		if logic.Business != nil {
			repairClaim(logic.Business)
		}
		for _, items := range [][]ResearchLogicItem{logic.Mainlines, logic.Secondary} {
			for i := range items {
				repairClaim(&items[i].Explanation)
				if items[i].MarketEvidence != nil {
					repairClaim(items[i].MarketEvidence)
				}
			}
		}
		for i := range logic.Catalysts {
			repairClaim(&logic.Catalysts[i])
		}
	}
	for index := range result.Support {
		repairClaim(&result.Support[index])
	}
	for index := range result.Counter {
		repairClaim(&result.Counter[index])
	}
	for index := range result.Alternatives {
		repairClaim(&result.Alternatives[index])
	}
	for index := range result.Conditions {
		repairIDs(&result.Conditions[index].SourceIDs)
	}
	if result.Valuation != nil {
		repairIDs(&result.Valuation.SourceIDs)
		for i := range result.Valuation.Segments {
			repairIDs(&result.Valuation.Segments[i].SourceIDs)
		}
		for i := range result.Valuation.ScenarioBands {
			repairIDs(&result.Valuation.ScenarioBands[i].SourceIDs)
		}
	}
	for i := range result.RedFlags {
		repairIDs(&result.RedFlags[i].SourceIDs)
	}
	if result.Decision.PricePlan != nil {
		repairIDs(&result.Decision.PricePlan.SourceIDs)
	}
	if len(repairs) == 0 {
		return nil
	}
	keys := make([]string, 0, len(repairs))
	for id := range repairs {
		keys = append(keys, id)
	}
	sort.Strings(keys)
	notes := make([]string, 0, len(keys))
	for _, id := range keys {
		notes = append(notes, fmt.Sprintf("已将模型近似来源编号%s纠正为%s", id, repairs[id]))
	}
	return notes
}

func repairOneEditSourceID(id string, sources map[string]ResearchSource, prefix string) (string, bool) {
	if _, ok := sources[id]; ok || !strings.HasPrefix(id, prefix) {
		return "", false
	}
	matches := []string{}
	for candidate := range sources {
		if sourceIDWithinOneEditAfterPrefix(id, candidate, prefix) {
			matches = append(matches, candidate)
		}
	}
	if len(matches) == 1 {
		return matches[0], true
	}
	return "", false
}

// repairNoticeSourceID accepts a wrong content-status suffix for the same
// frozen announcement id when exactly one suffix variant exists.
func repairNoticeSourceID(id string, sources map[string]ResearchSource) (string, bool) {
	if !strings.HasPrefix(id, "e-notice-") {
		return "", false
	}
	base := noticeSourceBase(id)
	match := ""
	for candidate := range sources {
		if !strings.HasPrefix(candidate, "e-notice-") || noticeSourceBase(candidate) != base {
			continue
		}
		if match != "" && match != candidate {
			return "", false
		}
		match = candidate
	}
	if match == "" {
		return "", false
	}
	return match, true
}

func noticeSourceBase(id string) string {
	for _, suffix := range []string{"-fulltext", "-excerpt", "-title_only"} {
		if strings.HasSuffix(id, suffix) {
			return strings.TrimSuffix(id, suffix)
		}
	}
	return id
}

func sourceIDWithinOneEdit(a, b string) bool {
	return sourceIDWithinOneEditAfterPrefix(a, b, "s-")
}

func sourceIDWithinOneEditAfterPrefix(a, b, prefix string) bool {
	if a == b {
		return true
	}
	if prefix == "" || !strings.HasPrefix(a, prefix) || !strings.HasPrefix(b, prefix) {
		return false
	}
	a, b = a[len(prefix):], b[len(prefix):]
	if len(a) > len(b)+1 || len(b) > len(a)+1 {
		return false
	}
	if len(a) == len(b) {
		differences := 0
		for index := range a {
			if a[index] != b[index] {
				differences++
				if differences > 1 {
					return false
				}
			}
		}
		return differences == 1
	}
	if len(a) > len(b) {
		a, b = b, a
	}
	shortIndex, longIndex := 0, 0
	differences := 0
	for shortIndex < len(a) && longIndex < len(b) {
		if a[shortIndex] == b[longIndex] {
			shortIndex++
			longIndex++
			continue
		}
		differences++
		if differences > 1 {
			return false
		}
		longIndex++
	}
	return true
}

func normalizeResearchConditionOperator(operator string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(operator)) {
	case "gte", "ge", ">=", "≥", "at_least", "greater_than_or_equal", "不低于", "至少", "大于等于":
		return "gte", true
	case "lte", "le", "<=", "≤", "at_most", "less_than_or_equal", "不高于", "至多", "小于等于":
		return "lte", true
	default:
		return operator, false
	}
}

// Price and volume evidence can show movement, but cannot identify who caused
// it. Keep generated reports from turning a correlation into a causal claim.
func softenUnsupportedAttribution(result *ResearchSynthesis, sources map[string]ResearchSource) bool {
	directCapitalEvidence := false
	for _, source := range sources {
		if source.Kind == "fund_flow" || source.Kind == "capital_flow" || source.Kind == "lhb" {
			directCapitalEvidence = true
			break
		}
	}
	if directCapitalEvidence {
		return false
	}
	rewrite := func(value *string) bool {
		before := *value
		if containsAnyFold(before, "缺少资金", "缺乏资金", "没有资金", "缺少增量资金", "缺乏增量资金", "没有增量资金", "不能证明", "无法确认", "未经证实", "待验证假设") {
			return false
		}
		for _, pair := range [][2]string{
			{"更可能由题材预期与资金驱动", "题材预期与资金行为仅为待验证假设，驱动来源无法确认"},
			{"题材资金脉冲", "题材与资金行为的待验证假设"},
			{"资金驱动", "资金行为假设"},
			{"资金动能强", "价格动能较强"},
			{"增量资金", "增量资金的未证实假设"},
			{"资金性质", "成交与持仓结构性质"},
		} {
			*value = strings.ReplaceAll(*value, pair[0], pair[1])
		}
		return before != *value
	}
	changed := false
	for _, text := range []*string{&result.Headline, &result.MainConflict, &result.BaselineReason} {
		changed = rewrite(text) || changed
	}
	for _, claim := range []*ResearchClaim{&result.Thesis} {
		if rewrite(&claim.Text) {
			claim.Kind = "inference"
			changed = true
		}
	}
	for _, claims := range [][]ResearchClaim{result.Support, result.Counter, result.Alternatives} {
		for index := range claims {
			if rewrite(&claims[index].Text) {
				claims[index].Kind = "inference"
				changed = true
			}
		}
	}
	if logic := result.TradingLogic; logic != nil {
		claims := append([]ResearchClaim{}, logic.Catalysts...)
		if logic.Business != nil {
			if rewrite(&logic.Business.Text) {
				logic.Business.Kind = "inference"
				changed = true
			}
		}
		for _, items := range [][]ResearchLogicItem{logic.Mainlines, logic.Secondary} {
			for i := range items {
				changed = rewrite(&items[i].Explanation.Text) || changed
				if items[i].MarketEvidence != nil {
					changed = rewrite(&items[i].MarketEvidence.Text) || changed
				}
			}
		}
		for i := range claims {
			if rewrite(&claims[i].Text) {
				claims[i].Kind = "inference"
				changed = true
			}
		}
		logic.Catalysts = claims
	}
	changed = rewrite(&result.Decision.NewPosition) || changed
	changed = rewrite(&result.Decision.ExistingPosition) || changed
	changed = rewrite(&result.Decision.Reason) || changed
	for index := range result.Conditions {
		changed = rewrite(&result.Conditions[index].Text) || changed
	}
	for index := range result.Scenarios {
		changed = rewrite(&result.Scenarios[index].Description) || changed
		changed = rewrite(&result.Scenarios[index].Response) || changed
	}
	return changed
}

func researchPricesStale(snapshot ResearchSnapshot) bool {
	if len(snapshot.DailyBars) == 0 {
		return true
	}
	lag, valid := foundation.SymbolSessionLag(snapshot.Symbol, snapshot.DailyBars[len(snapshot.DailyBars)-1].Date, snapshot.CutoffAt)
	return !valid || lag > 5
}

func researchPriceFreshnessReason(snapshot ResearchSnapshot) string {
	if len(snapshot.DailyBars) == 0 {
		return "缺少日线行情，不能形成交易计划"
	}
	date := snapshot.DailyBars[len(snapshot.DailyBars)-1].Date
	_, valid := foundation.SymbolSessionLag(snapshot.Symbol, date, snapshot.CutoffAt)
	if !valid {
		return "日线日期无效或晚于分析时点，不能形成交易计划"
	}
	return fmt.Sprintf("日线截至%s，落后最近已完成交易日%s超过5个交易日（不计休市日），需更新行情后制定交易计划", date, foundation.LatestCompletedSymbolSession(snapshot.Symbol, snapshot.CutoffAt).Format("2006-01-02"))
}

// A quantitative snapshot is useful while AI runs, but is not a completed plan.
func QuantitativeOnly(analysis Analysis) Analysis {
	analysis.ResearchReport = nil
	if analysis.InstrumentType == "etf" {
		analysis.Conclusion = Conclusion{Headline: "ETF资料快照 · 尚无AI研究结论", Summary: "已整理ETF投资方向、可用指数或板块走势及基金资料，等待形成AI研究判断", Source: "etf-facts"}
		return analysis
	}
	analysis.Conclusion = Conclusion{Headline: "量化快照 · 尚无AI研究结论", Summary: "已采集历史量价与公司资料；规则评分仅作为研究基线，不构成已完成的AI判断", Action: "等待研究完成或补齐缺失资料", Source: "quantitative-baseline"}
	analysis.ActionPlan = ActionPlan{DecisionMode: "non_short", DecisionLabel: "仅量化快照", PricingSource: "none", CurrentAction: "尚未形成经过证据校验的交易计划"}
	risk := &analysis.RiskControl
	risk.EntryReference, risk.StopPrice, risk.StopPercent = 0, 0, 0
	risk.TakeProfitFirst, risk.TakeProfitSecond, risk.RiskReward = 0, 0, 0
	risk.ExistingPositionStopPrice, risk.ExistingPositionStopPercent = 0, 0
	risk.SuggestedPositionMin, risk.SuggestedPositionMax, risk.SingleTradeRisk = 0, 0, 0
	risk.Rules = []string{"AI研究未完成，不生成静态交易价格或股数"}
	analysis.NextDay = NextDayPlan{Bias: "尚未研究", Expectation: "尚无经过证据核对的未来情景", Scenarios: []NextDayScenario{}, Levels: []PriceLevel{}}
	return analysis
}

func validateAnchoredPlan(plan AnchoredPricePlan, snapshot ResearchSnapshot) string {
	if len(snapshot.DailyBars) < 20 {
		return "历史样本不足20日"
	}
	last := snapshot.DailyBars[len(snapshot.DailyBars)-1]
	if researchPricesStale(snapshot) {
		return "日线时效不足"
	}
	anchors := map[string]PriceAnchor{}
	for _, anchor := range snapshot.Anchors {
		anchors[anchor.ID] = anchor
	}
	entry, ok := anchors[plan.EntryAnchor]
	if !ok {
		return "介入参考位不存在"
	}
	stop, ok := anchors[plan.StopAnchor]
	if !ok {
		return "失效参考位不存在"
	}
	if entry.Price <= stop.Price || (entry.Price-stop.Price)/entry.Price > .2 {
		return "参考位顺序错误或计划止损距离超过20%"
	}
	current := firstPositive(snapshot.Quote.Price, last.Close)
	if current <= 0 || math.Abs(entry.Price/current-1) > .3 {
		return "参考价偏离当前价格超过30%"
	}
	if plan.TargetAnchor != "" {
		target, ok := anchors[plan.TargetAnchor]
		if !ok || target.Price <= entry.Price || target.Price <= current {
			return "目标缺少有效上方空间，不自动抬高目标"
		}
	}
	if strings.TrimSpace(plan.Reason) == "" || len(plan.SourceIDs) == 0 {
		return "价格计划缺少依据与来源"
	}
	sources := map[string]bool{}
	for _, source := range snapshot.Sources {
		sources[source.ID] = true
	}
	for _, id := range plan.SourceIDs {
		if !sources[id] {
			return "价格计划引用未知来源"
		}
	}
	return ""
}

func actionPlanHorizonLabel(horizon string) string {
	switch strings.ToLower(strings.TrimSpace(horizon)) {
	case "short":
		return "超短 / 1—3个交易日"
	case "swing":
		return "波段周期"
	case "medium":
		return "中期趋势"
	default:
		if strings.TrimSpace(horizon) != "" {
			return strings.TrimSpace(horizon)
		}
		return "波段 / 中期趋势"
	}
}

func ApplyResearch(analysis *Analysis, report *ResearchReport, snapshot ResearchSnapshot) {
	analysis.ResearchReport = report
	analysis.SnapshotID = snapshot.ID
	if analysis.InstrumentType == "etf" {
		action := report.Decision.NewPosition
		if report.Request.Purpose == "holding" {
			action = report.Decision.ExistingPosition
		}
		analysis.Conclusion = Conclusion{Headline: report.Headline, Summary: report.Thesis.Text, Action: action, MainRisk: strings.Join(report.Limitations, "；"), Source: "etf-research"}
		analysis.Risks = claimTexts(report.Counter)
		analysis.AI = AISynthesisStatus{Status: "ready", Model: report.Model, Message: fmt.Sprintf("ETF研究完成 · 已核验 %d 份证据来源", len(report.Sources))}
		return
	}
	analysis.Scorecard = snapshot.Baseline
	decision := report.Decision
	mainRisk := "仍有未取得或未验证的风险资料"
	if len(report.Counter) > 0 {
		mainRisk = report.Counter[0].Text
	}
	conditions := map[string]ResearchCondition{}
	checks := []string{}
	for _, c := range report.Conditions {
		conditions[c.ID] = c
		checks = append(checks, c.Text)
	}
	invalidations := []string{}
	for _, id := range report.InvalidationIDs {
		invalidations = append(invalidations, conditions[id].Text)
	}
	if len(invalidations) > 0 {
		mainRisk = invalidations[0]
	}
	currentAction := decision.NewPosition
	if report.Request.Purpose == "holding" {
		currentAction = decision.ExistingPosition
	}
	analysis.Conclusion = Conclusion{Headline: report.Headline, Summary: report.Thesis.Text, Action: currentAction, BestPath: strings.Join(checks, "；"), MainRisk: mainRisk, Source: "hermes-research"}
	analysis.Risks = uniqueStrings(append(invalidations, claimTexts(report.Counter)...), 8)
	if len(analysis.Risks) == 0 {
		analysis.Risks = []string{"证据未排除潜在风险，不能把缺少反证当作安全"}
	}
	label := "条件化研究"
	if decision.Status == "no_plan" {
		label = "暂不形成交易计划"
	} else if decision.Status == "observe" {
		label = "观察与核实"
	}
	analysis.ActionPlan = ActionPlan{DecisionMode: decision.Mode, DecisionLabel: label, Horizon: actionPlanHorizonLabel(decision.Horizon), Rationale: decision.Reason, PricingSource: "none", CurrentAction: currentAction,
		EntryConditions: checks, HoldConditions: []string{decision.ExistingPosition}, AvoidConditions: invalidations, Invalidation: strings.Join(invalidations, "；"), PositionHint: "仅为研究条件，未指定账户仓位"}
	risk := analysis.RiskControl
	maxPosition, maxTradeRisk := risk.SuggestedPositionMax, risk.SingleTradeRisk
	risk.EntryReference = 0
	risk.StopPrice = 0
	risk.StopPercent = 0
	risk.TakeProfitFirst = 0
	risk.TakeProfitSecond = 0
	risk.RiskReward = 0
	risk.ExistingPositionStopPrice = 0
	risk.ExistingPositionStopPercent = 0
	risk.SuggestedPositionMin = 0
	risk.SuggestedPositionMax = 0
	risk.SingleTradeRisk = 0
	risk.Rules = []string{"没有经过校验的静态价格计划时，不计算买入股数或隐含目标"}
	if plan := decision.PricePlan; plan != nil {
		anchors := map[string]PriceAnchor{}
		for _, a := range snapshot.Anchors {
			anchors[a.ID] = a
		}
		entry, stop := anchors[plan.EntryAnchor], anchors[plan.StopAnchor]
		analysis.ActionPlan.PricingSource = "validated-anchors"
		analysis.ActionPlan.Entry = ActionPriceZone{Label: "条件介入参考", PriceLow: entry.Price, PriceHigh: entry.Price, PriceText: formatActionPriceRange(entry.Price, entry.Price), Reason: plan.Reason, Action: decision.NewPosition}
		analysis.ActionPlan.StopLoss = ActionPriceZone{Label: "结构失效参考", PriceHigh: stop.Price, PriceText: fmt.Sprintf("≤ %.2f 元", stop.Price), Reason: stop.Label, Action: strings.Join(invalidations, "；")}
		analysis.ActionPlan.Hold = ActionPriceZone{Label: "已有仓位观察", PriceLow: stop.Price, PriceHigh: entry.Price, PriceText: fmt.Sprintf("高于 %.2f 元仍需核实其他条件", stop.Price), Reason: fmt.Sprintf("以%s（%.2f 元）为结构失效参考，跌破前结合基本面与披露条件继续观察", stop.Label, stop.Price), Action: decision.ExistingPosition}
		risk.EntryReference = entry.Price
		risk.StopPrice = stop.Price
		risk.StopPercent = round2((entry.Price - stop.Price) / entry.Price * 100)
		if plan.TargetAnchor != "" {
			target := anchors[plan.TargetAnchor]
			analysis.ActionPlan.TakeProfit = ActionPriceZone{Label: "技术压力参考", PriceLow: target.Price, PriceHigh: target.Price, PriceText: formatActionPriceRange(target.Price, target.Price), Reason: target.Label + "（历史K线技术位，非基本面估值目标）", Action: "到达后结合量能与估值情景重新评估，不等同于目标价或必然达到"}
			risk.TakeProfitFirst = target.Price
			risk.TakeProfitSecond = target.Price
			risk.RiskReward = round2((target.Price - entry.Price) / (entry.Price - stop.Price))
		}
		risk = finalizeRiskControl(risk, analysis.Profile, analysis.Trend, analysis.ShortTerm, analysis.Market)
		if maxPosition > 0 {
			risk.SuggestedPositionMax = min(risk.SuggestedPositionMax, maxPosition)
			risk.SuggestedPositionMin = min(risk.SuggestedPositionMin, risk.SuggestedPositionMax)
		}
		if maxTradeRisk > 0 {
			risk.SingleTradeRisk = math.Min(risk.SingleTradeRisk, maxTradeRisk)
		}
	}
	analysis.RiskControl = risk
	analysis.NextDay = NextDayPlan{Bias: "条件情景", Expectation: report.Thesis.Text, Levels: []PriceLevel{}, Scenarios: []NextDayScenario{}, PreOpenChecks: checks, OpeningChecks: []string{}, IntradayChecks: []string{}, CloseChecks: invalidations}
	for _, scenario := range report.Scenarios {
		triggers := []string{}
		for _, id := range scenario.ConditionIDs {
			triggers = append(triggers, conditions[id].Text)
		}
		analysis.NextDay.Scenarios = append(analysis.NextDay.Scenarios, NextDayScenario{Key: scenario.Key, Name: scenario.Name, Priority: "条件情景，非概率预测", Trigger: scenario.Description, Confirmation: strings.Join(triggers, "；"), Action: scenario.Response, Invalidation: strings.Join(invalidations, "；")})
	}
	analysis.AI = AISynthesisStatus{Status: "ready", Model: report.Model, Message: fmt.Sprintf("AI研究完成 · 已核验 %d 份证据来源", len(report.Sources))}
	analysis.GeneratedAt = report.GeneratedAt
}

// IsStandardResearchDisclosure reports whether a limitation line is an
// always-true research methodology disclosure rather than a run-specific gap.
func IsStandardResearchDisclosure(text string) bool {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return false
	}
	return containsAnyFold(trimmed,
		"有限检索结果；未检索到不能推断不存在风险",
		"价格和事件同时出现不证明因果",
		"没有次日竞价、开盘或逐笔资金数据",
		"无次日及分时、资金流数据",
		"尚未取得直接反证，不表示不存在反对理由",
		"可能转录同一披露，不构成独立经营证据",
		"报告期不等于公告发布时间，不可用于严格历史回测",
	)
}

func partitionResearchLimitations(items []string) ([]string, []string) {
	material := make([]string, 0, len(items))
	disclosures := make([]string, 0, 4)
	for _, item := range items {
		trimmed := strings.TrimSpace(item)
		if trimmed == "" {
			continue
		}
		if IsStandardResearchDisclosure(trimmed) {
			disclosures = append(disclosures, trimmed)
		} else {
			material = append(material, trimmed)
		}
	}
	return material, disclosures
}

func claimTexts(claims []ResearchClaim) []string {
	result := []string{}
	for _, claim := range claims {
		result = append(result, claim.Text)
	}
	return result
}
