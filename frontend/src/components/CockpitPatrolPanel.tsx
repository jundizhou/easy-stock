import { Activity, AlertTriangle, ArrowLeftRight, BarChart3, Bot, ChevronDown, ChevronRight, ChevronUp, Clock3, Compass, Gauge, LoaderCircle, Newspaper, Play, Power, Sparkles, ToggleLeft, ToggleRight, TrendingUp } from 'lucide-react';
import { type ReactNode, useEffect, useId, useMemo, useState } from 'react';
import type { BackendConfig } from '../lib/backend';
import { type CockpitTarget, cockpitTargetLabels, formatPercent } from '../lib/cockpit';
import {
	type PatrolBrief,
	type PatrolTemperature,
	type PatrolFacts,
	type PatrolFlowBoard,
	type PatrolFlowItem,
	type PatrolIndexQuote,
	type PatrolIntraday,
	type PatrolLimitUp,
	type PatrolIntervalMinutes,
	patrolIntervalMinutes,
	clockText,
	foldTimeline,
	latestBriefFor,
	narrativeNotice,
	narrativeVerifyRule,
	intradaySummary,
	latestIntradayFallback,
	fetchPatrolBriefs,
	stripLeadingTitle,
	patrolPhaseLabel,
	patrolPhases,
	sessionIntradayBriefs,
	TIMELINE_FOLD_LIMIT,
} from '../lib/cockpit-patrol';
import { useCockpitLiveFacts } from '../lib/use-cockpit-live-facts';
import { useCockpitPatrol } from '../lib/use-cockpit-patrol';
import { PanelErrorBoundary } from './PanelErrorBoundary';
import { MonitorSelect } from './MonitorSelect';
import './CockpitPatrolPanel.css';

// 欧洲三项指数已不在采集口径内；不同上游的代码不一致（FTSE/UKX），同时按名称兜底。
const OMITTED_OVERSEAS_CODES = new Set(['FTSE', 'UKX', 'GDAXI', 'DAX', 'FCHI', 'CAC']);
const OMITTED_OVERSEAS_NAMES = new Set(['英国富时100', '富时100', '德国DAX30', '德国DAX', '法国CAC40', '法国CAC']);

type Props = {
	config: BackendConfig | null;
	refreshKey: number;
};

type PatrolPhaseKey = (typeof patrolPhases)[number]['phase'];

const triggerText: Record<string, string> = { scheduled: '定时巡查', manual: '手动巡查' };
const patrolFrequencyOptions = [
	{ value: 'off', label: '巡查关闭' },
	...patrolIntervalMinutes.map((minutes) => ({ value: String(minutes), label: `${minutes} 分钟/次` })),
];

// 金额按上游原始单位（元）换算显示；只改变显示精度，不改变数值。
export function formatMoney(value: number) {
	const abs = Math.abs(value);
	if (abs >= 1e8) return `${(abs / 1e8).toFixed(2)} 亿`;
	if (abs >= 1e4) return `${(abs / 1e4).toFixed(0)} 万`;
	return abs.toFixed(0);
}

// 事实卡：既是图表容器，也是进入对应工作台的入口。在标题栏提供显式跳转按钮，避免整卡 role="link" 与内部交互控件冲突。
function Fact({ title, icon, source, badge, children, wide = false, onOpen, openLabel, centerBadge = false, className }: { title: string; icon?: ReactNode; source?: string; badge?: ReactNode; children: ReactNode; wide?: boolean; onOpen?: () => void; openLabel?: string; centerBadge?: boolean; className?: string }) {
	return (
		<section className={`patrol-fact${wide ? ' is-wide' : ''}${className ? ` ${className}` : ''}`}>
			<header className={centerBadge ? 'is-center-badge' : undefined}>
				{centerBadge ? (
					// 三栏网格：标题 | 居中徽标 | 右侧动作，让徽标与标题同一行且水平居中。
					<>
						<div className="patrol-fact-title">
							{icon}
							<h4>{title}</h4>
						</div>
						{badge ? <div className="patrol-fact-badge">{badge}</div> : null}
						<div className="patrol-fact-meta">
							{source ? <small>{source}</small> : null}
							{onOpen ? (
								<button type="button" className="patrol-fact-open" onClick={onOpen} aria-label={`${title}，打开${openLabel || '对应模块'}`}>
									<span>{openLabel || '查看'}</span>
									<ChevronRight size={13} aria-hidden="true" />
								</button>
							) : null}
						</div>
					</>
				) : (
					<>
						<div className="patrol-fact-title">
							{icon}
							<h4>{title}</h4>
							{badge}
						</div>
						<div className="patrol-fact-meta">
							{source ? <small>{source}</small> : null}
							{onOpen ? (
								<button type="button" className="patrol-fact-open" onClick={onOpen} aria-label={`${title}，打开${openLabel || '对应模块'}`}>
									<span>{openLabel || '查看'}</span>
									<ChevronRight size={13} aria-hidden="true" />
								</button>
							) : null}
						</div>
					</>
				)}
			</header>
			{children}
		</section>
	);
}

// 指数：能量条。条形长度 = |涨跌幅| / 同一最大绝对值，海外与 A 股共用一把尺子，
// 红涨绿跌只看颜色，幅度直接比长度。
function IndexGroup({ caption, items, maxAbs }: { caption: string; items?: PatrolIndexQuote[] | null; maxAbs: number }) {
	const rows = items ?? [];
	if (!rows.length) return null;
	const ups = rows.filter((item) => item.change_percent > 0).length;
	const downs = rows.filter((item) => item.change_percent < 0).length;
	return (
		<div className="index-group">
			<header>
				<h5>{caption}</h5>
				<span className="index-breadth">
					<em className="is-up">{ups} 涨</em>
					<em className="is-down">{downs} 跌</em>
				</span>
			</header>
			<ul className="index-list" aria-label={`${caption}：${rows.map((item) => `${item.name} ${formatPercent(item.change_percent)}`).join('，')}`}>
				{rows.map((item) => {
					const change = Number.isFinite(item.change_percent) ? item.change_percent : 0;
					const width = maxAbs ? Math.min(100, (Math.abs(change) / maxAbs) * 100) : 0;
					const up = change >= 0;
					return (
						<li key={item.code || item.name} title={`${item.name} ${typeof item.price === 'number' ? item.price.toFixed(2) : '--'} ${formatPercent(change)}`}>
							<span className="index-name">{item.name}</span>
							<span className="index-price">{typeof item.price === 'number' ? item.price.toFixed(2) : '--'}</span>
							<span className="index-track" aria-hidden="true">
								<i className={`index-fill ${up ? 'is-up' : 'is-down'}`} style={change === 0 ? undefined : { width: `max(3px, ${width}%)` }} />
							</span>
							<em className={`index-change ${up ? 'is-up' : 'is-down'}`}>{formatPercent(change)}</em>
						</li>
					);
				})}
			</ul>
		</div>
	);
}

// 涨停梯队：四项同单位计数用柱形对比高度，最高连板单独作为读数。
function LadderColumns({ limitUp, previousMax }: { limitUp: PatrolLimitUp; previousMax?: number }) {
	const rows = [
		{ label: '涨停', value: limitUp.limit_up },
		{ label: '首板', value: limitUp.first_board },
		{ label: '连板', value: limitUp.board_count },
		{ label: '回封', value: limitUp.reopened_count },
	];
	const max = Math.max(1, ...rows.map((row) => row.value));
	return (
		<div className="ladder">
			<div className="ladder-hero">
				<strong>
					{limitUp.max_streak}
					<small>板</small>
				</strong>
				<span>最高连板{typeof previousMax === 'number' && previousMax > 0 ? ` · 上日 ${previousMax} 板` : ''}</span>
			</div>
			<div className="ladder-cols" aria-label={rows.map((row) => `${row.label} ${row.value}`).join('，')}>
				{rows.map((row) => (
					<div className="ladder-col" key={row.label}>
						<em>{row.value}</em>
						<span className="ladder-plot">
							<i style={{ height: `${(row.value / max) * 100}%` }} />
						</span>
						<span className="ladder-label">{row.label}</span>
					</div>
				))}
			</div>
		</div>
	);
}

// 市场温度独立于短线情绪分：每只有效股票的实际涨跌幅平滑映射后等权平均。
const TEMPERATURE_FORMULA = [
	'本地市场温度：沪深 A 股，排除主板 ST、停牌、无成交及无效行情，按代码去重。',
	'r = (现价 / 昨收 − 1) × 100，单位为百分点。',
	'每票热度 = 50 + 50 × clamp(tanh(r / 0.5) / tanh(4), −1, 1)；总温度为等权平均。',
	'50° 对应零涨跌；±2% 及以外分别达到 100° / 0°，单票贡献有上限。',
	'0.5 是固定过渡尺度，尚未完成多日历史校准；不是财联社未公开公式的复现。',
	'右侧三项为同一批真实样本的参考统计，不是分项权重；至少需要 1,000 只有效样本。',
].join('\n');

export function TemperatureGauge({ temperature, missing }: { temperature?: PatrolTemperature; missing?: string }) {
	const maskID = useId();
	const valid = Boolean(temperature && Number.isFinite(temperature.value) && temperature.value >= 0 && temperature.value <= 100 && temperature.sample_count > 0);
	const value = valid ? temperature!.value : 0;
	const colorStops = [
		{ value: 0, color: '#2d68aa' },
		{ value: 20, color: '#2868b5' },
		{ value: 35, color: '#b6dcf5' },
		{ value: 40, color: '#fae6e8' },
		{ value: 60, color: '#d34c5c' },
		{ value: 80, color: '#a72138' },
		{ value: 100, color: '#781429' },
	];
	const upperIndex = Math.max(1, colorStops.findIndex((stop) => value <= stop.value));
	const lower = colorStops[upperIndex - 1];
	const upper = colorStops[upperIndex];
	const lowerWeight = (upper.value - value) / (upper.value - lower.value) * 100;
	const color = valid ? `color-mix(in srgb, ${lower.color} ${lowerWeight}%, ${upper.color})` : undefined;
	const readingColor = valid ? (value < 50 ? 'var(--theme-blue)' : 'var(--theme-red)') : undefined;
	const gradient = `conic-gradient(from 0deg in srgb, ${colorStops.map((stop) => `${stop.color} ${stop.value}%`).join(', ')})`;
	const radius = 50;
	const circumference = 2 * Math.PI * radius;
	const metrics = [
		{ label: '上涨占比', value: temperature?.up_percent, signed: false },
		{ label: '等权涨跌幅', value: temperature?.mean_change_percent, signed: true },
		{ label: '中位涨跌幅', value: temperature?.median_change_percent, signed: true },
	];
	return (
		<>
			<div className="emotion" title={valid ? TEMPERATURE_FORMULA : missing || TEMPERATURE_FORMULA}>
				<div className="emotion-donut is-gauge">
					<svg viewBox="0 0 120 120" role="img" aria-label={valid ? `市场温度 ${roundNarrativeDecimal(String(value), true)} 度` : '市场温度暂无有效数据'}>
						<defs>
							<mask id={maskID} maskUnits="userSpaceOnUse" x="0" y="0" width="120" height="120">
								<circle className="emotion-value" cx="60" cy="60" r={radius} style={{ stroke: 'white', strokeLinecap: 'butt' }} strokeDasharray={`${value / 100 * circumference} ${circumference}`} transform="rotate(-90 60 60)" />
							</mask>
						</defs>
						<circle className="emotion-track" cx="60" cy="60" r={radius} />
						{valid && value > 0 ? (
							<foreignObject x="0" y="0" width="120" height="120" mask={`url(#${maskID})`}>
								<div className="temperature-gradient" style={{ background: gradient }} />
							</foreignObject>
						) : null}
						{valid && value > 0 && value < 100 ? (
							<g aria-hidden="true">
								<circle cx="60" cy="10" r="5" style={{ fill: colorStops[0].color, stroke: 'none' }} />
								<circle cx={60 + radius * Math.sin(value / 100 * 2 * Math.PI)} cy={60 - radius * Math.cos(value / 100 * 2 * Math.PI)} r="5" style={{ fill: color, stroke: 'none' }} />
							</g>
						) : null}
						{[25, 50, 75].map((tick) => {
							const angle = tick / 100 * 2 * Math.PI - Math.PI / 2;
							return <line key={tick} className="emotion-tick" x1={60 + Math.cos(angle) * (radius - 9)} y1={60 + Math.sin(angle) * (radius - 9)} x2={60 + Math.cos(angle) * (radius - 4)} y2={60 + Math.sin(angle) * (radius - 4)} />;
						})}
					</svg>
					<div className="emotion-center">
						<strong style={{ color: readingColor }}>{valid ? `${roundNarrativeDecimal(String(value), true)}°` : '--'}</strong>
						<span>市场温度</span>
					</div>
				</div>
				<ul className="emotion-dims is-temperature">
					{metrics.map((metric) => {
						const available = valid && typeof metric.value === 'number' && Number.isFinite(metric.value);
						const change = available ? metric.value! : 0;
						const tone = metric.signed && available ? (change > 0 ? 'is-up' : change < 0 ? 'is-down' : undefined) : undefined;
						const barWidth = metric.signed ? Math.min(Math.abs(change) / 5, 1) * 50 : Math.max(0, Math.min(change, 100));
						const barStart = metric.signed ? (change < 0 ? 50 - barWidth : 50) : 0;
						const scale = metric.signed ? '能量条刻度 −5%～+5%，0% 居中；超出刻度按边界显示，实际数值完整保留' : '能量条刻度 0%～100%';
						return (
							<li key={metric.label} title={`${available ? metric.label : '暂无有效数据'} · ${scale}`}>
								<span>{metric.label}</span>
								<strong className={tone}>{available ? `${metric.signed && change > 0 ? '+' : ''}${change.toFixed(2)}` : '--'}</strong>
								<em>{available ? '%' : ''}</em>
								<i className={metric.signed ? 'is-signed' : undefined} aria-hidden="true">
									{available && barWidth > 0 ? <b className={tone} style={{ left: `${barStart}%`, width: `${barWidth}%` }} /> : null}
								</i>
							</li>
						);
					})}
				</ul>
			</div>
			<div className="emotion-notes is-counts">
				<span>上涨 <strong>{valid ? temperature!.up : '--'}</strong></span>
				<span>下跌 <strong>{valid ? temperature!.down : '--'}</strong></span>
				<span>平盘 <strong>{valid ? temperature!.flat : '--'}</strong></span>
			</div>
		</>
	);
}

// 盘中判断：两个 0–100% 比率，数值在前、刻度在后，不与涨跌配色混用。
function IntradayMeters({ intraday }: { intraday: PatrolIntraday }) {
	const breadth = intradaySummary(intraday.summary, intraday.status);
	const risk = Number.isFinite(intraday.risk_score) ? Math.round(intraday.risk_score) : null;
	const ratios = [
		{ label: '高位股下跌率', value: intraday.high_down_rate, tone: 'is-risk' },
		{ label: '高位股走弱率', value: intraday.high_weak_rate, tone: 'is-warn' },
	];
	return (
		<div className="intraday">
			<div className="intraday-top">
				<span className="patrol-badge">{intraday.status}</span>
				{breadth ? <span className="patrol-badge is-soft">{breadth}</span> : null}
				{risk !== null ? <span className="intraday-risk">风险分 <b>{risk}</b></span> : null}
			</div>
			<div className="meters">
				{ratios.map((row) => {
					const ratio = Math.max(0, Math.min(1, Number.isFinite(row.value) ? row.value : 0));
					return (
						<div className={`meter ${row.tone}`} key={row.label}>
							<div className="meter-head">
								<span>{row.label}</span>
								<strong>{`${(ratio * 100).toFixed(1)}%`}</strong>
							</div>
							<i>
								<b style={{ width: `${ratio * 100}%` }} />
								<em style={{ left: '25%' }} />
								<em style={{ left: '50%' }} />
								<em style={{ left: '75%' }} />
							</i>
						</div>
					);
				})}
			</div>
			{(intraday.limit_up != null || intraday.max_streak != null || intraday.previous_max_streak != null) && (
				<p className="intraday-foot">
					{intraday.limit_up != null && <span>涨停 <b>{intraday.limit_up}</b></span>}
					{intraday.max_streak != null && <span>最高 <b>{intraday.max_streak}</b> 板</span>}
					{intraday.previous_max_streak != null && <span>上日 <b>{intraday.previous_max_streak}</b> 板</span>}
				</p>
			)}
		</div>
	);
}

// 资金：净流出在左、净流入在右，两侧共用一条中轴与同一最大绝对值，长度可以直接对比。
function FlowTornado({ board }: { board?: PatrolFlowBoard | null }) {
	if (!board || (!board.inflow?.length && !board.outflow?.length)) return null;
	const inflow = board.inflow ?? [];
	const outflow = board.outflow ?? [];
	const maxAbs = Math.max(0, ...[...inflow, ...outflow].map((item) => Math.abs(item.net_inflow)));
	const width = (value: number) => `${maxAbs ? (Math.abs(value) / maxAbs) * 100 : 0}%`;
	const label = (items: PatrolFlowItem[]) => items.map((item) => `${item.name} ${formatMoney(item.net_inflow)}`).join('，');
	return (
		<div className="tornado">
			{outflow.length > 0 && (
				<div className="tornado-side is-out">
					<header>{`净流出 · ${outflow.length}`}</header>
					<ul aria-label={label(outflow)}>
						{outflow.map((item) => (
							<li key={item.name}>
								<span className="t-name">{item.name}</span>
								<em className="t-value">{formatMoney(item.net_inflow)}</em>
								<span className="t-bar">
									<i style={{ width: width(item.net_inflow) }} />
								</span>
							</li>
						))}
					</ul>
				</div>
			)}
			{inflow.length > 0 && (
				<div className="tornado-side is-in">
					<header>{`净流入 · ${inflow.length}`}</header>
					<ul aria-label={label(inflow)}>
						{inflow.map((item) => (
							<li key={item.name}>
								<span className="t-bar">
									<i style={{ width: width(item.net_inflow) }} />
								</span>
								<em className="t-value">{formatMoney(item.net_inflow)}</em>
								<span className="t-name">{item.name}</span>
							</li>
						))}
					</ul>
				</div>
			)}
		</div>
	);
}

// 题材涨跌：同一批概念样本按即时涨跌幅排序，领涨/领跌各取前五，条形按同一最大绝对值缩放。
function ThemeMoves({ board }: { board: PatrolFlowBoard }) {
	const seen = new Set<string>();
	const items: PatrolFlowItem[] = [];
	for (const item of [...(board.inflow ?? []), ...(board.outflow ?? [])]) {
		if (seen.has(item.name)) continue;
		seen.add(item.name);
		items.push(item);
	}
	const ups = items.filter((item) => item.change_percent > 0).sort((a, b) => b.change_percent - a.change_percent);
	const downs = items.filter((item) => item.change_percent < 0).sort((a, b) => a.change_percent - b.change_percent);
	const max = Math.max(0.01, ...items.map((item) => Math.abs(item.change_percent)));
	if (!ups.length && !downs.length) return <p className="patrol-empty">暂无题材涨跌数据</p>;
	// 单边缺失时不做半栏留白：把有数据的一侧铺满并显示更多行。
	const single = !ups.length || !downs.length;
	const take = single ? 6 : 5;
	return (
		<div className={`move-board${single ? ' is-single' : ''}`}>
			{ups.length > 0 && (
				<div className="move-col is-up">
					<span className="move-cap">领涨 · {Math.min(take, ups.length)}</span>
					<ul>{ups.slice(0, take).map((item) => <MoveRow key={item.name} item={item} max={max} />)}</ul>
				</div>
			)}
			{downs.length > 0 && (
				<div className="move-col is-down">
					<span className="move-cap">领跌 · {Math.min(take, downs.length)}</span>
					<ul>{downs.slice(0, take).map((item) => <MoveRow key={item.name} item={item} max={max} />)}</ul>
				</div>
			)}
		</div>
	);
}

function MoveRow({ item, max }: { item: PatrolFlowItem; max: number }) {
	const inflow = item.net_inflow / 1e8;
	return (
		<li title={`${item.name} ${formatPercent(item.change_percent)} · 主力净流入 ${inflow >= 0 ? '+' : ''}${inflow.toFixed(2)} 亿`}>
			<span>{item.name}</span>
			<i><b style={{ width: `${Math.max(3, (Math.abs(item.change_percent) / max) * 100)}%` }} /></i>
			<em>{formatPercent(item.change_percent)}</em>
		</li>
	);
}

function FactsView({ facts, intradayFallback, onNavigate }: { facts: PatrolFacts; intradayFallback?: { intraday: PatrolIntraday; label: string } | null; onNavigate?: (target: CockpitTarget, subView?: string) => void }) {
	const { temperature, limit_up: limitUp } = facts;
	const temperatureMissing = facts.sources?.find((source) => source.name === '市场温度')?.error || '该快照未包含市场温度';
	// 实时采集只在盘中给出盘中判断；非盘中时段回退到最近一次巡查快照，卡片不消失、明确标注非实时。
	const liveIntraday = facts.intraday;
	const intraday = liveIntraday ?? intradayFallback?.intraday;
	const [flowTab, setFlowTab] = useState<'industry' | 'concept'>('industry');
	const [newsExpanded, setNewsExpanded] = useState(false);
	const overseas = (facts.overseas ?? []).filter(
		(item) => !OMITTED_OVERSEAS_CODES.has(item.code.toUpperCase()) && !OMITTED_OVERSEAS_NAMES.has(item.name),
	);
	const cn = facts.cn_indexes ?? [];
	const hasIndexes = Boolean(overseas.length || cn.length);
	const indexMax = Math.max(0, ...[...overseas, ...cn].map((item) => Math.abs(item.change_percent || 0)));
	// AI 早报可读取更多新闻，固定快讯卡保留原来的 15 条展示规模。
	const news = (facts.news ?? []).slice(0, 15);
	// 题材涨跌用按涨跌幅排序的取样（concept_moves），资金榜样本只按净流入取两端，
	// 领跌侧常常凑不满；老版本后端没有该字段时回落到资金榜。
	const theories = facts.concept_moves ?? facts.concept_flows;
	const theoryCount = new Set([...(theories?.inflow ?? []), ...(theories?.outflow ?? [])].map((item) => item.name)).size;
	// 同一行只剩一张卡时让它占满整行，避免半行留白。
	const ladderWide = !intraday;
	const intradayWide = !limitUp;
	// subView 落到行情总览的某个模块：市场核心指数 / 行业资金 / 资金流向等。
	const open = (target: CockpitTarget, subView?: string, label?: string) =>
		onNavigate ? { onOpen: () => onNavigate(target, subView), openLabel: label ?? cockpitTargetLabels[target] } : {};
	// 行业资金与概念资金共用一张卡，用分段开关切换维度；当前维度无数据时回落到有数据的一侧。
	const flowTabs = ([
		{ key: 'industry' as const, label: '行业', board: facts.industry_flows },
		{ key: 'concept' as const, label: '概念', board: facts.concept_flows },
	]).filter((tab) => tab.board?.inflow?.length || tab.board?.outflow?.length);
	const activeFlow = flowTabs.find((tab) => tab.key === flowTab) ?? flowTabs[0];
	return (
		<div className="patrol-facts">
			{hasIndexes && (
				<Fact title="指数" icon={<Activity size={15} aria-hidden="true" />} wide {...open('market', 'core-indexes', '市场核心指数')}>
					<div className={`index-groups${overseas.length && cn.length ? '' : ' is-single'}`}>
						<IndexGroup caption="海外" items={overseas} maxAbs={indexMax} />
						<IndexGroup caption="A 股" items={cn} maxAbs={indexMax} />
					</div>
				</Fact>
			)}

			{limitUp && (
				<Fact title="涨停梯队" icon={<BarChart3 size={15} aria-hidden="true" />} source={`${limitUp.trade_date} · ${limitUp.session_status}`} wide={ladderWide} className="is-ladder" {...open('limit-up')}>
					<LadderColumns limitUp={limitUp} previousMax={intraday?.previous_max_streak} />
				</Fact>
			)}

			<Fact
				title="市场温度"
				icon={<Gauge size={15} aria-hidden="true" />}
				source={temperature ? `${temperature.trade_date} · 抓取 ${clockText(temperature.fetched_at)}` : '数据未就绪'}
				badge={temperature
					? <span className={`patrol-badge ${temperature.stale ? 'is-warn' : 'is-soft'}`} title={temperature.warning || temperature.source}>{temperature.stale ? '缓存快照' : temperature.session_status}</span>
					: <span className="patrol-badge is-warn">暂无数据</span>}
				{...open('limit-up')}
			>
				<TemperatureGauge temperature={temperature} missing={temperatureMissing} />
			</Fact>

			{intraday && (
				<Fact
					title="盘中判断"
					icon={<Compass size={15} aria-hidden="true" />}
					source={liveIntraday ? undefined : `${intradayFallback!.label} · 非实时`}
					wide={intradayWide}
					{...open('limit-up')}
				>
					<IntradayMeters intraday={intraday} />
				</Fact>
			)}

			{theoryCount > 0 && (
				<Fact title="题材涨跌" icon={<TrendingUp size={15} aria-hidden="true" />} source={`概念资金样本 · ${theoryCount} 个题材`} wide={intradayWide} {...open('themes')}>
					<ThemeMoves board={theories!} />
				</Fact>
			)}

			{activeFlow && (
				<Fact
					title="资金流向"
					icon={<ArrowLeftRight size={15} aria-hidden="true" />}
					wide
					centerBadge
					// 行业维度跳行情总览的「行业资金」，概念维度跳「资金流向」。
					{...open('market', activeFlow.key === 'concept' ? 'sector-flow' : 'industry-flow', activeFlow.key === 'concept' ? '行情总览 · 资金流向' : '行情总览 · 行业资金')}
					badge={
						flowTabs.length > 1 ? (
							// 整卡可点跳转行情总览，开关区域必须拦住点击与回车，避免切换维度时误跳页。
							// 滑块按档位等分平移，与行情总览的分段控件同一套视觉。
							<div
								className="flow-switch"
								role="tablist"
								aria-label="资金流向维度"
								onClick={(event) => event.stopPropagation()}
								onKeyDown={(event) => event.stopPropagation()}
							>
								<span
									className="flow-switch-thumb"
									aria-hidden="true"
									style={{ transform: `translateX(${Math.max(0, flowTabs.findIndex((tab) => tab.key === activeFlow.key)) * 100}%)` }}
								/>
								{flowTabs.map((tab) => (
									<button
										key={tab.key}
										type="button"
										role="tab"
										aria-selected={tab.key === activeFlow.key}
										className={tab.key === activeFlow.key ? 'active' : ''}
										onClick={() => setFlowTab(tab.key)}
									>
										{tab.label}
									</button>
								))}
							</div>
						) : null
					}
				>
					<FlowTornado board={activeFlow.board} />
				</Fact>
			)}

			{news.length > 0 && (
				<Fact title="快讯" icon={<Newspaper size={15} aria-hidden="true" />} source={`${news.length} 条`} wide {...open('market')}>
					<ol className="news-timeline">
						{(newsExpanded ? news : news.slice(0, 6)).map((item, index) => (
							<li key={`${item.title}-${index}`}>
								<time>{item.published_at || '--'}</time>
								<span>{item.title}</span>
							</li>
						))}
					</ol>
					{news.length > 6 && (
						<button type="button" className="news-timeline-toggle" aria-expanded={newsExpanded} onClick={() => setNewsExpanded((current) => !current)}>
							{newsExpanded ? <>收起快讯<ChevronUp size={13} aria-hidden="true" /></> : <>展开全部 {news.length} 条快讯<ChevronDown size={13} aria-hidden="true" /></>}
						</button>
					)}
				</Fact>
			)}
		</div>
	);
}

export function CockpitPatrolPanel(props: Props) {
	return (
		<PanelErrorBoundary title="AI 巡查">
			<CockpitPatrolContent {...props} />
		</PanelErrorBoundary>
	);
}

function CockpitPatrolContent({ config, refreshKey }: Props) {
	const patrol = useCockpitPatrol(config, refreshKey);
	const [pickedPhase, setPickedPhase] = useState<PatrolPhaseKey | null>(null);
	const [selectedID, setSelectedID] = useState<string>('');
	const [narrativeOpen, setNarrativeOpen] = useState(false);
	const narrativeContentID = useId();
	const [timelineOpen, setTimelineOpen] = useState(false);

	const currentPhase = patrol.status?.phase;
	const followPhase: PatrolPhaseKey = currentPhase === 'intraday' || currentPhase === 'post_close' ? currentPhase : currentPhase === 'pre_open' ? 'pre_open' : 'post_close';
	const activePhase: PatrolPhaseKey = pickedPhase ?? followPhase;

	const sessionDate = patrol.status?.session_date ?? '';
	const timeline = useMemo(() => sessionIntradayBriefs(patrol.briefs, sessionDate), [patrol.briefs, sessionDate]);
	const phaseBriefs = useMemo(() => patrol.briefs.filter((brief) => brief.phase === activePhase), [patrol.briefs, activePhase]);

	const selected: PatrolBrief | null = useMemo(() => {
		const byID = phaseBriefs.find((brief) => brief.id === selectedID);
		return byID ?? latestBriefFor(patrol.briefs, activePhase);
	}, [patrol.briefs, phaseBriefs, selectedID, activePhase]);

	// 默认只显示当天最近若干次盘中巡查，展开后回到全天；当天条数不多时不做折叠。
	const foldedTimeline = useMemo(
		() => foldTimeline(timeline, TIMELINE_FOLD_LIMIT, timelineOpen, selected?.id ?? ''),
		[timeline, timelineOpen, selected?.id],
	);

	useEffect(() => {
		setSelectedID('');
	}, [activePhase]);

	// 换到新交易日就收回到默认的最近若干次，不让上一天展开的列表延续过来。
	useEffect(() => {
		setTimelineOpen(false);
	}, [sessionDate]);

	const notice = selected ? narrativeNotice(selected) : null;
	// 已核对通过时不占一条横幅，只在叙述标题旁保留一个状态标签；只有未生成或失败时才需要整行说明。
	const noticeWorthBanner = Boolean(notice) && !(selected?.narrative_status === 'ready' && !selected?.unverified_numbers?.length);
	const verified = selected?.narrative_status === 'ready' && !selected?.unverified_numbers?.length;
	const narrative = selected?.narrative ? patrolNarrativeText(selected.narrative) : '';
	const snapshot = useMemo(() => parseNarrativeSnapshot(narrative), [narrative]);
	const report = useMemo(() => parseNarrativeReport(narrative, selected?.phase), [narrative, selected?.phase]);
	const structured = snapshot !== null || report !== null;
	const collapsible = structured || narrative.length > 240;
	// 盘前与盘后先展示一句话摘要，完整章节按需展开；盘中保持原有默认状态。
	useEffect(() => {
		setNarrativeOpen(narrativeInitiallyExpanded(selected?.phase, snapshot !== null));
	}, [selected?.id, selected?.phase, snapshot !== null]);
	const evidence = useMemo(() => narrativeEvidence(selected?.facts, selected?.phase), [selected?.facts, selected?.phase]);
	// 起止时间同分钟时只显示一次，避免「10:10 – 10:10」这种重复读数。
	const startText = clockText(selected?.started_at);
	const endText = selected?.finished_at ? clockText(selected.finished_at) : '';
	const windowText = endText && endText !== startText ? `${startText} – ${endText}` : '';
	// 后端的下次巡查标签已经带时间（如「盘中巡查 10:40」），不要再拼一次时间。
	const nextRunTime = patrol.status?.next_run_at ? clockText(patrol.status.next_run_at) : '';
	const nextRunLabel = patrol.status?.next_run_label || '';
	const nextRun = nextRunLabel.includes(nextRunTime) ? nextRunLabel : [nextRunTime, nextRunLabel].filter(Boolean).join(' · ') || '--';
	const runPhase: PatrolPhaseKey = followPhase;
	// 选项同时表达开关和频率，未返回的设置保持未知。
	const autoOn = patrol.status?.auto_patrol_enabled === true;
	const intervalMinutes = patrol.status?.interval_minutes;
	const patrolSetting = patrol.status?.auto_patrol_enabled === false ? 'off' : autoOn && intervalMinutes && patrolIntervalMinutes.some((minutes) => minutes === intervalMinutes) ? String(intervalMinutes) : '';
	const PatrolSwitchIcon = patrol.status?.auto_patrol_enabled === false ? ToggleLeft : autoOn ? ToggleRight : Power;
	const patrolHint = !patrol.status ? ' · 读取中' : autoOn ? ` · 下次 ${nextRun}${patrol.status.ai_available ? '' : ' · AI 不可用'}` : '';
	const nextIntraday = intradayNextRunTime(autoOn, patrol.status?.next_run_at, nextRunLabel);

	if (!config) return null;

	return (
		<section className="patrol" aria-label="AI 巡查">
			{/* 工具栏在主区滚动时保持可见：阶段页签与「立即巡查」是高频操作。 */}
			<div className="patrol-toolbar">
				<header className="patrol-status">
					<div className="patrol-status-main">
						<span className={`patrol-phase phase-${currentPhase || 'rest'}`}>{patrolPhaseLabel(currentPhase || 'rest')}</span>
						<div>
							<strong><Bot size={16} aria-hidden="true" />AI 自动巡查</strong>
							<small>
								会话 {sessionDate || '--'}{patrol.status && !patrol.status.trading_day ? ' · 休市' : ''}
								{patrolHint}
							</small>
						</div>
					</div>
					<div className="patrol-status-side">
						<div className="patrol-frequency" title="选择频率开启自动巡查，选择“巡查关闭”停止定时执行；午休 11:30–13:00 暂停自动巡查；重启后盘中频率恢复 30 分钟/次">
							<MonitorSelect
								ariaLabel="自动巡查设置"
								indicator={<PatrolSwitchIcon size={14} aria-hidden="true" />}
								value={patrolSetting}
								placeholder="--"
								options={patrolFrequencyOptions}
								disabled={!patrol.status || patrol.savingSetting}
								onChange={(value) => void patrol.changeSetting(value === 'off' ? 'off' : Number(value) as PatrolIntervalMinutes)}
							/>
						</div>
						<button type="button" className="patrol-run" disabled={patrol.starting || patrol.running || !currentPhase} onClick={() => void patrol.start(runPhase)}>
							{patrol.running ? <LoaderCircle className="spin" size={14} aria-hidden="true" /> : <Play size={14} aria-hidden="true" />}
							{patrol.running ? '巡查进行中' : `立即${patrolPhaseLabel(runPhase)}巡查`}
						</button>
					</div>
				</header>

				<div className="patrol-tabs" role="tablist" aria-label="巡查阶段">
					{/* 选中态用白色滑块平移表示（档位等分），与行情总览的分段控件同一套视觉。 */}
					<span
						className="patrol-tabs-thumb"
						aria-hidden="true"
						style={{ transform: `translateX(${Math.max(0, patrolPhases.findIndex((item) => item.phase === activePhase)) * 100}%)` }}
					/>
					{patrolPhases.map((item) => {
						const latest = latestBriefFor(patrol.briefs, item.phase);
						return (
							<button
								type="button"
								role="tab"
								aria-selected={activePhase === item.phase}
								key={item.phase}
								className={activePhase === item.phase ? 'active' : ''}
								onClick={() => setPickedPhase(item.phase)}
							>
								{item.label}
								<small>{item.phase === 'intraday' && nextIntraday ? `下次 ${nextIntraday}` : item.phase === 'intraday' && patrolSetting === 'off' ? 'AI巡查已关闭' : latest ? `最近 ${clockText(latest.started_at)}` : '暂无记录'}</small>
							</button>
						);
					})}
				</div>
			</div>

			<div className="patrol-body">
				{activePhase === 'intraday' && (timeline.length > 0 || (autoOn && nextIntraday)) && (
					<ol className="patrol-timeline" aria-label="今日盘中巡查时间线">
						{foldedTimeline.hidden > 0 && (
							<li>
								<button type="button" className="patrol-timeline-more" onClick={() => setTimelineOpen(true)}>
									更早 {foldedTimeline.hidden} 次
								</button>
							</li>
						)}
						{foldedTimeline.visible.map((brief) => (
							<li key={brief.id}>
								<button type="button" className={selected?.id === brief.id ? 'active' : ''} onClick={() => setSelectedID(brief.id)}>
									<Clock3 size={12} aria-hidden="true" />
									{clockText(brief.started_at)}
									<em className={brief.status === 'failed' ? 'is-fail' : ''}>{brief.status === 'running' ? '进行中' : brief.status === 'failed' ? '失败' : triggerText[brief.trigger] || brief.trigger}</em>
								</button>
							</li>
						))}
						{timelineOpen && timeline.length > TIMELINE_FOLD_LIMIT && (
							<li>
								<button type="button" className="patrol-timeline-more" onClick={() => setTimelineOpen(false)}>
									收起
								</button>
							</li>
						)}
						{autoOn && nextIntraday && <li><span className="patrol-timeline-next" data-next-run-at={patrol.status?.next_run_at} aria-label={`下次盘中巡查 ${nextIntraday}`}><Clock3 size={12} aria-hidden="true" />{nextIntraday}<em>待巡查</em></span></li>}
					</ol>
				)}
				{patrol.error && <p className="patrol-error"><AlertTriangle size={14} aria-hidden="true" />{patrol.error}</p>}

				{!selected && (
					<p className="patrol-empty">
						{patrol.loading ? '正在读取巡查记录…' : `暂无${patrolPhaseLabel(activePhase)}巡查记录，计划时间到达后自动生成。`}
					</p>
				)}

				{selected && (
					<article className="patrol-brief">
						<header>
							<div className="patrol-brief-head">
								<strong><Clock3 size={15} aria-hidden="true" />{selected.label}</strong>
								<span>{triggerText[selected.trigger] || selected.trigger}</span>
								{windowText ? <span>{windowText}</span> : null}
							</div>
							{selected.status === 'running' && <LoaderCircle className="spin" size={16} aria-hidden="true" />}
						</header>

						{selected.caveat && <p className="patrol-notice tone-warn">{selected.caveat}</p>}

						{noticeWorthBanner && notice && <p className={`patrol-notice tone-${notice.tone}`} title={selected.unverified_numbers?.length ? `待核对原始数值：${selected.unverified_numbers.join('、')}` : undefined}>{notice.text}</p>}

						{/* 巡查面板只留结论：图表与快讯交给下方固定模块，按分钟级刷新实时数据。 */}
						{narrative && (
							<section className="patrol-narrative-block">
								<header>
									<div className="patrol-narrative-title">
										<Sparkles size={14} aria-hidden="true" />
										<h4>AI 叙述</h4>
										{verified && <span className="patrol-verify" title={narrativeVerifyRule}>数值已核对</span>}
									</div>
									{collapsible && (
										<button
											type="button"
											className="patrol-narrative-toggle"
											aria-expanded={narrativeOpen}
											aria-controls={narrativeContentID}
											title={`全文 ${narrative.length} 字`}
											onClick={() => setNarrativeOpen((open) => !open)}
										>
											{narrativeOpen ? '收起' : structured ? '展开详情' : '展开全文'}
											{narrativeOpen ? <ChevronUp size={13} aria-hidden="true" /> : <ChevronDown size={13} aria-hidden="true" />}
										</button>
									)}
								</header>

								{snapshot ? (
									<div className="patrol-narrative" id={narrativeContentID}>
										<NarrativeSnapshot snapshot={snapshot} expanded={narrativeOpen} brief={selected} />
									</div>
								) : report ? (
									<div className="patrol-narrative" id={narrativeContentID}>
										<NarrativeReport report={report} expanded={narrativeOpen} />
									</div>
								) : narrativeOpen || !collapsible ? (
									<div className="patrol-narrative" id={narrativeContentID}>
										<Narrative markdown={narrative} />
									</div>
								) : (
									<div className="patrol-narrative is-preview" id={narrativeContentID}>
										<NarrativePreview markdown={narrative} />
									</div>
								)}
								{evidence.length > 0 && (
									<p className="patrol-narrative-sources">
										<span>依据</span>
										{evidence.map((name) => <em key={name}>{name}</em>)}
									</p>
								)}
							</section>
						)}

						{!narrative && (selected.narrative_status === 'failed' || selected.narrative_status === 'running') && (
							<p className="patrol-empty">{narrativeFallback(selected.narrative_status)}</p>
						)}
					</article>
				)}
			</div>
		</section>
	);
}

export function intradayNextRunTime(enabled: boolean, nextRunAt?: string, nextRunLabel?: string): string {
	if (!enabled || !nextRunAt || !nextRunLabel?.includes('盘中')) return '';
	const time = clockText(nextRunAt);
	return time === '--' ? '' : time;
}

const SNAPSHOT_FIELDS = ['市场状态', '较上次变化', '资金方向', '主要风险', '接下来盯什么'] as const;

export function narrativeInitiallyExpanded(phase: PatrolBrief['phase'] | undefined, snapshot: boolean): boolean {
	return phase === 'pre_open' || (phase !== 'post_close' && snapshot);
}

type NarrativeReportData = { label: string; summary: string; body: string; grouped: boolean };

// 只提取模型明确提供的定调，不根据报告正文推测市场结论；旧记录全文仍可展开。
export function parseNarrativeReport(markdown: string, phase: PatrolBrief['phase'] | undefined): NarrativeReportData | null {
	if (!markdown || (phase !== 'pre_open' && phase !== 'post_close')) return null;
	const label = phase === 'pre_open' ? '盘前定调' : '收盘定调';
	const lines = markdown.trim().split('\n');
	const lead = /^(?:[-*]\s+)?(?:\*\*)?(盘前定调|收盘定调)(?:\*\*)?\s*[：:](?:\*\*)?\s*(.+)$/.exec(lines[0]);
	if (!lead || lead[1] !== label) return { label, summary: '--（未提供一句话总结）', body: markdown, grouped: phase === 'post_close' };
	const summary = lead[2].match(/^.*?[。！？!?](?:[”」])?/)?.[0] ?? lead[2];
	// 长定调只把第一句用于收起态，展开时保留整个原段，避免遗漏其余事实或来源限制。
	const body = summary === lead[2] ? lines.slice(1).join('\n').trim() : markdown;
	return { label, summary, body, grouped: phase === 'post_close' };
}

export function NarrativeReport({ report, expanded }: { report: NarrativeReportData; expanded: boolean }) {
	return (
		<div className="nv nv-report">
			<dl className="nv-snapshot">
				<div className="is-market">
					<dt className="nv-market-label">{report.label}</dt>
					<dd><strong className="nv-market-state" title={report.summary}>{renderInline(report.summary, 'report-state', true)}</strong></dd>
				</div>
			</dl>
			{expanded && report.body && (report.label === '盘前定调'
				? <PreOpenNarrative markdown={report.body} />
				: <Narrative markdown={report.body} grouped={report.grouped} />)}
		</div>
	);
}

// 提示词不写总标题；模型直接从第一节开始时，不能把节标题误删为重复标题。
export function patrolNarrativeText(markdown: string): string {
	// 三时段共用显示入口，仅过滤已知聊天尾注与重复快照说明，不改写历史记录。
	const text = markdown.replace(/(^|\r?\n)(?:[ \t]*-{3,}[ \t]*\r?\n(?:[ \t]*\r?\n)*)?[ \t]*(?:我是[ \t]*Hermes[，,]|顺带一句[：:]\s*这是你第一次用我[，,])[^\n]*\/help[^\n]*个人偏好[^\n]*(?:以后再说都行|以后再说(?:都)?完全可以)[。.]?[ \t]*(?=\r?\n|$)/g, '$1')
		.replace(/^[^\r\n]+/gm, (line) => isNarrativePresentationNote(line) ? '' : line)
		.replace(/本(?:简报|报告)仅用于[^。！？\r\n]*不构成投资建议[。.]?/g, '').trimEnd();
	return /^\s*#{2,3}\s+[一二三四五六七八九十]+[、.:：]/.test(text) ? text : stripLeadingTitle(text);
}

function isNarrativePresentationNote(text: string): boolean {
	const plain = text.replace(/\*\*/g, '').trim();
	// Only omit known boilerplate. A provenance heading alone cannot tell us
	// whether the line contains a date restriction or a cross-session warning.
	return /^本(?:简报|报告)仅用于[^。！？\r\n]*不构成投资建议[。.]?$/.test(plain)
		|| /^数据时效说明[：:]\s*仅为盘中快照[。.]?$/.test(plain)
		|| /^以上关联均(?:属|为)推断，仅依据新闻能直接支持的方向，不推定主线或龙头；本次未提供个股、产业链环节及对应行情，故不列标的[。.]?$/.test(plain);
}

type SnapshotField = (typeof SNAPSHOT_FIELDS)[number] | '数据缺口';
type NarrativeSnapshotData = { fields: Array<{ label: string; text: string }>; gap: string | null; remainder: string };

// 旧简报只省去独立的情绪分数比较句，保留温度及其他真实数据缺口。
function compactNarrativeGap(text: string | undefined): string | null {
	if (text === undefined) return null;
	const clauses = text.match(/[^；;。]+[；;。]?/g) ?? [];
	const compact = clauses.filter((clause) => !(
		/^\s*情绪周期[^；;。]*\d+(?:\.\d+)?\s*分/.test(clause)
		&& !/失败|缺失|未接入|不可用|不足/.test(clause)
	)).join('').trim();
	return compact.replace(/[；;]$/, '。') || null;
}

// 只识别模型明确输出的字段，不根据正文关键词推导市场状态；旧记录仍走原文渲染。
export function parseNarrativeSnapshot(markdown: string): NarrativeSnapshotData | null {
	// 分章节的早报/复盘即使提到「市场状态」，也应保留完整章节与表格。
	if (/^\s*#{2,3}\s+/m.test(markdown)) return null;
	const values = new Map<SnapshotField, string>();
	const remainder: string[] = [];
	for (const raw of markdown.split('\n')) {
		if (isNarrativePresentationNote(raw)) continue;
		const line = raw.trim()
			.replace(/^(?:[-*]\s+|\d+[.)]\s+)/, '')
			.replace(/^\*\*([^*]+)\*\*\s*[：:]\s*/, '$1：')
			.replace(/^\*\*([^*]+[：:])\*\*\s*/, '$1');
		const match = /^(市场状态|较上次变化|资金方向|主要风险|接下来盯什么|数据缺口)[：:]\s*(.*)$/.exec(line);
		if (!match) {
			remainder.push(raw);
			continue;
		}
		const label = match[1] as SnapshotField;
		// 重复字段可能含互相冲突的判断，保留完整原文，避免覆盖任何一项。
		if (values.has(label)) return null;
		values.set(label, match[2] || '--');
	}
	if (!values.has('市场状态')) return null;
	return {
		fields: SNAPSHOT_FIELDS.map((label) => ({ label, text: values.get(label) ?? '--' })),
		gap: compactNarrativeGap(values.get('数据缺口')),
		remainder: remainder.join('\n').trim(),
	};
}

export function NarrativeSnapshot({ snapshot, expanded = true, brief }: { snapshot: NarrativeSnapshotData; expanded?: boolean; brief?: PatrolBrief }) {
	const icons = [Activity, ArrowLeftRight, BarChart3, AlertTriangle, Compass];
	// 巡查原文描述的是采集当时；无温度事实的旧记录不能继续宣称缓存可用。
	const unsupportedCache = Boolean(brief && !brief.facts.temperature && snapshot.gap && /市场温度[^；;。]*(?:沿用|使用|现用|基于|以)[^；;。]*(?:缓存|快照)/.test(snapshot.gap));
	const gap = unsupportedCache ? snapshot.gap!.replace(
		/市场温度[^；;。]*(?:缓存|快照)[^；;。]*[；;。]?(?:\s*该时间[^；;。]*[；;。]?)?/,
		'市场温度：该次采集无可用读数，原文引用的旧缓存没有该次事实支持，不能据此判断涨跌分布。',
	) : snapshot.gap;
	const remainderLines = snapshot.remainder.split('\n');
	const isNote = (line: string) => /^本简报仅用于.*不构成投资建议[。.]?$/.test(line.trim());
	const remainder = remainderLines.filter((line) => !isNote(line)).join('\n').trim();
	return (
		<div className="nv">
			<dl className="nv-snapshot">
				{snapshot.fields.slice(0, expanded ? snapshot.fields.length : 1).map((field, index) => {
					const Icon = icons[index] ?? Compass;
					return (
						<div key={field.label} className={index === 0 ? 'is-market' : `nv-snapshot-item${index === 3 ? ' is-risk' : ''}${index === 4 ? ' is-watch' : ''}`}>
							<dt className={index === 0 ? 'nv-market-label' : undefined}>
								<span className="nv-snapshot-icon"><Icon size={14} aria-hidden="true" /></span>
								<span>{field.label}</span>
							</dt>
							<dd>
								{index === 0 ? (
									<strong className="nv-market-state" title={field.text}>{renderInline(field.text, 'snapshot-state', true)}</strong>
								) : renderInline(field.text, `snapshot-${index}`)}
							</dd>
						</div>
					);
				})}
			</dl>
			{gap !== null && <p className="nv-snapshot-gap" title={unsupportedCache ? snapshot.gap! : undefined}>
				<strong>{brief ? '巡查缺口' : '数据缺口'}</strong>
				<span>{brief && `${brief.session_date} ${clockText(brief.started_at)} 巡查：`}{renderInline(gap, 'snapshot-gap')}{brief && ' 实时采集状态见下方对应模块。'}</span>
			</p>}
			{remainder && <Narrative markdown={remainder} />}
		</div>
	);
}

function narrativeFallback(status: string): string {
	switch (status) {
		case 'failed':
			return '本次巡查的 AI 叙述生成失败，事实数据仍已保存，可在下方固定模块查看。';
		case 'running':
			return 'AI 正在生成叙述…';
		default:
			return '本次巡查没有 AI 叙述。';
	}
}

export type NarrativeBlock =
	| { kind: 'section'; ordinal: string; title: string }
	| { kind: 'paragraph'; text: string }
	| { kind: 'list'; ordered: boolean; items: string[] }
	| { kind: 'table'; headers: string[]; rows: string[][] };

function narrativeTableCells(line: string): string[] {
	return line.trim().replace(/^\|/, '').replace(/(?<!\\)\|$/, '')
		.split(/(?<!\\)\|/).map((cell) => cell.trim().replace(/\\\|/g, '|'));
}

// 叙述来自固定提示词模板（小标题 + 自然段 + 少量列表），这里按块解析成可排版的结构，
// 不引第三方渲染器，才能给标题、数字与来源标注分别上样式。
function parseNarrative(markdown: string): NarrativeBlock[] {
	const blocks: NarrativeBlock[] = [];
	const lines = markdown.split('\n');
	let paragraph: string[] = [];
	let list: { ordered: boolean; items: string[] } | null = null;

	const flushParagraph = () => {
		if (paragraph.length) {
			blocks.push({ kind: 'paragraph', text: paragraph.join(' ') });
			paragraph = [];
		}
	};
	const flushList = () => {
		if (list) {
			blocks.push({ kind: 'list', ordered: list.ordered, items: list.items });
			list = null;
		}
	};

	for (let lineIndex = 0; lineIndex < lines.length; lineIndex++) {
		const line = lines[lineIndex].trim();
		if (isNarrativePresentationNote(line)) {
			flushParagraph();
			flushList();
			continue;
		}
		if (!line) {
			flushParagraph();
			flushList();
			continue;
		}
		const separator = lines[lineIndex + 1]?.trim() ?? '';
		if (line.includes('|') && separator.includes('|')) {
			const headers = narrativeTableCells(line);
			const delimiters = narrativeTableCells(separator);
			if (headers.length === delimiters.length && delimiters.every((cell) => /^:?-{3,}:?$/.test(cell))) {
				flushParagraph();
				flushList();
				const rows: string[][] = [];
				lineIndex++;
				while (lineIndex + 1 < lines.length && lines[lineIndex + 1].trim().includes('|')) {
					const cells = narrativeTableCells(lines[lineIndex + 1]);
					// 未转义的额外竖线保留在最后一格，避免静默丢弃模型原文。
					rows.push(headers.map((_, cellIndex) => cellIndex === headers.length - 1 ? cells.slice(cellIndex).join(' | ') : cells[cellIndex] ?? ''));
					lineIndex++;
				}
				blocks.push({ kind: 'table', headers, rows });
				continue;
			}
		}
		const heading = /^#{2,3}\s+(.+)$/.exec(line);
		if (heading) {
			flushParagraph();
			flushList();
			const ordinal = /^([一二三四五六七八九十]+)[、.:：]?\s*(.+)$/.exec(heading[1]);
			blocks.push(ordinal
				? { kind: 'section', ordinal: ordinal[1], title: ordinal[2] }
				: { kind: 'section', ordinal: '', title: heading[1] });
			continue;
		}
		const ordered = /^\d+[.)]\s+/.test(line);
		const bullet = /^[-*]\s+/.test(line);
		if (ordered || bullet) {
			flushParagraph();
			if (!list || list.ordered !== ordered) {
				flushList();
				list = { ordered, items: [] };
			}
			list.items.push(line.replace(/^(\d+[.)]|[-*])\s+/, ''));
			continue;
		}
		flushList();
		paragraph.push(line);
	}
	flushParagraph();
	flushList();
	return blocks;
}

const NARRATIVE_INLINE = /\*\*([^*]+)\*\*|（([^）]{1,32})）/g;
// 日期和时刻优先整体匹配，避免把日期里的连字符识别成跌幅；代码保留前导零。
const NARRATIVE_NUMBERS = /\d{4}[-/]\d{1,2}[-/]\d{1,2}(?:[T ]\d{1,2}:\d{2}(?::\d{2})?(?:[+-]\d{2}:\d{2}|Z)?)?|\d{1,2}:\d{2}(?::\d{2})?|[+-]?(?:\d{1,3}(?:,\d{3})+|\d+)(?:\.\d+)?(?:\s*(?:万亿|亿|万)?元)?(?:%|°|度)?/g;
// 括号里是采集来源或推断标记时做成小标签，普通括号说明保持原文。
const NARRATIVE_TAGS = ['市场温度', 'A股指数', '海外指数', '指数', '涨停梯队', '盘中情绪', '情绪周期', '行业资金', '概念资金', '龙虎榜', '快讯', '数据源', '外围', '对比上次巡查', '盘中快照', '收盘口径'];

// 直接按十进制数字进位，避免 1.005 之类的二进制浮点边界被舍成 1.00。
function roundNarrativeDecimal(token: string, fixed = false): string {
	return token.replace(/^([+-]?)([\d,]+)(?:\.(\d+))?(.*)$/, (_match, sign: string, whole: string, fraction: string | undefined, suffix: string) => {
		if (fraction === undefined && !fixed) return token;
		const cents = BigInt(whole.replace(/,/g, '') + (fraction ?? '').padEnd(2, '0').slice(0, 2))
			+ ((fraction?.[2] ?? '0') >= '5' ? 1n : 0n);
		const rounded = cents.toString().padStart(3, '0');
		let integer = rounded.slice(0, -2).padStart(whole.replace(/,/g, '').length, '0');
		if (whole.includes(',')) integer = integer.replace(/\B(?=(\d{3})+(?!\d))/g, ',');
		return `${sign === '-' && cents === 0n ? '' : sign}${integer}.${rounded.slice(-2)}${suffix}`;
	});
}

function renderNarrativeNumbers(text: string, prefix: string, context = ''): ReactNode[] {
	const nodes: ReactNode[] = [];
	let last = 0;
	for (const match of text.matchAll(NARRATIVE_NUMBERS)) {
		const index = match.index ?? 0;
		const token = match[0];
		if (index > last) nodes.push(text.slice(last, index));
		const dateOrTime = /^\d{4}[-/]\d{1,2}[-/]\d{1,2}|^\d{1,2}:\d{2}/.test(token);
		const before = (context + text.slice(0, index)).replace(/\*/g, '');
		const after = text.slice(index + token.length);
		const amount = /^([+-]?[\d,]+(?:\.\d+)?)(?:\s*(万亿|亿|万)?元)$/.exec(token);
		const unitHeader = !dateOrTime && /^[+-]?[\d,]+(?:\.\d+)?$/.test(token)
			&& /(?:资金|金额|净额|买入|卖出|流入|流出|成交额)[^。；\n]*[（(]元[）)]$/.test(context);
		const price = /(?:股价|价格|收盘价?|开盘价?|均价|每股|目标价|现价|股息)[^。；，,\n\d]{0,8}$/.test(before)
			|| /^\s*[/／]\s*股/.test(after);
		let value = token;
		let original: string | undefined;
		if ((amount || unitHeader) && !price) {
			const numeric = Number((amount?.[1] ?? token).replace(/,/g, ''));
			const multiplier = amount?.[2] === '万亿' ? 1e12 : amount?.[2] === '亿' ? 1e8 : amount?.[2] === '万' ? 1e4 : 1;
			const yuan = numeric * multiplier;
			// 大额元数可直接识别；小额必须有明确的金额语义，不能把个股价格当资金。
			const moneyContext = /(?:资金|金额|净额|流入|流出|净买|净卖|买入|卖出|成交额|营收|利润)[^。；\n\d]{0,16}$/.test(before);
			if (Number.isFinite(yuan) && (Math.abs(yuan) >= 1e4 || multiplier !== 1 || moneyContext || unitHeader)) {
				const scaled = yuan / (Math.abs(yuan) >= 1e8 ? 1e8 : 1e4);
				// 小额回到元单位，避免换算为万元后只剩 0.00。
				const useYuan = Math.abs(scaled) < 0.01;
				const unit = useYuan ? '元' : Math.abs(yuan) >= 1e8 ? '亿元' : '万元';
				value = `${token.startsWith('+') && yuan >= 0 ? '+' : ''}${roundNarrativeDecimal(String(useYuan ? yuan : scaled), true)}${unit}`;
				original = `原始金额：${token}${unitHeader ? '元' : ''}`;
			}
		}
		// 日期、时刻、股票代码和版本号保持原样，只格式化展示中的数值。
		if (!dateOrTime && !/[A-Za-z_.／/]$/.test(before) && !/^\.\d/.test(after)) value = roundNarrativeDecimal(value);
		// 范围/代码中的连接符是文本，不代表跌幅。
		const connectedSign = /^[+-]/.test(token) && /[\dA-Za-z_.／/]$/.test(before);
		const directional = !dateOrTime && !connectedSign;
		const downContext = /(?:下跌|跌停|净流出|净卖出|回落)\s*[：:为约达至]*\s*$/.test(before);
		const upContext = /(?:上涨|涨停|净流入|净买入)\s*[：:为约达至]*\s*$/.test(before);
		const tone = !directional ? '' : token.startsWith('-') ? ' is-down' : token.startsWith('+') ? ' is-up' : downContext ? ' is-down' : upContext ? ' is-up' : '';
		if (connectedSign) {
			nodes.push(value[0]);
			value = value.slice(1);
		}
		nodes.push(<b key={`${prefix}-n${index}`} className={`nv-num${tone}`} title={original}>{value}</b>);
		last = index + token.length;
	}
	if (last < text.length) nodes.push(text.slice(last));
	return nodes;
}

function renderInline(text: string, prefix: string, omitSnapshotSource = false, context = ''): ReactNode[] {
	// 模型可能只给金额数字加粗、将单位留在外面，展示时仍视为同一个金额。
	text = text.replace(/\*\*([+-]?[\d,]+(?:\.\d+)?)\*\*(\s*(?:万亿|亿|万)?元)/g, '**$1$2**');
	const nodes: ReactNode[] = [];
	let last = 0;
	for (const match of text.matchAll(NARRATIVE_INLINE)) {
		const index = match.index ?? 0;
		if (index > last) nodes.push(...renderNarrativeNumbers(text.slice(last, index), `${prefix}-${last}`, context + text.slice(0, last)));
		const [token, bold, parenthetical] = match;
		const before = context + text.slice(0, index);
		if (bold) {
			nodes.push(<strong key={`${prefix}-${index}`}>{renderInline(bold, `${prefix}-b${index}`, omitSnapshotSource, before)}</strong>);
		} else if (parenthetical !== undefined) {
			if (parenthetical.startsWith('推断')) {
				nodes.push(<span key={`${prefix}-${index}`} className="nv-tag is-infer">{renderNarrativeNumbers(parenthetical, `${prefix}-infer${index}`)}</span>);
			} else {
				// 「（A股指数、涨停梯队）」这类多来源标注拆成独立小标签，避免一颗长胶囊压住正文。
				const parts = parenthetical.split(/[、，,]/).map((part) => part.trim()).filter(Boolean);
				const sources = parts.every((part) => NARRATIVE_TAGS.some((key) => part.startsWith(key)));
				if (sources) {
					parts.forEach((part, partIndex) => {
						if (omitSnapshotSource && part.endsWith('快照')) return;
						nodes.push(<span key={`${prefix}-${index}-${partIndex}`} className="nv-tag">{renderNarrativeNumbers(part, `${prefix}-tag${index}-${partIndex}`)}</span>);
					});
				} else {
					nodes.push(...renderNarrativeNumbers(token, `${prefix}-paren${index}`, before));
				}
			}
		}
		last = index + token.length;
	}
	if (last < text.length) nodes.push(...renderNarrativeNumbers(text.slice(last), `${prefix}-${last}`, context + text.slice(0, last)));
	return nodes;
}

function NarrativeBlocks({ blocks }: { blocks: NarrativeBlock[] }) {
	return (
		<>
			{blocks.map((block, index) => {
				if (block.kind === 'table') {
					return (
						<div className="nv-table-wrap" role="region" aria-label={`叙述表格：${block.headers.join('、')}`} tabIndex={0} key={`t${index}`}>
							<table className="nv-table">
								<thead><tr>{block.headers.map((header, cellIndex) => <th scope="col" key={cellIndex}>{renderInline(header || '--', `th${index}-${cellIndex}`)}</th>)}</tr></thead>
								<tbody>{block.rows.map((row, rowIndex) => (
									<tr key={rowIndex}>{row.map((cell, cellIndex) => <td key={cellIndex}>{renderInline(cell || '--', `td${index}-${rowIndex}-${cellIndex}`, false, block.headers[cellIndex])}</td>)}</tr>
								))}</tbody>
							</table>
						</div>
					);
				}
				if (block.kind === 'section') {
					return (
						<h5 className="nv-section" key={`s${index}`}>
							{block.ordinal
								? <span className="nv-ordinal">{block.ordinal}</span>
								: <span className="nv-ordinal is-dot" aria-hidden="true">·</span>}
							<span className="nv-title">{renderInline(block.title, `title${index}`)}</span>
							<i className="nv-rule" aria-hidden="true" />
						</h5>
					);
				}
				if (block.kind === 'list') {
					return (
						<ol className={`nv-list${block.ordered ? ' is-ordered' : ''}`} key={`l${index}`}>
							{block.items.map((item, itemIndex) => (
								<li key={itemIndex}>{renderInline(item, `${index}-${itemIndex}`)}</li>
							))}
						</ol>
					);
				}
				const note = /^本简报|不构成投资建议/.test(block.text);
				return (
					<p className={`nv-p${note ? ' is-note' : ''}`} key={`p${index}`}>
						{renderInline(block.text, `p${index}`)}
					</p>
				);
			})}
		</>
	);
}

function PreOpenNarrative({ markdown }: { markdown: string }) {
	const blocks = useMemo(() => parseNarrative(markdown), [markdown]);
	const groups: NarrativeBlock[][] = [];
	for (const block of blocks) {
		if (block.kind === 'section' || groups.length === 0) groups.push([]);
		groups[groups.length - 1].push(block);
	}
	return <div className="nv nv-preopen-sections">{groups.map((group, index) => {
		const heading = group[0];
		if (heading.kind !== 'section') return <NarrativeBlocks blocks={group} key={index} />;
		const content = group.slice(1);
		const count = content.reduce((total, block) => total + (block.kind === 'table' ? block.rows.length : block.kind === 'list' ? block.items.length : 1), 0);
		const Icon = /风险|缺口/.test(heading.title) ? AlertTriangle : /消息|新闻|要闻/.test(heading.title) ? Newspaper : /外围|隔夜/.test(heading.title) ? TrendingUp : Compass;
		return <details className="nv-report-section nv-preopen-section" open={/风险|缺口/.test(heading.title)} key={index}>
			<summary className="nv-preopen-summary">
				<span className="nv-ordinal"><Icon size={13} aria-hidden="true" /></span>
				<span className="nv-title">{renderInline(heading.title, `preopen-${index}`)}</span>
				<span className="nv-preopen-count">{count} 项</span>
				<ChevronDown size={14} className="nv-preopen-chevron" aria-hidden="true" />
			</summary>
			<div className="nv nv-preopen-content"><NarrativeBlocks blocks={content} /></div>
		</details>;
	})}</div>;
}

export function Narrative({ markdown, grouped = false }: { markdown: string; grouped?: boolean }) {
	const blocks = useMemo(() => parseNarrative(markdown), [markdown]);
	if (grouped) {
		const groups: NarrativeBlock[][] = [];
		for (const block of blocks) {
			if (block.kind === 'section' || groups.length === 0) groups.push([]);
			groups[groups.length - 1].push(block);
		}
		return <div className="nv nv-report-sections">{groups.map((group, index) => group[0].kind === 'section'
			? <section className="nv-report-section" key={index}><NarrativeBlocks blocks={group} /></section>
			: <NarrativeBlocks blocks={group} key={index} />)}</div>;
	}
	return <div className="nv"><NarrativeBlocks blocks={blocks} /></div>;
}

// 播报常常整篇都是「小标题 + 列表」，一个独立自然段都没有：
// 这时 firstParagraph 为 -1，旧逻辑会把整篇当成预览返回，按钮点了看不出变化。
export function previewNarrativeBlocks(markdown: string): NarrativeBlock[] {
	const all = parseNarrative(markdown);
	const firstParagraph = all.findIndex((block) => block.kind === 'paragraph');
	if (firstParagraph >= 0) return all.slice(0, firstParagraph + 1);
	// 没有自然段时改成「首个小标题 + 它的前三条」，保证预览一定短于全文。
	const head = all.slice(0, 2);
	const tableIndex = head.findIndex((block) => block.kind === 'table');
	if (tableIndex >= 0) {
		const table = head[tableIndex];
		if (table.kind === 'table') return [...head.slice(0, tableIndex), { ...table, rows: table.rows.slice(0, 3) }];
	}
	const listIndex = head.findIndex((block) => block.kind === 'list');
	if (listIndex < 0) return head;
	const list = head[listIndex];
	if (list.kind !== 'list') return head;
	return [...head.slice(0, listIndex), { ...list, items: list.items.slice(0, 3) }];
}

// 收起态只露首个小标题与第一段，正文由 CSS 收三行；结构与全文一致，展开时不跳版。
function NarrativePreview({ markdown }: { markdown: string }) {
	const blocks = useMemo(() => previewNarrativeBlocks(markdown), [markdown]);
	return <div className="nv is-preview"><NarrativeBlocks blocks={blocks} /></div>;
}

// 叙述用到了哪些模块：由本次记录的事实反推，只列真的采到数据的来源。
export function narrativeEvidence(facts?: PatrolFacts | null, phase?: PatrolBrief['phase']): string[] {
	if (!facts) return [];
	const list: string[] = [];
	if (facts.cn_indexes?.length || facts.overseas?.length) list.push('指数');
	if (facts.limit_up) list.push('涨停梯队');
	if (facts.intraday) list.push('盘中情绪');
	if (facts.emotion && phase !== 'post_close') list.push('情绪周期');
	if (facts.temperature) list.push('市场温度');
	if (facts.industry_flows?.inflow?.length || facts.industry_flows?.outflow?.length) list.push('行业资金');
	if (facts.concept_flows?.inflow?.length || facts.concept_flows?.outflow?.length) list.push('概念资金');
	if (facts.news?.length) list.push('快讯');
	if (facts.billboard?.items?.length) list.push('龙虎榜');
	return list;
}

// CockpitLiveModules：驾驶舱的固定模块。数据来自 /cockpit/facts 的实时采集，
// 与巡查记录解耦，按分钟级刷新，不会因为某次巡查失败而空白。
export function CockpitLiveModules({ config, refreshKey, onNavigate }: { config: BackendConfig | null; refreshKey: number; onNavigate: (target: CockpitTarget, subView?: string) => void }) {
	const live = useCockpitLiveFacts(config, refreshKey);
	const liveFacts = live.data?.facts;
	const shownFacts = liveFacts?.temperature && live.error
		? { ...liveFacts, temperature: { ...liveFacts.temperature, stale: true, warning: live.error } }
		: liveFacts;
	// 非盘中时段 /cockpit/facts 没有 intraday 读数：回退到巡查记录里最近一次盘中快照，
	// 「盘中判断」卡保持占位，盘后复盘不受影响。只在需要时才拉一次记录，不额外轮询。
	const [intradayFallback, setIntradayFallback] = useState<{ intraday: PatrolIntraday; label: string } | null>(null);
	const needsFallback = Boolean(live.data && !live.data.facts.intraday);
	useEffect(() => {
		if (!needsFallback || !config) {
			setIntradayFallback(null);
			return;
		}
		const abort = new AbortController();
		fetchPatrolBriefs(config, abort.signal)
			.then((briefs) => {
				if (!abort.signal.aborted) setIntradayFallback(latestIntradayFallback(briefs));
			})
			.catch(() => {
				if (!abort.signal.aborted) setIntradayFallback(null);
			});
		return () => abort.abort();
	}, [config, needsFallback, refreshKey]);
	// 区块标题与采集状态提示已按需求移除：整段常驻不折叠，采集失败时由下方的错误段落提示。
	return (
		<section className="cockpit-live" aria-label="实时盘面">
			{live.error && <p className="patrol-error"><AlertTriangle size={14} aria-hidden="true" />{live.error}</p>}

			{shownFacts ? (
				<FactsView facts={shownFacts} intradayFallback={intradayFallback} onNavigate={onNavigate} />
			) : (
				<p className="patrol-empty">{live.loading ? '正在读取盘面数据…' : '暂无盘面数据'}</p>
			)}
		</section>
	);
}
