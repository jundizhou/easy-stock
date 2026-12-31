import {
	Activity,
	AlertTriangle,
	Compass,
	Layers,
	LoaderCircle,
	RefreshCw,
	ShieldAlert,
	ShieldCheck,
	Sparkles,
} from 'lucide-react';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import type { BackendConfig } from '../lib/backend';
import {
	type CycleSnapshot,
	type XueZongAIPlaybook,
	type XueZongMarketAnalysis,
	fetchXueZongMarket,
	generateXueZongPlaybook,
} from '../lib/trader-models';
import { XueZongStructureChart, stateClass } from './XueZongStructureChart';

const FALLBACK_INDEXES = [
	{ symbol: '000001.SH', name: '上证指数', role: '全市场主基准' },
	{ symbol: '000985.SH', name: '中证全指', role: '全市场宽基' },
	{ symbol: '399006.SZ', name: '创业板指', role: '成长弹性基准' },
	{ symbol: '000300.SH', name: '沪深300', role: '权重机构基准' },
	{ symbol: '000852.SH', name: '中证1000', role: '中小盘情绪基准' },
	{ symbol: '399303.SZ', name: '国证2000', role: '题材宽度基准' },
	{ symbol: '000688.SH', name: '科创50', role: '硬科技基准' },
];

function formatPct(value?: number) {
	if (typeof value !== 'number' || !Number.isFinite(value)) return '--';
	return `${value > 0 ? '+' : ''}${value.toFixed(2)}%`;
}

function toneOf(value?: number) {
	if (typeof value !== 'number' || !Number.isFinite(value) || value === 0) return 'flat';
	return value > 0 ? 'up' : 'down';
}

export function XueZongMarketView({
	config,
	refreshKey,
}: {
	config: BackendConfig | null;
	refreshKey: number;
}) {
	const [symbol, setSymbol] = useState('000001.SH');
	const [chartPeriod, setChartPeriod] = useState<string>('');
	const [analysis, setAnalysis] = useState<XueZongMarketAnalysis | null>(null);
	const [loading, setLoading] = useState(false);
	const [error, setError] = useState('');

	const [playbook, setPlaybook] = useState<XueZongAIPlaybook | null>(null);
	const [aiLoading, setAiLoading] = useState(false);
	const [aiError, setAiError] = useState('');

	const seqRef = useRef(0);

	const loadData = useCallback(async (
		targetSymbol: string,
		targetPeriod: string,
		forceRefresh = false,
		signal?: AbortSignal,
	) => {
		if (!config) return;
		const reqId = ++seqRef.current;
		setLoading(true);
		setError('');
		try {
			const data = await fetchXueZongMarket(config, targetSymbol, targetPeriod || undefined, forceRefresh, signal);
			if (seqRef.current !== reqId || signal?.aborted) return;
			setAnalysis(data);
			setPlaybook(data.ai_playbook || null);
			if (!targetPeriod && data.chart?.cycle_id) {
				setChartPeriod(data.chart.cycle_id);
			}
		} catch (err) {
			if (seqRef.current !== reqId || signal?.aborted) return;
			setError(err instanceof Error ? err.message : '加载学总多周期结构失败');
		} finally {
			if (seqRef.current === reqId && !signal?.aborted) {
				setLoading(false);
			}
		}
	}, [config]);

	useEffect(() => {
		const abort = new AbortController();
		void loadData(symbol, chartPeriod, refreshKey > 0, abort.signal);
		return () => abort.abort();
	}, [symbol, chartPeriod, refreshKey, loadData]);

	const handleSelectSymbol = (nextSymbol: string) => {
		if (nextSymbol === symbol) return;
		setSymbol(nextSymbol);
		setChartPeriod('');
		setPlaybook(null);
		setAiError('');
	};

	const handleGenerateAI = async () => {
		if (!config || aiLoading) return;
		setAiLoading(true);
		setAiError('');
		try {
			const result = await generateXueZongPlaybook(config, symbol, chartPeriod || analysis?.chart?.cycle_id, false);
			setPlaybook(result);
		} catch (err) {
			setAiError(err instanceof Error ? err.message : 'AI 九步推演生成失败');
		} finally {
			setAiLoading(false);
		}
	};

	const indexList = analysis?.supported_indexes?.length ? analysis.supported_indexes : FALLBACK_INDEXES;

	const allCycles = useMemo(() => {
		if (!analysis) return [];
		return [...analysis.group1, ...analysis.group2];
	}, [analysis]);

	const activeCycle = useMemo(() => {
		const id = analysis?.chart?.cycle_id || chartPeriod;
		return allCycles.find((item) => item.id === id);
	}, [allCycles, analysis?.chart?.cycle_id, chartPeriod]);

	const quickCycles = useMemo(() => {
		const wanted = ['3m', '15m', '60m', 'day', 'week', '5m', '30m', '120m', '2d'];
		return wanted
			.map((id) => allCycles.find((item) => item.id === id))
			.filter((item): item is CycleSnapshot => Boolean(item && item.available));
	}, [allCycles]);

	return (
		<div className="xz-view" style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
			{/* Index switcher & action bar */}
			<section className="xz-toolbar" aria-label="指数选择与操作">
				<div className="xz-index-pills" role="group" aria-label="A股核心指数">
					{indexList.map((item) => (
						<button
							type="button"
							key={item.symbol}
							className={`xz-index-pill ${symbol === item.symbol ? 'active' : ''}`}
							onClick={() => handleSelectSymbol(item.symbol)}
							title={`${item.name}（${item.symbol}）· ${item.role}`}
						>
							<span>{item.name}</span>
							<small>{item.symbol.slice(0, 6)}</small>
						</button>
					))}
				</div>

				<div className="xz-toolbar-actions">
					{analysis && (
						<div className="xz-quote-pill">
							<strong>{analysis.latest_price > 0 ? analysis.latest_price.toFixed(2) : '--'}</strong>
							<span className={toneOf(analysis.daily_change_pct)}>{formatPct(analysis.daily_change_pct)}</span>
							<span className="xz-phase-tag">{analysis.session_phase}</span>
						</div>
					)}
					<button
						type="button"
						className="xz-btn"
						onClick={() => void loadData(symbol, chartPeriod, true)}
						disabled={loading}
					>
						{loading ? <LoaderCircle size={14} className="spin" /> : <RefreshCw size={14} />}
						刷新结构
					</button>
					<button
						type="button"
						className="xz-btn primary"
						onClick={() => void handleGenerateAI()}
						disabled={aiLoading || loading || !analysis}
						title="基于当前14周期结构与全市场宽度按需生成强/中/弱三情景推演"
					>
						{aiLoading ? <LoaderCircle size={14} className="spin" /> : <Sparkles size={14} />}
						{playbook ? '重新生成 AI 九步推演' : 'AI 九步推演'}
					</button>
				</div>
			</section>

			{error && (
				<div className="xz-error-box" role="alert">
					<AlertTriangle size={20} />
					<strong>{error}</strong>
					<button type="button" className="xz-btn" onClick={() => void loadData(symbol, chartPeriod, true)}>重试加载</button>
				</div>
			)}

			{!analysis && loading && !error && (
				<div className="xz-loading-box">
					<LoaderCircle size={22} className="spin" />
					<strong>正在并行拉取 {symbol} 14 周期多级别行情并计算六态结构…</strong>
					<span>首次拉取含 1F/3F/5F/15F/30F/60F/120F/日/双日/周/双周/月/双月/季</span>
				</div>
			)}

			{analysis && (
				<>
					{/* Hero Discipline & Breadth Strip */}
					<div className="xz-hero-grid">
						<section className="xz-card" aria-label="方向铁律与主导周期">
							<div className="xz-card-header">
								<h3 className="xz-card-title">
									<Compass size={16} aria-hidden="true" />
									方向铁律与主导周期
								</h3>
								<span className={`xz-bias-badge ${analysis.discipline.bias}`}>
									{analysis.discipline.bias.startsWith('bullish') ? <ShieldCheck size={13} /> : <ShieldAlert size={13} />}
									{analysis.discipline.bias_label}
								</span>
							</div>
							<div className={`xz-guardrail-box ${analysis.discipline.bias}`}>
								{analysis.discipline.hard_guardrail}
							</div>
							<div className="xz-meta-kv">
								<div className="xz-kv-item">
									<span>主导周期组（禁止混排）</span>
									<strong>{analysis.discipline.dominant_group === 'group1' ? '第一组（3F→季）' : '第二组（1F→双月）'}</strong>
								</div>
								<div className="xz-kv-item">
									<span>建议操作级别 (N)</span>
									<strong>{analysis.discipline.recommended_op_label}</strong>
								</div>
								<div className="xz-kv-item">
									<span>仓位与执行姿态</span>
									<strong>{analysis.discipline.position_posture}</strong>
								</div>
							</div>
							<p className="xz-subtle-note">{analysis.discipline.dominant_reason}</p>
						</section>

						<section className="xz-card" aria-label="市场宽度与情绪过滤层">
							<div className="xz-card-header">
								<h3 className="xz-card-title">
									<Activity size={16} aria-hidden="true" />
									老韭菜市场宽度 / 情绪过滤层
								</h3>
								{analysis.breadth.emotion_phase && (
									<span className="xz-phase-tag">情绪：{analysis.breadth.emotion_phase}</span>
								)}
							</div>

							<div className="xz-meta-kv">
								<div className="xz-kv-item">
									<span>红盘占比 / 中位数</span>
									<strong className={toneOf(analysis.breadth.median_change_pct)}>
										{analysis.breadth.available && analysis.breadth.sample_count
											? `${analysis.breadth.up_percent?.toFixed(1)}% · ${formatPct(analysis.breadth.median_change_pct)}`
											: '暂缺'}
									</strong>
								</div>
								<div className="xz-kv-item">
									<span>涨 / 跌家数（温度）</span>
									<strong>
										{analysis.breadth.sample_count
											? `${analysis.breadth.up_count} / ${analysis.breadth.down_count}（${analysis.breadth.temperature?.toFixed(0)}°）`
											: '--'}
									</strong>
								</div>
								<div className="xz-kv-item">
									<span>两市成交额</span>
									<strong>
										{analysis.breadth.total_amount_billion
											? `${analysis.breadth.total_amount_billion.toFixed(0)} 亿`
											: '--'}
									</strong>
								</div>
								<div className="xz-kv-item">
									<span>涨停 / 跌停 / 高度</span>
									<strong>
										{analysis.breadth.emotion_phase
											? `${analysis.breadth.limit_up_count ?? 0} / ${analysis.breadth.limit_down_count ?? 0} · ${analysis.breadth.max_board_height ?? 0}板`
											: '--'}
									</strong>
								</div>
							</div>

							{analysis.breadth.divergence_alert && (
								<div className="xz-alert-strip" role="status">
									<AlertTriangle size={14} style={{ flexShrink: 0, marginTop: 2 }} />
									<span>{analysis.breadth.divergence_alert}</span>
								</div>
							)}
							<p className="xz-subtle-note">
								<strong>过滤结论：</strong>{analysis.breadth.filter_conclusion}
							</p>
							<p className="xz-subtle-note">{analysis.breadth.data_gap_note}</p>
						</section>
					</div>

					{/* Interactive Chart + Confluence / Transmissions Side Rail */}
					<div className="xz-main-grid">
						<XueZongStructureChart
							series={analysis.chart}
							activeCycle={activeCycle}
							quickCycles={quickCycles}
							onSelectCycle={(id) => setChartPeriod(id)}
							loading={loading}
						/>

						<div className="xz-side-stack">
							<section className="xz-card" aria-label="多周期联合支撑与压力带">
								<div className="xz-card-header">
									<h3 className="xz-card-title">
										<Layers size={15} aria-hidden="true" />
										联合支撑 / 压力带 (±0.5%共振)
									</h3>
								</div>
								{analysis.confluences?.length ? (
									<div className="xz-zone-list">
										{analysis.confluences.slice(0, 5).map((zone, idx) => (
											<div key={`${zone.kind}-${zone.center}-${idx}`} className={`xz-zone-item ${zone.kind}`}>
												<div className="xz-zone-top">
													<strong>{zone.label} {zone.low.toFixed(1)}–{zone.high.toFixed(1)}</strong>
													<span style={{ fontSize: 11.5, color: 'var(--theme-muted)' }}>
														{formatPct(zone.distance_pct)} · {zone.strength}重
													</span>
												</div>
												<div className="xz-zone-chips">
													{zone.contributors.map((c, ci) => (
														<span key={`${c.cycle_id}-${c.line}-${ci}`}>{c.cycle_label} {c.line}</span>
													))}
												</div>
											</div>
										))}
									</div>
								) : (
									<p className="xz-subtle-note">当前价格 ±15% 内暂无 2 个以上周期叠加的均线共振带。</p>
								)}

								{analysis.fibonacci && (
									<div>
										<p className="xz-subtle-note" style={{ marginBottom: 6 }}>
											<strong>{analysis.fibonacci.cycle_label}近波段黄金分割</strong>
											（{analysis.fibonacci.swing_low.toFixed(1)} ↔ {analysis.fibonacci.swing_high.toFixed(1)}）
										</p>
										<div className="xz-fib-row">
											{analysis.fibonacci.levels.map((lv) => (
												<div className="xz-fib-cell" key={lv.ratio}>
													<span>{lv.ratio}</span>
													<strong>{lv.price.toFixed(1)}</strong>
													<small style={{ fontSize: 10.5, color: 'var(--theme-muted)' }}>{formatPct(lv.distance_pct)}</small>
												</div>
											))}
										</div>
									</div>
								)}
							</section>

							<section className="xz-card" aria-label="传导与跳级信号">
								<div className="xz-card-header">
									<h3 className="xz-card-title">传导 / 跳级 / 保护链</h3>
								</div>
								{analysis.transmissions?.length ? (
									<div className="xz-trans-list">
										{analysis.transmissions.slice(0, 5).map((item, idx) => (
											<div key={`${item.kind}-${idx}`} className={`xz-trans-item ${item.severity}`}>
												<strong>[{item.group}] {item.title}</strong>
												<span>{item.detail}</span>
											</div>
										))}
									</div>
								) : (
									<p className="xz-subtle-note">当前无新增跳级破位或极态保护切换信号。</p>
								)}
							</section>
						</div>
					</div>

					{/* 14-Cycle Dual-Group Panorama Matrix */}
					<div className="xz-matrix-grid">
						<CycleGroupTable
							title="第一组周期链（3F → 15F → 60F → 日 → 周 → 月 → 季）"
							dominant={analysis.discipline.dominant_group === 'group1'}
							cycles={analysis.group1}
							selectedCycleId={analysis.chart?.cycle_id || chartPeriod}
							onSelect={(id) => setChartPeriod(id)}
						/>
						<CycleGroupTable
							title="第二组周期链（1F → 5F → 30F → 120F → 双日 → 双周 → 双月）"
							dominant={analysis.discipline.dominant_group === 'group2'}
							cycles={analysis.group2}
							selectedCycleId={analysis.chart?.cycle_id || chartPeriod}
							onSelect={(id) => setChartPeriod(id)}
						/>
					</div>

					{/* Zero-Token Conditional Rules + Watch Triggers */}
					<div className="xz-rules-grid">
						<section className="xz-card" aria-label="确定性条件推演规则">
							<div className="xz-card-header">
								<h3 className="xz-card-title">条件化结构推演（0 Token 规则引擎实时生成）</h3>
							</div>
							<ul className="xz-list">
								{analysis.discipline.if_then_rules.map((rule, idx) => (
									<li key={idx}>{rule}</li>
								))}
							</ul>
						</section>
						<section className="xz-card" aria-label="关键触发器与风险边界">
							<div className="xz-card-header">
								<h3 className="xz-card-title">盯盘触发器与风险提醒</h3>
							</div>
							<ul className="xz-list">
								{analysis.discipline.watch_triggers.map((item, idx) => (
									<li key={`w-${idx}`}>{item}</li>
								))}
								{analysis.discipline.risk_warnings.map((item, idx) => (
									<li key={`r-${idx}`} style={{ color: 'var(--theme-amber)' }}>{item}</li>
								))}
							</ul>
						</section>
					</div>

					{/* Optional AI 9-Step Playbook */}
					<section className="xz-card" aria-label="AI 九步结构推演">
						<div className="xz-card-header">
							<h3 className="xz-card-title">
								<Sparkles size={15} aria-hidden="true" />
								AI 九步结构推演（强 / 中 / 弱三情景剧本）
							</h3>
							<div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
								{playbook?.model && <span className="xz-phase-tag">{playbook.model}</span>}
								<button
									type="button"
									className="xz-btn primary"
									onClick={() => void handleGenerateAI()}
									disabled={aiLoading}
								>
									{aiLoading ? <LoaderCircle size={14} className="spin" /> : <Sparkles size={14} />}
									{playbook ? '刷新 AI 推演' : '按需生成 AI 推演'}
								</button>
							</div>
						</div>

						{aiError && (
							<div className="xz-alert-strip" role="alert">
								<AlertTriangle size={14} style={{ flexShrink: 0, marginTop: 2 }} />
								<span>{aiError}</span>
							</div>
						)}

						{!playbook && !aiLoading && (
							<p className="xz-subtle-note">
								上方全部 14 周期六态、均线破位、首触保护、背离联动与联合支撑/压力带均由本地规则引擎实时计算（0 Token）。
								如需把全部多周期冲突与全市场宽度汇总成「强 / 中 / 弱」三情景可执行剧本，可点击右侧按钮按需触发 AI 九步推演。
							</p>
						)}

						{aiLoading && (
							<div className="xz-loading-box" style={{ padding: 18 }}>
								<LoaderCircle size={18} className="spin" />
								<span>正在基于当前 14 周期结构快照与宽度数据生成九步情景推演…</span>
							</div>
						)}

						{playbook && !aiLoading && (
							<>
								<div className="xz-guardrail-box">
									{playbook.headline}
								</div>
								<div className="xz-meta-kv">
									<div className="xz-kv-item">
										<span>多周期定位</span>
										<strong style={{ fontWeight: 500, fontSize: 12.5 }}>{playbook.cycle_positioning}</strong>
									</div>
									<div className="xz-kv-item">
										<span>核心结构矛盾</span>
										<strong style={{ fontWeight: 500, fontSize: 12.5 }}>{playbook.core_conflict}</strong>
									</div>
									<div className="xz-kv-item">
										<span>宽度与情绪校验</span>
										<strong style={{ fontWeight: 500, fontSize: 12.5 }}>{playbook.breadth_synthesis}</strong>
									</div>
								</div>

								<div className="xz-playbook-scenarios">
									{playbook.scenarios.map((sc, idx) => (
										<article className="xz-scenario-card" key={`${sc.name}-${idx}`}>
											<h4>
												<span>{sc.name}</span>
												<span className="xz-phase-tag">{sc.posture}</span>
											</h4>
											<div className="xz-scenario-row">
												<span>触发条件（如果）</span>
												<div>{sc.trigger}</div>
											</div>
											<div className="xz-scenario-row">
												<span>结构推演（则）</span>
												<div>{sc.expectation}</div>
											</div>
											<div className="xz-scenario-row">
												<span>确认信号</span>
												<div>{sc.confirmation}</div>
											</div>
											<div className="xz-scenario-row">
												<span>失效锚点</span>
												<div style={{ color: 'var(--theme-amber)', fontWeight: 600 }}>{sc.invalidation}</div>
											</div>
											{sc.key_levels && sc.key_levels.length > 0 && (
												<div className="xz-zone-chips">
													{sc.key_levels.map((lv, li) => <span key={li}>{lv}</span>)}
												</div>
											)}
										</article>
									))}
								</div>

								{playbook.execution_rules?.length > 0 && (
									<div>
										<p className="xz-subtle-note" style={{ fontWeight: 700, marginBottom: 4 }}>九步推演执行纪律：</p>
										<ul className="xz-list">
											{playbook.execution_rules.map((r, idx) => <li key={idx}>{r}</li>)}
										</ul>
									</div>
								)}

								{playbook.data_gaps?.length > 0 && (
									<p className="xz-subtle-note">
										<strong>数据边界声明：</strong>{playbook.data_gaps.join('；')}
									</p>
								)}
							</>
						)}
					</section>

					{analysis.warnings && analysis.warnings.length > 0 && (
						<div className="xz-alert-strip" role="status">
							<AlertTriangle size={14} style={{ flexShrink: 0, marginTop: 2 }} />
							<span>部分周期数据提示：{analysis.warnings.join('；')}</span>
						</div>
					)}

					<div className="xz-disclaimer">{analysis.disclaimer}</div>
				</>
			)}
		</div>
	);
}

function CycleGroupTable({
	title,
	dominant,
	cycles,
	selectedCycleId,
	onSelect,
}: {
	title: string;
	dominant: boolean;
	cycles: CycleSnapshot[];
	selectedCycleId: string;
	onSelect: (cycleId: string) => void;
}) {
	return (
		<section className="xz-card" aria-label={title}>
			<div className="xz-card-header">
				<h3 className="xz-card-title">{title}</h3>
				<div style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
					{dominant && <span className="xz-group-tag">当前主导组</span>}
					<span className="xz-subtle-note">点击任意行切换上方结构图</span>
				</div>
			</div>
			<div className="xz-table-wrap">
				<table className="xz-cycle-table">
					<thead>
						<tr>
							<th>周期</th>
							<th>已收盘六态 / 盘中态</th>
							<th>MA20 中轨（4根/回踩）</th>
							<th>MA55 防线（首触/首压）</th>
							<th>趋势段 & 背离保护</th>
							<th>纪律提示</th>
						</tr>
					</thead>
					<tbody>
						{cycles.map((c) => (
							<tr
								key={c.id}
								className={selectedCycleId === c.id ? 'selected' : ''}
								onClick={() => c.available && onSelect(c.id)}
							>
								<td>
									<div className="xz-cycle-name">
										<strong>{c.label}</strong>
										<small>{c.synthetic ? '合成' : '原生'} · {c.bar_count}根</small>
									</div>
								</td>
								<td>
									{!c.available ? (
										<span className="xz-cell-sub">{c.warning || '样本不足'}</span>
									) : (
										<>
											<span className={`xz-state-pill ${stateClass(c.confirmed.state)}`}>
												{c.confirmed.label}
											</span>
											<span className="xz-cell-sub">
												连{c.confirmed.streak}根 · DIF {c.confirmed.dif.toFixed(2)} / DEA {c.confirmed.dea.toFixed(2)}
											</span>
											{c.intraday_forming && (
												<span className={`xz-cell-sub ${c.live.state !== c.confirmed.state ? 'warn' : ''}`}>
													盘中：{c.live.label}{c.live.state !== c.confirmed.state ? '（拟变未确认）' : ''}
												</span>
											)}
										</>
									)}
								</td>
								<td>
									{c.available && c.ma20.available ? (
										<>
											<strong>{c.ma20.value.toFixed(2)}</strong>
											<span className={`xz-cell-sub ${c.ma20.distance_pct >= 0 ? 'up' : 'down'}`}>
												{formatPct(c.ma20.distance_pct)}
												{c.ma20.pullback_count > 0 ? ` · 第${c.ma20.pullback_count}次回踩` : ''}
												{c.ma20.pullback_reset_higher ? ' (上级托底重置)' : ''}
											</span>
											{c.ma20.break_note && <span className="xz-cell-sub">{c.ma20.break_note}</span>}
										</>
									) : (
										<span className="xz-cell-sub">--</span>
									)}
								</td>
								<td>
									{c.available && c.ma55.available ? (
										<>
											<strong>{c.ma55.value.toFixed(2)}</strong>
											<span className={`xz-cell-sub ${c.ma55.distance_pct >= 0 ? 'up' : 'down'}`}>
												{formatPct(c.ma55.distance_pct)}
											</span>
											{c.first_touch.status !== 'none' && (
												<span className="xz-cell-sub warn">{c.first_touch.label}</span>
											)}
											{c.ma55.break_note && <span className="xz-cell-sub">{c.ma55.break_note}</span>}
										</>
									) : (
										<span className="xz-cell-sub">--</span>
									)}
								</td>
								<td>
									{c.available ? (
										<>
											<span className="xz-mini-tag">{c.trend_label}</span>
											{c.reject_cross !== 'none' && (
												<span className="xz-mini-tag active-div">{c.reject_cross === 'reject_death' ? '拒绝死叉' : '拒绝金叉'}</span>
											)}
											{c.divergence.kind !== 'none' && (
												<span
													className={`xz-mini-tag ${c.divergence.protection_status === 'protected' ? 'protected' : 'active-div'}`}
													title={c.divergence.protection_reason}
												>
													{c.divergence.label}·{c.divergence.protection_label}
												</span>
											)}
											{c.n1_maintain_ref && <span className="xz-cell-sub">{c.n1_maintain_ref}</span>}
										</>
									) : (
										<span className="xz-cell-sub">--</span>
									)}
								</td>
								<td>
									<span className="xz-cell-sub" style={{ color: 'var(--theme-text)' }}>
										{c.available ? c.action_hint : '--'}
									</span>
								</td>
							</tr>
						))}
					</tbody>
				</table>
			</div>
		</section>
	);
}
