import type { InstrumentAnalysis } from './backend';

export type ResearchAnalysisLevel = 'quantitative' | 'quick' | 'standard' | 'deep';
export type ResearchRequest = { instrument_type?: 'stock' | 'etf'; symbol: string; purpose: 'observe' | 'new_position' | 'holding'; horizon: 'short' | 'swing' | 'medium'; cost_price?: number; analysis_level?: ResearchAnalysisLevel };
export type ResearchSource = { id: string; content_status?: string; kind: string; title: string; content: string; provider: string; url?: string; published_at?: string; captured_at: string; report_date?: string; time_status: string };
export type ResearchClaim = { text: string; kind: string; source_ids: string[]; quote?: string };
export type ResearchLogicItem = { name: string; logic_type?: 'fundamental' | 'theme_sector'; explanation: ResearchClaim; evidence_level: string; market_status: 'supported' | 'mixed' | 'proxy_supported' | 'fundamental_only' | 'unverified'; market_evidence?: ResearchClaim | null; gaps: string[] };
export type ResearchTradingLogic = { business?: ResearchClaim | null; mainlines: ResearchLogicItem[]; secondary: ResearchLogicItem[]; catalysts: ResearchClaim[]; gaps: string[] };
export type ResearchCondition = { id: string; text: string; metric: string; operator: string; anchor_id?: string; threshold?: number; window: string; source_ids: string[]; status: string };
export type ResearchScenario = { key: string; name: string; description: string; condition_ids: string[]; response: string };
export type ETFJudgment = { status: string; text: string; evidence_level: string; source_ids: string[] };
export type QuarterlyFinancialRow = {
	quarter: string; report_date: string; revenue: number; revenue_yoy?: number; revenue_qoq?: number;
	net_profit: number; net_profit_yoy?: number; deducted_net_profit?: number; deducted_net_profit_yoy?: number;
	operating_cash_flow?: number; research_expense?: number; research_ratio?: number; cumulative_gross_margin?: number;
};
export type FinancialSignalsSnapshot = {
	latest_report_date: string; latest_report_name?: string; revenue_ttm?: number; quarterly?: QuarterlyFinancialRow[];
	research_ratio?: number; research_ratio_prior_year?: number; research_ratio_delta_pp?: number;
	operating_cash_flow?: number; cash_and_equivalents?: number; interest_bearing_debt?: number; net_cash?: number;
	inventory?: number; inventory_yoy?: number; inventory_to_revenue_ttm?: number;
	contract_liabilities?: number; contract_liabilities_yoy?: number; accounts_receivable?: number; goodwill?: number;
	parent_equity?: number; minority_equity?: number; signals?: string[]; definition: string;
};
export type ValuationArchetypeProfile = {
	key: string; label: string; primary_methods: string[]; secondary_methods?: string[];
	rationale: string; key_checkpoints: string[]; pitfalls: string[];
};
export type PeerValuationSummary = {
	peer_group: string; sample_count: number; pe_ttm_median?: number; pe_sample_count?: number;
	pb_median?: number; pb_sample_count?: number; market_cap_median?: number; relative_pe_ratio?: number; relative_pb_ratio?: number;
};
export type ValuationSnapshot = {
	trade_date?: string; source?: string; current_price?: number; total_market_cap?: number; float_market_cap?: number; implied_shares?: number; price_per_100yi_cap?: number; revenue_ttm?: number;
	pe_ttm?: number; pe_ttm_negative?: boolean; pb?: number; ps_ttm?: number; ev?: number; ev_sales_ttm?: number; dividend_yield?: number;
	cash_and_equivalents?: number; interest_bearing_debt?: number; net_cash?: number;
	peers?: PeerValuationSummary; archetype: ValuationArchetypeProfile; definition: string;
};
export type BusinessSegmentItem = {
	symbol: string; report_date: string; classification: string; name: string; revenue: number; revenue_ratio: number; gross_margin?: number;
};
export type BusinessSegmentsSnapshot = {
	product_report_date?: string; products?: BusinessSegmentItem[]; region_report_date?: string; regions?: BusinessSegmentItem[];
	has_margin_dispersion?: boolean; summary?: string;
};
export type ValuationSegmentBreakdown = { name: string; revenue_share?: string; gross_margin?: string; valuation_lens: string; notes?: string; source_ids: string[] };
export type ValuationScenarioBand = { key: 'conservative' | 'base' | 'optimistic' | string; label: string; valuation: string; implied_cap?: string; implied_price?: string; horizon_basis?: string; assumptions: string; source_ids: string[] };
export type ResearchValuationAssessment = {
	archetype?: string; method: string; method_rationale: string; current_summary: string; peer_comparison?: string;
	segments?: ValuationSegmentBreakdown[]; scenario_bands?: ValuationScenarioBand[]; source_ids: string[];
};
export type ResearchRedFlag = {
	title: string; category?: string; severity: 'high' | 'medium' | 'watch' | string; detail: string; verification_metric: string; source_ids: string[];
};
export type ResearchReport = {
	etf_judgments?: { technical?: ETFJudgment; news?: ETFJudgment; underlying: ETFJudgment; product: ETFJudgment; entry: ETFJudgment };
	trading_logic?: ResearchTradingLogic | null;
	valuation?: ResearchValuationAssessment | null;
	red_flags?: ResearchRedFlag[];
	valuation_snapshot?: ValuationSnapshot | null;
	financial_signals?: FinancialSignalsSnapshot | null;
	segments?: BusinessSegmentsSnapshot | null;
	headline: string; thesis: ResearchClaim; support: ResearchClaim[]; counter: ResearchClaim[]; alternatives: ResearchClaim[];
	main_conflict: string; evidence_level: string; evidence_reasons?: string[]; limitations: string[]; standard_disclosures?: string[]; conditions: ResearchCondition[]; invalidation_ids: string[];
	scenarios: ResearchScenario[];
	decision: { status: string; mode: string; horizon: string; new_position: string; existing_position: string; reason: string; blockers?: string[]; price_plan?: { entry_anchor: string; stop_anchor: string; target_anchor?: string; reason: string; source_ids: string[] } | null };
	baseline_relation: string; baseline_reason: string; snapshot_id: string; snapshot_version: number; prompt_version: string; validation_version?: string;
	request: ResearchRequest; model: string; generated_at: string; cutoff_at: string; sources: ResearchSource[];
	analysis_level?: ResearchAnalysisLevel;
	anchors: Array<{ id: string; label: string; price: number; source_id: string; as_of: string }>;
	questions: Array<{ question: string; why: string; tool: string; query: string; source_id?: string; status: string; outcome?: string }>;
	attempts: Array<{ stage: string; duration_ms: number; prompt_bytes: number; response_bytes: number; error?: string }>;
	compression?: { version: string; original_source_count: number; selected_source_count: number; original_content_bytes: number; selected_content_bytes: number };
	validation: string; validation_notes: string[];
};
export type ResearchVerification = { checked_at: string; baseline_at: string; source: string; summary: string; checks: Array<{ condition_id: string; status: string; observed?: number; as_of?: string; detail: string }> };
export type ResearchBudget = { response_timeout_seconds: number; stage_timeout_seconds: number; total_timeout_seconds: number; reasoning_effort?: string };
export type ResearchJob = { id: string; request: ResearchRequest; status: string; stage: string; message: string; error?: string; started_at: string; updated_at: string; completed_at?: string; analysis?: InstrumentAnalysis; verification?: ResearchVerification; resume_available?: boolean; resumed_from?: string; budget?: ResearchBudget };
export type ResearchJobSummary = Pick<ResearchJob, 'id' | 'request' | 'status' | 'stage' | 'message' | 'started_at' | 'updated_at'> & { name: string; headline: string; score?: number };

export const isResearchRunning = (job?: Pick<ResearchJob, 'status'> | null) => !!job && (job.status === 'queued' || job.status === 'running');
export const etfJudgmentStatusLabel = (status: string) => ({rising:'趋势向上',falling:'趋势向下',not_applicable:'不适用',supported:'有支持',mixed:'有分歧',weakened:'逻辑转弱',quiet:'近期消息平稳',insufficient:'依据不足',suitable:'条件适配',limited:'适配有限',unverified:'尚未核实',conditional:'条件观察',wait:'等待',avoid:'暂回避',unknown:'条件未明'}[status] || '待核实');
export const evidenceLevelLabel = (level: string) => ({ sufficient: '较充分', limited: '有限', insufficient: '不足' }[level] || '未评估');
export function researchEvidenceReasons(report: ResearchReport) {
	if (report.evidence_level === 'sufficient') return [];
	if (report.evidence_reasons?.length) return report.evidence_reasons;
	const reasons = report.questions.filter((question) => ['not_found', 'unavailable'].includes(question.status)).map((question) => question.question);
	return [...new Set([...reasons, report.main_conflict].filter(Boolean))].slice(0, 4);
}
export const researchLevelLabel = (level?: ResearchAnalysisLevel) => ({ quantitative: '量化速览', quick: 'AI快速研判', standard: 'AI标准研判', deep: 'AI深度研究' }[level || 'deep'] || 'AI深度研究');
export const researchHorizonLabel = (horizon?: string) => ({ short: '超短 / 1—3个交易日', swing: '波段周期', medium: '中期趋势' }[(horizon || '').trim().toLowerCase()] || horizon || '波段 / 中期趋势');
export const researchMarketStatusLabel = (status: string) => ({ supported: '盘面对照支持', mixed: '盘面对照有分歧', proxy_supported: '行业样本参考', fundamental_only: '基本面主线', unverified: '盘面待验证' }[status] || '盘面待验证');
export const conditionStatusLabel = (status: string) => ({ pending: '待观察', met: '已满足', not_met: '窗口结束未满足', not_yet: '尚未满足', unavailable: '数据不足', manual_review: '需人工核实' }[status] || '待观察');
export function safeResearchURL(value?: string) {
	try { const url = new URL(value || ''); return ['https:', 'http:'].includes(url.protocol) ? url.href : undefined; } catch { return undefined; }
}
export function researchConditionValue(condition: ResearchCondition, pricePrecision = 2) {
	if (condition.threshold == null) return condition.text;
	return `${condition.metric === 'close' ? '收盘价' : '5/20日量比'} ${condition.operator === 'gte' ? '≥' : '≤'} ${condition.threshold.toFixed(condition.metric === 'close' ? pricePrecision : 2)}${condition.metric === 'close' ? ' 元' : ''}`;
}
export function researchPlanText(analysis: InstrumentAnalysis) {
	const report = analysis.research_report;
	const precision = analysis.instrument_type === 'etf' ? 3 : 2;
	if (!report) return '';
	return [
		`${analysis.name}（${analysis.symbol}）研究报告`, `报告编号：${analysis.analysis_id || '--'}；快照：${report.snapshot_id} v${report.snapshot_version}`,
		`分析时点：${report.cutoff_at}；研究周期：${researchHorizonLabel(report.request.horizon)}`,
		...(report.etf_judgments ? etfJudgmentEntries(report.etf_judgments).map(([key, card]) => `${etfJudgmentTitle(key)}：${card.text} [${card.source_ids.join(', ')}]`) : []),
		`判断：${report.thesis.text}`, `证据充分度：${evidenceLevelLabel(report.evidence_level)}`, `核心分歧：${report.main_conflict}`,
		...(report.trading_logic ? [
			...(report.trading_logic.business ? [`主营背景：${report.trading_logic.business.text} [${report.trading_logic.business.source_ids.join(', ')}]`] : []),
			...report.trading_logic.mainlines.map((item) => `主线候选 ${item.name}：${item.explanation.text}；证据${evidenceLevelLabel(item.evidence_level)}；${researchMarketStatusLabel(item.market_status)} [${item.explanation.source_ids.join(', ')}]${item.gaps.length ? `；待核实：${item.gaps.join('；')}` : ''}`),
			...report.trading_logic.secondary.map((item) => `次线候选 ${item.name}：${item.explanation.text}；证据${evidenceLevelLabel(item.evidence_level)}；${researchMarketStatusLabel(item.market_status)} [${item.explanation.source_ids.join(', ')}]${item.gaps.length ? `；待核实：${item.gaps.join('；')}` : ''}`),
			...[...report.trading_logic.mainlines, ...report.trading_logic.secondary].filter((item) => item.market_evidence).map((item) => `盘面对照 ${item.name}：${item.market_evidence!.text} [${item.market_evidence!.source_ids.join(', ')}]`),
			...report.trading_logic.catalysts.map((claim) => `催化事件：${claim.text} [${claim.source_ids.join(', ')}]`),
			...report.trading_logic.gaps.map((gap) => `逻辑待核实：${gap}`),
		] : []),
		...researchEvidenceReasons(report).map((reason) => `证据评估依据：${reason}`),
		...(report.valuation ? [
			`估值方法（${report.valuation.archetype || report.valuation_snapshot?.archetype.label || '画像适配'}）：${report.valuation.method}；理由：${report.valuation.method_rationale} [${report.valuation.source_ids.join(', ')}]`,
			`当前估值：${report.valuation.current_summary}${report.valuation.peer_comparison ? `；同业对照：${report.valuation.peer_comparison}` : ''}`,
			...(report.valuation.segments || []).map((seg) => `分部拆解 ${seg.name}：${[seg.revenue_share, seg.gross_margin, seg.valuation_lens, seg.notes].filter(Boolean).join(' · ')} [${seg.source_ids.join(', ')}]`),
			...(report.valuation.scenario_bands || []).map((band) => {
				const extras = [band.horizon_basis, band.implied_price ? `条件参考价 ${band.implied_price}` : '', band.implied_cap ? `隐含市值 ${band.implied_cap}` : '', band.valuation].filter(Boolean).join(' · ');
				return `估值情景 ${band.label}：${extras}；假设：${band.assumptions} [${band.source_ids.join(', ')}]`;
			}),
		] : []),
		...(report.red_flags || []).map((flag) => `买方排雷 [${flag.severity}] ${flag.title}：${flag.detail}${flag.verification_metric ? `；排雷/证伪指标：${flag.verification_metric}` : ''} [${flag.source_ids.join(', ')}]`),
		...report.support.map((claim) => `支持：${claim.text} [${claim.source_ids.join(', ')}]`),
		...report.counter.map((claim) => `反证：${claim.text} [${claim.source_ids.join(', ')}]`),
		...report.alternatives.map((claim) => `替代解释：${claim.text} [${claim.source_ids.join(', ')}]`),
		`新仓：${report.decision.new_position}`, `已有仓位：${report.decision.existing_position}`, `计划依据：${report.decision.reason}`,
		...report.conditions.map((condition) => `${report.invalidation_ids.includes(condition.id) ? '失效' : '观察'}条件 ${condition.id}：${condition.text}；${researchConditionValue(condition, precision)}`),
		...(report.decision.price_plan ? [['介入参考',report.decision.price_plan.entry_anchor],['失效参考',report.decision.price_plan.stop_anchor],['压力参考',report.decision.price_plan.target_anchor]].map(([label,id]) => { const anchor=report.anchors.find((item)=>item.id===id);return `${label}：${anchor ? `${anchor.price.toFixed(precision)} 元，${anchor.label} [${anchor.source_id}]` : '没有充分依据'}`; }) : []),
		...report.scenarios.map((scenario) => `${scenario.name}：${scenario.description}；条件 ${scenario.condition_ids.join(', ')}；${scenario.response}`),
		...report.limitations.map((item) => `信息限制：${item}`),
		...report.sources.map((item) => `[${item.id}] ${item.title} ${item.report_date || item.published_at || '发布时间未知'} ${safeResearchURL(item.url) || ''}`),
		`模型：${report.model}；生成于：${report.generated_at}；语义解释与未来情景仍需验证。`,
	].join('\n');
}

export const etfJudgmentTitle = (key: string) => ({technical:'方向技术面',news:'方向消息面',underlying:'底层资产方向',product:'基金产品',entry:'当前介入条件'}[key] || 'ETF判断');
export function etfJudgmentEntries(cards: NonNullable<ResearchReport['etf_judgments']>): Array<[string, ETFJudgment]> {
 return (['technical','news','underlying','product','entry'] as const).flatMap(key => cards[key] ? [[key,cards[key]!] as [string,ETFJudgment]] : []);
}
