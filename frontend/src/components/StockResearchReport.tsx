import { useEffect, useState, type ReactNode } from 'react';
import './stock-research.css';
import { ArrowUpRight, BarChart3, CheckCircle2, ChevronDown, CircleAlert, FileText, GitBranch, History, Layers, ListChecks, LoaderCircle, Play, Scale, SearchCheck, ShieldAlert, ShieldCheck, Square, TrendingDown, TrendingUp, Trash2, type LucideIcon } from 'lucide-react';
import type { InstrumentAnalysis } from '../lib/backend';
import { conditionStatusLabel, etfJudgmentEntries, etfJudgmentTitle, etfJudgmentStatusLabel, evidenceLevelLabel, isResearchRunning, researchEvidenceReasons, researchConditionValue, researchLevelLabel, safeResearchURL, type BusinessSegmentsSnapshot, type FinancialSignalsSnapshot, type ResearchClaim, type ResearchJob, type ResearchJobSummary, type ResearchRedFlag, type ResearchReport, type ResearchRequest, type ResearchValuationAssessment, type ResearchVerification, type ValuationSnapshot } from '../lib/stock-research';
import type { ResearchVizChart, ResearchVizKpi, ResearchVizSotp, VizAccentColor } from '../lib/research-viz';
import { ResearchComboChart, ResearchKpiGrid, ResearchSotpCard } from './ResearchVizBlock';

export function StockResearchOptions({ isETF = false, purpose, horizon, cost, costError, onPurpose, onHorizon, onCost }: { isETF?: boolean; purpose: ResearchRequest['purpose']; horizon: ResearchRequest['horizon']; cost: string; costError?: string; onPurpose: (value: ResearchRequest['purpose']) => void; onHorizon: (value: ResearchRequest['horizon']) => void; onCost: (value: string) => void }) {
	return <div className="stock-research-options">
		<div className="stock-research-option-field"><strong>用途</strong><div role="group" aria-label="研究目的">{([['observe', '观察'], ['new_position', '准备新开仓'], ['holding', '已有持仓']] as const).map(([value, label]) => <button type="button" key={value} aria-pressed={purpose === value} className={purpose === value ? 'active' : ''} onClick={() => onPurpose(value)}>{label}</button>)}</div></div>
		<div className="stock-research-option-field"><strong>周期</strong><div role="group" aria-label="研究周期">{([['short', isETF ? '短线' : '超短'], ['swing', '波段'], ['medium', '中期']] as const).map(([value, label]) => <button type="button" key={value} aria-pressed={horizon === value} className={horizon === value ? 'active' : ''} onClick={() => onHorizon(value)}>{label}</button>)}</div></div>
		{purpose === 'holding' && <div className="stock-research-option-field"><label htmlFor="stock-research-cost">持仓成本<span>选填</span></label><div className="stock-research-cost-input"><input id="stock-research-cost" aria-label="持仓成本" aria-invalid={Boolean(costError)} aria-describedby={costError ? 'stock-research-cost-error' : undefined} type="number" min="0.001" step="any" value={cost} onChange={(event) => onCost(event.target.value)} placeholder={isETF ? "填写每份成本" : "填写每股成本"} /><span>元 / {isETF ? '份' : '股'}</span></div>{costError && <p id="stock-research-cost-error" role="alert">{costError}</p>}</div>}
	</div>;
}

export function StockResearchProgress({ job, onCancel, onResume, resuming = false }: { job: ResearchJob | null; onCancel: () => void; onResume?: () => void; resuming?: boolean }) {
	const [now, setNow] = useState(() => Date.now());
	const running = Boolean(job && isResearchRunning(job));
	useEffect(() => {
		if (!running) return;
		const timer = window.setInterval(() => setNow(Date.now()), 1000);
		return () => window.clearInterval(timer);
	}, [running, job?.id]);
	if (!job) return null;
	const elapsed = formatElapsedTime(job.started_at, running ? now : Date.parse(job.completed_at || job.updated_at));
	const stageSeconds = job.budget?.stage_timeout_seconds || 0;
	const stageBudget = running && stageSeconds > 0 && !['queued', 'collecting', 'baseline'].includes(job.stage) ? `；当前模型阶段最多 ${Math.ceil(stageSeconds / 60)} 分钟` : '';
	return <div className={`stock-research-progress ${job.status}`} role="status">
		{running ? <LoaderCircle className="spin" size={17} /> : job.status === 'succeeded' ? <CheckCircle2 size={17} /> : <CircleAlert size={17} />}
		<span className="stock-research-progress-message">{job.message}{stageBudget}{job.error ? `：${job.error}` : ''}</span>
		<strong className="stock-research-progress-elapsed">目前总耗时 {elapsed}</strong>
		{!running && job.resume_available && onResume && <button type="button" className="stock-research-resume" disabled={resuming} onClick={onResume}><Play size={15} />{resuming ? '提交中…' : '继续研究'}</button>}
		{running && <button type="button" onClick={onCancel} title="停止本次研究" aria-label="停止本次研究"><Square size={15} /></button>}
	</div>;
}

function formatElapsedTime(startedAt: string, endAt: number) {
	const started = Date.parse(startedAt);
	if (!Number.isFinite(started) || !Number.isFinite(endAt)) return '计算中';
	const seconds = Math.max(0, Math.floor((endAt - started) / 1000));
	const minutes = Math.floor(seconds / 60);
	return `${minutes}分${String(seconds % 60).padStart(2, '0')}秒`;
}

export function StockResearchHistory({ items, activeID, onOpen, onRemove }: { items: ResearchJobSummary[]; activeID: string; onOpen: (id: string) => void; onRemove: (id: string) => void }) {
	const [expanded, setExpanded] = useState(false);
	if (!items.length) return null;
	return <section className="stock-research-history" aria-label="研究历史">
		<header><History size={15} /><strong>研究记录</strong><span>{items.length}</span><button type="button" onClick={() => setExpanded(!expanded)}>{expanded ? '收起' : '全部记录'}</button></header>
		<div className={expanded ? 'expanded' : ''}>{items.slice(0, expanded ? 50 : 4).map((item) => <article key={item.id} className={item.id === activeID ? 'active' : ''}>
			<button type="button" onClick={() => onOpen(item.id)}><strong>{item.name}</strong><time>{formatDate(item.started_at)}</time><span>{isResearchRunning(item) ? item.message : item.headline || item.message}</span></button>
			<button type="button" disabled={isResearchRunning(item)} onClick={() => onRemove(item.id)} title={`删除${item.name}本次记录`} aria-label={`删除${item.name}本次记录`}><Trash2 size={13} /></button>
		</article>)}</div>
	</section>;
}

export function StockResearchReportView({ analysis, view = 'research', verification, verifying, onVerify, onDeepen, deepening }: { analysis: InstrumentAnalysis; view?: 'research' | 'expectation' | 'risk'; verification?: ResearchVerification; verifying?: boolean; onVerify?: () => void; onDeepen?: () => void; deepening?: boolean }) {
	const report = analysis.research_report;
	const [tab, setTab] = useState<'research' | 'evidence'>('research');
	const [sourceID, setSourceID] = useState('');
	if (!report) return null;
	const evidenceReasons = researchEvidenceReasons(report);
	const bodyAnnouncementTitles = new Set(
		report.sources
			.filter((source) => source.kind === 'announcement' && source.content_status !== 'title_only' && source.content.trim() !== source.title.trim())
			.map((source) => source.title.trim().toLowerCase()),
	);
	const hasTitleOnlyNotice = report.sources.some(
		(source) => source.kind === 'announcement' && source.content_status === 'title_only' && !bodyAnnouncementTitles.has(source.title.trim().toLowerCase()),
	);
	const hasUnresolvedSupplement = report.questions.some((question) => ['not_found', 'unavailable'].includes(question.status));
	const hasActionableDeepGap = report.evidence_level === 'insufficient' || hasTitleOnlyNotice || hasUnresolvedSupplement;
	const canDeepen = Boolean(onDeepen && (report.analysis_level !== 'deep' || hasActionableDeepGap));
	const deepenLabel = report.analysis_level !== 'deep' ? '升级深度补证' : '重新拉取并重评';
	const deepenButton = canDeepen ? <button type="button" onClick={onDeepen} disabled={deepening}>{deepening ? <LoaderCircle size={14} className="spin" /> : <SearchCheck size={14} />}{deepening ? '正在提交…' : deepenLabel}</button> : undefined;
	const normalizedReasonSet = new Set(evidenceReasons.map((item) => item.trim().replace(/[。；;，,]+$/, '')));
	const uniqueLimitations = report.limitations.filter((item) => !normalizedReasonSet.has(item.trim().replace(/[。；;，,]+$/, '')));
	const showTopEvidenceAlert = report.evidence_level === 'insufficient' && evidenceReasons.length > 0;
	const showBottomEvidencePanel = !showTopEvidenceAlert && (evidenceReasons.length > 0 || uniqueLimitations.length > 0);
	const openSource = (id: string) => { setTab('evidence'); setSourceID(id); };
	return <div className="stock-research-report">
		<header className="stock-ai-panel stock-research-report-header"><div><span>{researchLevelLabel(report.analysis_level || report.request.analysis_level)}</span><strong>{view === 'risk' ? '条件与执行边界' : view === 'expectation' ? '情景与后续核验' : 'AI研究判断'}</strong></div><div className="stock-research-report-meta">{analysis.instrument_type === 'etf' && report.etf_judgments ? <><span className={`stock-research-evidence-badge ${report.etf_judgments.underlying.evidence_level}`}>底层依据：{evidenceLevelLabel(report.etf_judgments.underlying.evidence_level)}</span><span className={`stock-research-evidence-badge ${report.etf_judgments.product.evidence_level}`}>产品依据：{evidenceLevelLabel(report.etf_judgments.product.evidence_level)}</span><span className="stock-research-evidence-badge limited">执行：{report.decision.blockers?.length || analysis.etf.execution_blockers.length ? '待核验' : etfJudgmentStatusLabel(report.etf_judgments.entry.status)}</span></> : <span className={`stock-research-evidence-badge ${report.evidence_level}`}>证据{evidenceLevelLabel(report.evidence_level)}</span>}<span>{report.model || '当前模型'}</span></div><div role="tablist" aria-label="研究内容"><button type="button" role="tab" aria-selected={tab === 'research'} onClick={() => setTab('research')}>研判</button><button type="button" role="tab" aria-selected={tab === 'evidence'} onClick={() => setTab('evidence')}>证据 {report.sources.length}</button></div></header>
		{tab === 'evidence' ? <ResearchEvidence report={report} selectedID={sourceID} /> : <>
			{showTopEvidenceAlert && <ResearchPanel label="证据覆盖" title={analysis.instrument_type === 'etf' ? '仍需补证的研究问题' : `证据${evidenceLevelLabel(report.evidence_level)}的原因`} icon={CircleAlert} ariaLabel="证据评估依据" action={deepenButton}><ul>{evidenceReasons.map((reason, index) => <li key={index}>{reason}</li>)}</ul></ResearchPanel>}
			{view === 'research' && <>{report.etf_judgments && <div className={`etf-judgments ${report.etf_judgments.technical ? 'etf-judgments-direction' : ''}`}>{etfJudgmentEntries(report.etf_judgments).map(([key, card]) => <ResearchPanel key={key} label={`${etfJudgmentStatusLabel(card.status)} · 证据${evidenceLevelLabel(card.evidence_level)}`} title={etfJudgmentTitle(key)} icon={SearchCheck}><Claim claim={{text: card.text, kind: 'inference', source_ids: card.source_ids}} onSource={openSource} /></ResearchPanel>)}</div>}<ResearchPanel label="研究结论" title="核心判断" icon={SearchCheck} className="stock-research-thesis"><h3>{report.headline}</h3><Claim claim={report.thesis} onSource={openSource} /><div className="stock-research-conflict"><strong>核心分歧</strong><p>{report.main_conflict || '暂未形成明确的分歧判断'}</p></div></ResearchPanel>
			{analysis.instrument_type !== 'etf' && (report.valuation || report.valuation_snapshot || report.segments) && <ResearchValuationPanel valuation={report.valuation} snapshot={report.valuation_snapshot} segments={report.segments} onSource={openSource} />}
			{analysis.instrument_type !== 'etf' && (report.financial_signals || (report.red_flags && report.red_flags.length > 0)) && <ResearchQualityRedFlagsPanel signals={report.financial_signals} redFlags={report.red_flags} onSource={openSource} />}
			<div className="stock-research-arguments"><ResearchPanel label="正向证据" title="支持依据" icon={TrendingUp} className="stock-research-support">{report.support.length ? report.support.map((claim, i) => <Claim key={i} claim={claim} onSource={openSource} />) : <p>尚未取得足够支持依据</p>}</ResearchPanel><ResearchPanel label="反向证据" title="反对依据" icon={TrendingDown} className="stock-research-counter">{report.counter.length ? report.counter.map((claim, i) => <Claim key={i} claim={claim} onSource={openSource} />) : <p>未取得直接反证，不代表不存在风险</p>}</ResearchPanel></div>
			{report.alternatives.length > 0 && <ResearchPanel label="其他可能性" title="替代解释" icon={GitBranch}><div className="stock-research-alternatives">{report.alternatives.map((claim, i) => <Claim key={i} claim={claim} onSource={openSource} />)}</div></ResearchPanel>}
			{analysis.instrument_type !== 'etf' && <ResearchPanel label="量化对照" title={report.baseline_relation === 'disagree' ? '与量化基线存在分歧' : report.baseline_relation === 'agree' ? '与量化基线方向一致' : '尚不足以与量化基线比较'} icon={Scale} className="stock-research-baseline"><p>{report.baseline_reason}</p><span>量化基线 {analysis.scorecard.overall} · AI未改写基线分数</span></ResearchPanel>}</>}
			<ResearchDecision analysis={analysis} onSource={openSource} />
			<ResearchPanel label="后续核验" title="确认与失效条件" icon={ListChecks} action={onVerify && <button type="button" onClick={onVerify} disabled={verifying}>{verifying ? <LoaderCircle size={14} className="spin" /> : <SearchCheck size={14} />}核对后续行情</button>}>
				{report.conditions.length ? report.conditions.map((condition) => { const check = verification?.checks.find((item) => item.condition_id === condition.id); return <div className="stock-research-condition" key={condition.id}><span className={report.invalidation_ids.includes(condition.id) ? 'invalidation' : ''}>{report.invalidation_ids.includes(condition.id) ? '失效条件' : '观察条件'}</span><div><strong>{condition.text}</strong><p>{researchConditionValue(condition, analysis.instrument_type === 'etf' ? 3 : 2)}</p><small>{condition.window === 'next_close' ? '下一交易日收盘' : condition.window === 'next_disclosure' ? '后续披露' : '后续5个交易日'}{check ? ` · ${check.detail}${check.as_of ? ` · ${check.as_of}` : ''}` : ''}</small></div><em>{conditionStatusLabel(check?.status || 'pending')}</em></div>; }) : <p>尚未形成可核验条件</p>}
				{verification && <p className="stock-research-muted">{verification.summary} · {formatDate(verification.checked_at)}</p>}
			</ResearchPanel>
			{view !== 'risk' && report.scenarios.length > 0 && <ResearchPanel label="条件推演" title="条件情景" icon={GitBranch}><div className="stock-research-scenarios">{report.scenarios.map((scenario) => <article key={scenario.key}><strong>{scenario.name}</strong><p>{scenario.description}</p><small>{scenario.condition_ids.map((id) => report.conditions.find((item) => item.id === id)?.text).filter(Boolean).join('；')}</small><p>{scenario.response}</p></article>)}</div></ResearchPanel>}
			{showBottomEvidencePanel && <ResearchPanel label={evidenceReasons.length > 0 ? '证据覆盖与边界' : '研究边界'} title={evidenceReasons.length > 0 ? (analysis.instrument_type === 'etf' ? '仍需补证的研究问题' : `证据${evidenceLevelLabel(report.evidence_level)}的原因`) : '信息缺口与限制'} icon={CircleAlert} ariaLabel={evidenceReasons.length > 0 ? '证据评估依据' : undefined} action={deepenButton}><ul>{[...evidenceReasons, ...uniqueLimitations].map((item, i) => <li key={i}>{item}</li>)}</ul></ResearchPanel>}
			{showTopEvidenceAlert && uniqueLimitations.length > 0 && <ResearchPanel label="研究边界" title="信息缺口与限制" icon={CircleAlert}><ul>{uniqueLimitations.map((item, i) => <li key={i}>{item}</li>)}</ul></ResearchPanel>}
			{!!report.standard_disclosures?.length && <details className="stock-ai-panel stock-research-disclosures"><summary><ShieldCheck size={15} aria-hidden="true" /><span>数据口径与研究边界（{report.standard_disclosures.length} 条通用说明）</span><ChevronDown size={15} className="stock-research-source-chevron" aria-hidden="true" /></summary><ul>{report.standard_disclosures.map((item, i) => <li key={i}>{item}</li>)}</ul></details>}
		</>}
		<footer className="stock-research-footer"><span>分析时点 {formatDate(report.cutoff_at)} · 快照 {report.snapshot_id.slice(0, 8)} · v{report.snapshot_version}</span><span>{report.attempts.length} 次模型调用 · {Math.round(report.attempts.reduce((sum, item) => sum + item.duration_ms, 0) / 1000)} 秒模型耗时 · {report.prompt_version}{report.compression ? ` · 证据${report.compression.original_content_bytes > report.compression.selected_content_bytes ? '已压缩' : '未压缩'}` : ''}</span></footer>
	</div>;
}

function ResearchPanel({ label, title, icon: Icon, children, action, className = '', ariaLabel }: { label: string; title: string; icon: LucideIcon; children: ReactNode; action?: ReactNode; className?: string; ariaLabel?: string }) {
	return <section className={`stock-ai-panel stock-research-panel ${className}`.trim()} aria-label={ariaLabel}>
		<header><div><span>{label}</span><h4>{title}</h4></div><div className="stock-research-panel-actions">{action}<Icon size={18} aria-hidden="true" /></div></header>
		<div className="stock-research-panel-body">{children}</div>
	</section>;
}

function Claim({ claim, onSource }: { claim: ResearchClaim; onSource: (id: string) => void }) {
	return <div className="stock-research-claim"><span>{claim.kind === 'fact' ? '来源陈述' : claim.kind === 'opinion' ? '第三方观点' : '研究推断'}</span><p>{claim.text}</p><div>{claim.source_ids.map((id) => <button type="button" key={id} onClick={() => onSource(id)} title={`查看证据 ${id}`}><FileText size={12} />{id}</button>)}</div></div>;
}

function ResearchDecision({ analysis, onSource }: { analysis: InstrumentAnalysis; onSource: (id: string) => void }) {
	const report = analysis.research_report!;
	const plan = report.decision.price_plan;
	const precision = analysis.instrument_type === 'etf' ? 3 : 2;
	return <ResearchPanel label="执行边界" title={report.decision.status === 'no_plan' ? '暂不形成交易计划' : report.decision.status === 'observe' ? '观察与核实' : '条件化计划'} icon={ShieldCheck}><p>{report.decision.reason}</p>{!!report.decision.blockers?.length && <ul>{report.decision.blockers.map((reason,i) => <li key={i}>{reason}</li>)}</ul>}<div className="stock-research-positions"><div><strong>准备新开仓</strong><p>{report.decision.new_position}</p></div><div><strong>已有仓位{report.request.cost_price ? ` · 成本 ${report.request.cost_price.toFixed(precision)} 元` : ''}</strong><p>{report.decision.existing_position}</p></div></div>
		{plan && <div className="stock-research-prices">{[['介入参考', plan.entry_anchor], ['失效参考', plan.stop_anchor], ['压力参考', plan.target_anchor]].map(([label, id]) => { const anchor = report.anchors.find((item) => item.id === id); return <div key={label}><span>{label}</span><strong>{anchor ? `${anchor.price.toFixed(precision)} 元` : '没有充分依据'}</strong>{anchor && <button type="button" onClick={() => onSource(anchor.source_id)}>{anchor.label}<ArrowUpRight size={12} /></button>}</div>; })}</div>}
	</ResearchPanel>;
}

function ResearchEvidence({ report, selectedID }: { report: ResearchReport; selectedID: string }) {
	const ordered = selectedID ? [...report.sources].sort((left, right) => Number(right.id === selectedID) - Number(left.id === selectedID)) : report.sources;
	return <div className="stock-research-evidence"><ResearchPanel label="证据追踪" title="补证记录" icon={SearchCheck}>{report.questions.length ? report.questions.map((item, i) => <article key={i}><strong>{item.question}</strong><p>{item.why}</p><small>{item.outcome || '未进一步查询'}</small></article>) : <p>本次未提出额外补证请求</p>}</ResearchPanel>
		{ordered.map((source) => <details key={`${source.id}-${selectedID}`} open={source.id === selectedID || undefined} className={`stock-ai-panel stock-research-source${source.id === selectedID ? ' selected' : ''}`}><summary><FileText size={16} aria-hidden="true" /><strong>{source.title}</strong><span>{source.kind === 'announcement' && source.content_status ? `${source.content_status === 'title_only' ? '仅标题 · ' : '含正文 · '}${source.id}` : source.id}</span><ChevronDown size={16} className="stock-research-source-chevron" aria-hidden="true" /></summary><div><p className="stock-research-source-meta">{source.provider || '来源未标注'} · {source.kind} · {source.time_status === 'publication_unknown' ? '发布时间未知' : source.report_date || formatDate(source.published_at || '')}</p><pre>{source.content}</pre>{safeResearchURL(source.url) && <a href={safeResearchURL(source.url)} target="_blank" rel="noreferrer">查看原始来源<ArrowUpRight size={13} /></a>}</div></details>)}
		<ResearchPanel label="来源校验" title="校验记录" icon={ShieldCheck}><ul>{report.validation_notes.map((note, i) => <li key={i}>{note}</li>)}</ul></ResearchPanel>
	</div>;
}

function formatDate(value: string) { const date = new Date(value); return Number.isNaN(date.getTime()) || date.getFullYear() < 2000 ? '时间未知' : date.toLocaleString('zh-CN', { month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' }); }

function formatYiAmount(yuan?: number) {
	if (yuan == null || !Number.isFinite(yuan)) return '--';
	return `${(yuan / 1e8).toFixed(2)} 亿`;
}

function formatMultiple(value?: number, suffix = 'x') {
	if (value == null || !Number.isFinite(value)) return '--';
	return `${value.toFixed(2)}${suffix}`;
}

function formatSignedPercent(value?: number) {
	if (value == null || !Number.isFinite(value)) return '--';
	return `${value >= 0 ? '+' : ''}${value.toFixed(1)}%`;
}

function SourceButtons({ ids, onSource }: { ids?: string[]; onSource: (id: string) => void }) {
	if (!ids?.length) return null;
	return <div className="stock-research-source-chips">{ids.map((id) => <button type="button" key={id} onClick={() => onSource(id)} title={`查看证据 ${id}`}><FileText size={12} />{id}</button>)}</div>;
}

const SOTP_COLORS: VizAccentColor[] = ['teal', 'blue', 'amber', 'purple', 'rose', 'slate'];

function buildF10SotpData(segments: BusinessSegmentsSnapshot): ResearchVizSotp | null {
	if (!segments.products?.length) return null;
	return {
		title: `主营业务营收与毛利结构（${segments.product_report_date || 'F10 披露'}）`,
		subtitle: segments.has_margin_dispersion ? '各业务线毛利率分化显著，宜分层定价而非单一倍数一刀切' : segments.summary,
		items: segments.products.slice(0, 6).map((seg, idx) => ({
			name: `${idx + 1}. ${seg.name}`,
			value: formatYiAmount(seg.revenue),
			share: Number(seg.revenue_ratio.toFixed(1)),
			formula: seg.gross_margin != null ? `营收占比 ${seg.revenue_ratio.toFixed(1)}% · 毛利率 ${seg.gross_margin.toFixed(1)}%` : `营收占比 ${seg.revenue_ratio.toFixed(1)}%`,
			color: SOTP_COLORS[idx % SOTP_COLORS.length],
		})),
	};
}

function buildQuarterlyComboChart(signals?: FinancialSignalsSnapshot | null): ResearchVizChart | null {
	const rows = signals?.quarterly || [];
	if (rows.length < 2) return null;
	const chronological = [...rows].reverse();
	const useDeducted = chronological.some((r) => r.deducted_net_profit != null);
	return {
		title: `单季营收 vs ${useDeducted ? '单季扣非净利' : '单季归母净利'}（亿元）`,
		subtitle: '由相邻累计财报确定性拆算，直观观察收入放量与盈利拐点节奏',
		unit: '亿元',
		barName: '单季营收',
		lineName: useDeducted ? '单季扣非净利' : '单季归母净利',
		points: chronological.map((row, idx) => {
			const profitYuan = useDeducted ? (row.deducted_net_profit ?? row.net_profit) : row.net_profit;
			return {
				label: row.quarter,
				bar: Number((row.revenue / 1e8).toFixed(2)),
				line: Number((profitYuan / 1e8).toFixed(2)),
				highlight: idx === chronological.length - 1,
			};
		}),
	};
}

function ResearchValuationPanel({ valuation, snapshot, segments, onSource }: { valuation?: ResearchValuationAssessment | null; snapshot?: ValuationSnapshot | null; segments?: BusinessSegmentsSnapshot | null; onSource: (id: string) => void }) {
	const archetypeLabel = valuation?.archetype || snapshot?.archetype?.label || '估值框架';
	const methodLabel = valuation?.method || snapshot?.archetype?.primary_methods?.join(' + ') || '综合估值评估';
	const metrics: ResearchVizKpi[] = [];
	if (snapshot) {
		if (snapshot.total_market_cap != null) metrics.push({ label: '总市值', value: formatYiAmount(snapshot.total_market_cap), sub: snapshot.float_market_cap != null ? `流通 ${formatYiAmount(snapshot.float_market_cap)}` : undefined, tone: 'default' });
		if (snapshot.ps_ttm != null) metrics.push({ label: 'PS-TTM', value: formatMultiple(snapshot.ps_ttm), sub: snapshot.revenue_ttm != null ? `TTM营收 ${formatYiAmount(snapshot.revenue_ttm)}` : undefined, tone: 'primary' });
		if (snapshot.ev_sales_ttm != null) metrics.push({ label: 'EV/Sales', value: formatMultiple(snapshot.ev_sales_ttm), sub: snapshot.ev != null ? `EV ${formatYiAmount(snapshot.ev)}` : undefined, tone: 'primary' });
		if (snapshot.pe_ttm_negative) metrics.push({ label: 'PE-TTM', value: '亏损/不适用', sub: '滚动利润为负', tone: 'warning', subTone: 'warning' });
		else if (snapshot.pe_ttm != null) metrics.push({ label: 'PE-TTM', value: formatMultiple(snapshot.pe_ttm), sub: snapshot.peers?.pe_ttm_median != null ? `同业中位 ${formatMultiple(snapshot.peers.pe_ttm_median)}` : undefined, tone: 'default' });
		if (snapshot.pb != null) metrics.push({ label: 'PB', value: formatMultiple(snapshot.pb), sub: snapshot.peers?.pb_median != null ? `同业中位 ${formatMultiple(snapshot.peers.pb_median)}` : undefined, tone: 'default' });
		if (snapshot.dividend_yield != null) metrics.push({ label: '股息率', value: `${snapshot.dividend_yield.toFixed(2)}%`, tone: 'positive' });
		if (snapshot.net_cash != null) metrics.push({ label: '净现金', value: formatYiAmount(snapshot.net_cash), sub: snapshot.cash_and_equivalents != null ? `现金+理财 ${formatYiAmount(snapshot.cash_and_equivalents)}` : undefined, tone: snapshot.net_cash > 0 ? 'positive' : 'negative', subTone: 'muted' });
	}
	const hasAISegments = Boolean(valuation?.segments?.length);
	const f10Sotp = segments ? buildF10SotpData(segments) : null;
	return <ResearchPanel label={archetypeLabel} title={`估值定价与分部视角 · ${methodLabel}`} icon={Layers} className="stock-research-valuation">
		{metrics.length > 0 && <ResearchKpiGrid items={metrics.slice(0, 6)} compact />}
		{valuation ? <div className="stock-research-valuation-copy">
			<p><strong>方法适配：</strong>{valuation.method_rationale}</p>
			<p><strong>估值现状：</strong>{valuation.current_summary}{valuation.peer_comparison ? ` ${valuation.peer_comparison}` : ''}</p>
			<SourceButtons ids={valuation.source_ids} onSource={onSource} />
		</div> : snapshot?.archetype?.rationale ? <p className="stock-research-muted">{snapshot.archetype.rationale}</p> : null}
		{(hasAISegments || f10Sotp) && <div className="stock-research-segments">
			<div className="stock-research-subhead"><strong>分部业务结构{hasAISegments ? '与 SOTP 视角' : `（${segments?.product_report_date || 'F10 披露'}）`}</strong>{segments?.has_margin_dispersion && <span className="stock-research-pill">毛利率显著分化</span>}</div>
			{f10Sotp && <ResearchSotpCard data={f10Sotp} />}
			{hasAISegments && <div className="stock-research-segment-grid">{valuation!.segments!.map((seg, i) => <article key={`${seg.name}-${i}`} className="stock-research-segment-card">
				<header><strong>{seg.name}</strong><div>{seg.revenue_share && <span>占比 {seg.revenue_share}</span>}{seg.gross_margin && <span>毛利 {seg.gross_margin}</span>}</div></header>
				<p className="stock-research-segment-lens">{seg.valuation_lens}</p>
				{seg.notes && <p>{seg.notes}</p>}
				<SourceButtons ids={seg.source_ids} onSource={onSource} />
			</article>)}</div>}
		</div>}
		{!!valuation?.scenario_bands?.length && <div className="stock-research-bands">
			<div className="stock-research-subhead">
				<strong>三情景估值推演</strong>
				<small>{snapshot?.price_per_100yi_cap ? `每100亿市值约合 ${snapshot.price_per_100yi_cap.toFixed(2)} 元/股 · 条件情景测算，非目标价承诺` : '条件化研究推演 · 非目标价或收益承诺'}</small>
			</div>
			<div className="stock-research-scenarios">{valuation.scenario_bands.map((band) => {
				const hasImplied = Boolean(band.implied_price || band.implied_cap);
				return <article key={band.key} className={`stock-research-band-card ${band.key}`}>
					<header>
						<strong>{band.label}</strong>
						{band.horizon_basis ? <em className="stock-research-band-horizon">{band.horizon_basis}</em> : !hasImplied ? <span>{band.valuation}</span> : null}
					</header>
					{hasImplied && <div className="stock-research-band-implied">
						{band.implied_price && <strong className="stock-research-band-price">{band.implied_price}</strong>}
						{band.implied_cap && <span className="stock-research-band-cap">对应市值 {band.implied_cap}</span>}
					</div>}
					{(hasImplied || band.horizon_basis) && <p className="stock-research-band-multiple">{band.valuation}</p>}
					<p>{band.assumptions}</p>
					<SourceButtons ids={band.source_ids} onSource={onSource} />
				</article>;
			})}</div>
		</div>}
	</ResearchPanel>;
}

const redFlagSeverityLabel = (severity: string) => ({ high: '高关注', medium: '中度关注', watch: '持续跟踪' }[severity] || '关注');
const redFlagCategoryLabel = (category?: string) => ({ financial: '财务质量', dilution: '股权/稀释', governance: '减持/治理', business: '经营兑现', valuation: '估值风险' }[category || ''] || '风险排雷');

function ResearchQualityRedFlagsPanel({ signals, redFlags, onSource }: { signals?: FinancialSignalsSnapshot | null; redFlags?: ResearchRedFlag[]; onSource: (id: string) => void }) {
	const quarterly = signals?.quarterly || [];
	const quarterlyChart = buildQuarterlyComboChart(signals);
	const signalTags = signals?.signals || [];
	const flags = redFlags || [];
	if (!quarterly.length && !signalTags.length && !flags.length) return null;
	return <ResearchPanel label="买方排雷与拐点" title="单季财务拐点与核心风险排雷" icon={flags.length ? ShieldAlert : BarChart3} className="stock-research-quality">
		{quarterlyChart && <ResearchComboChart data={quarterlyChart} />}
		{quarterly.length > 0 && <div className="stock-research-quarterly">
			<div className="stock-research-subhead"><strong>单季财务拆解（最新至多 4 季）</strong><small>由相邻累计财报确定性拆算</small></div>
			<div className="stock-research-table-wrap"><table><thead><tr><th>单季</th><th>单季营收</th><th>营收同比</th><th>单季扣非净利</th><th>单季研发费率</th><th>累计毛利率</th></tr></thead><tbody>
				{quarterly.map((row) => <tr key={row.quarter}>
					<td><strong>{row.quarter}</strong></td>
					<td>{formatYiAmount(row.revenue)}</td>
					<td>{formatSignedPercent(row.revenue_yoy)}</td>
					<td className={row.deducted_net_profit != null ? (row.deducted_net_profit > 0 ? 'pos' : 'neg') : ''}>{row.deducted_net_profit != null ? formatYiAmount(row.deducted_net_profit) : '--'}</td>
					<td>{row.research_ratio != null ? `${row.research_ratio.toFixed(1)}%` : '--'}</td>
					<td>{row.cumulative_gross_margin != null ? `${row.cumulative_gross_margin.toFixed(1)}%` : '--'}</td>
				</tr>)}
			</tbody></table></div>
		</div>}
		{signalTags.length > 0 && <div className="stock-research-signal-list">
			<div className="stock-research-subhead"><strong>财报特征与资产质量信号</strong></div>
			<ul>{signalTags.map((sig, i) => <li key={i}>{sig}</li>)}</ul>
		</div>}
		{flags.length > 0 && <div className="stock-research-redflags">
			<div className="stock-research-subhead"><strong>买方排雷与证伪清单</strong><small>每项均附可跟踪排雷/一票否决指标</small></div>
			<div className="stock-research-redflag-grid">{flags.map((flag, i) => <article key={`${flag.title}-${i}`} className={`stock-research-redflag ${flag.severity}`}>
				<header><span className={`severity ${flag.severity}`}>{redFlagSeverityLabel(flag.severity)}</span><span className="category">{redFlagCategoryLabel(flag.category)}</span><strong>{flag.title}</strong></header>
				<p>{flag.detail}</p>
				{flag.verification_metric && <div className="stock-research-verify-metric"><strong>排雷 / 证伪指标：</strong><span>{flag.verification_metric}</span></div>}
				<SourceButtons ids={flag.source_ids} onSource={onSource} />
			</article>)}</div>
		</div>}
	</ResearchPanel>;
}

export { ResearchPanel, Claim as ResearchClaimView };
