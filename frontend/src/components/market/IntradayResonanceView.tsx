import {
	Activity,
	AlertTriangle,
	ArrowLeftRight,
	Bot,
	Flame,
	Layers,
	LoaderCircle,
	Pause,
	Play,
	Radar,
	Search,
	Sparkles,
	Zap,
} from 'lucide-react';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import type { BackendConfig } from '../../lib/backend';
import {
	RESONANCE_BENCHMARK_PRESETS,
	RESONANCE_DEFAULT_TARGETS,
	buildResonancePrompt,
	fetchResonanceCompare,
	fetchResonanceScan,
	fetchResonanceStatus,
	formatCompactAmount,
	formatSignedPct,
	formatVR,
	instrumentTypeLabel,
	resonanceScoreGrade,
	type ResonanceCandidate,
	type ResonanceCompareResult,
	type ResonanceMatrixStatus,
	type ResonanceRoleKey,
	type ResonanceScanResult,
	type ResonanceScope,
} from '../../lib/intraday-resonance';
import { directStockCode } from '../../lib/stock-analysis';
import { useStockSuggestions } from '../../lib/use-stock-suggestions';
import { IntradayResonanceChart } from './IntradayResonanceChart';
import './intraday-resonance.css';

type Props = {
	config: BackendConfig | null;
	refreshKey: number;
	onAskAI: (prompt: string) => void;
};

type PickedSecurity = {
	symbol: string;
	name: string;
};

type RoleFilter = 'all' | 'index' | 'lead' | 'sync' | 'lag' | 'seesaw';

const STORAGE_KEY = 'easy-stock:intraday-resonance:selection';

function readInitialSelection(): { target: PickedSecurity; benchmark: PickedSecurity } {
	const fallback = {
		target: RESONANCE_DEFAULT_TARGETS[0],
		benchmark: RESONANCE_BENCHMARK_PRESETS[0],
	};
	if (typeof window === 'undefined') return fallback;
	try {
		const raw = window.localStorage.getItem(STORAGE_KEY);
		if (!raw) return fallback;
		const parsed = JSON.parse(raw) as Partial<{ target: PickedSecurity; benchmark: PickedSecurity }>;
		if (parsed.target?.symbol && parsed.benchmark?.symbol && parsed.target.symbol !== parsed.benchmark.symbol) {
			return { target: parsed.target, benchmark: parsed.benchmark };
		}
	} catch {
		// ignore malformed storage
	}
	return fallback;
}

export function IntradayResonanceView({ config, refreshKey, onAskAI }: Props) {
	const initial = useMemo(() => readInitialSelection(), []);
	const [target, setTarget] = useState<PickedSecurity>(initial.target);
	const [benchmark, setBenchmark] = useState<PickedSecurity>(initial.benchmark);
	const [scope, setScope] = useState<ResonanceScope>('market');
	const [orthogonal, setOrthogonal] = useState(true);
	const [roleFilter, setRoleFilter] = useState<RoleFilter>('all');
	const [showVWAP, setShowVWAP] = useState(true);
	const [autoRefresh, setAutoRefresh] = useState(false);

	const [matrixStatus, setMatrixStatus] = useState<ResonanceMatrixStatus | null>(null);
	const [compareResult, setCompareResult] = useState<ResonanceCompareResult | null>(null);
	const [compareLoading, setCompareLoading] = useState(false);
	const [compareError, setCompareError] = useState('');

	const [scanResult, setScanResult] = useState<ResonanceScanResult | null>(null);
	const [scanLoading, setScanLoading] = useState(false);
	const [scanRefining, setScanRefining] = useState(false);
	const [scanError, setScanError] = useState('');

	const compareReqID = useRef(0);
	const scanReqID = useRef(0);

	useEffect(() => {
		if (typeof window === 'undefined') return;
		try {
			window.localStorage.setItem(STORAGE_KEY, JSON.stringify({ target, benchmark }));
		} catch {
			// ignore quota errors
		}
	}, [target, benchmark]);

	const loadStatus = useCallback(async () => {
		if (!config) return null;
		try {
			const status = await fetchResonanceStatus(config);
			setMatrixStatus(status);
			return status;
		} catch {
			return null;
		}
	}, [config]);

	const loadCompare = useCallback(
		async (nextTarget: string, nextBenchmark: string) => {
			if (!config) {
				setCompareError('后端尚未连接');
				return;
			}
			const id = ++compareReqID.current;
			setCompareLoading(true);
			setCompareError('');
			try {
				const payload = await fetchResonanceCompare(config, nextTarget, nextBenchmark);
				if (id !== compareReqID.current) return;
				setCompareResult(payload.data);
				if (payload.data.target.name) {
					setTarget((cur) => (cur.symbol === payload.data.target.symbol ? { symbol: cur.symbol, name: payload.data.target.name } : cur));
				}
				if (payload.data.benchmark.name) {
					setBenchmark((cur) => (cur.symbol === payload.data.benchmark.symbol ? { symbol: cur.symbol, name: payload.data.benchmark.name } : cur));
				}
			} catch (err) {
				if (id !== compareReqID.current) return;
				setCompareError(err instanceof Error ? err.message : '盘中跟随度计算失败');
			} finally {
				if (id === compareReqID.current) setCompareLoading(false);
			}
		},
		[config],
	);

	const loadScan = useCallback(
		async (symbol: string, scanScope: ResonanceScope, orth: boolean) => {
			if (!config) {
				setScanError('后端尚未连接');
				return;
			}
			const id = ++scanReqID.current;
			setScanLoading(true);
			setScanRefining(false);
			setScanError('');

			const status = await loadStatus();
			if (id !== scanReqID.current) return;

			// Two-stage UX: if full-market matrix is warmed up, fetch <50ms fast preview first,
			// then upgrade in place with full 4D refined scores.
			if (status?.ready_for_scan) {
				try {
					const fastPayload = await fetchResonanceScan(config, {
						symbol,
						scope: scanScope,
						limit: 12,
						orthogonal: orth,
						fast: true,
					});
					if (id !== scanReqID.current) return;
					setScanResult(fastPayload.data);
					setScanLoading(false);
					setScanRefining(true);
				} catch {
					// fall through to full refined scan
				}
			}

			try {
				const refinedPayload = await fetchResonanceScan(config, {
					symbol,
					scope: scanScope,
					limit: 12,
					orthogonal: orth,
					fast: false,
				});
				if (id !== scanReqID.current) return;
				setScanResult(refinedPayload.data);
				void loadStatus();
			} catch (err) {
				if (id !== scanReqID.current) return;
				setScanError(err instanceof Error ? err.message : '自动共振扫描失败');
			} finally {
				if (id === scanReqID.current) {
					setScanLoading(false);
					setScanRefining(false);
				}
			}
		},
		[config, loadStatus],
	);

	// Reload 1v1 comparison whenever target, benchmark, or workspace refreshKey changes.
	useEffect(() => {
		if (!config) return;
		void loadCompare(target.symbol, benchmark.symbol);
	}, [config, target.symbol, benchmark.symbol, refreshKey, loadCompare]);

	// Reload auto-resonance ranking whenever target, scope, orthogonal toggle, or refreshKey changes.
	useEffect(() => {
		if (!config) return;
		void loadScan(target.symbol, scope, orthogonal);
	}, [config, target.symbol, scope, orthogonal, refreshKey, loadScan]);

	// Optional 60s intraday auto-refresh.
	useEffect(() => {
		if (!autoRefresh || !config) return;
		const timer = window.setInterval(() => {
			if (document.visibilityState === 'hidden') return;
			void loadCompare(target.symbol, benchmark.symbol);
			void loadScan(target.symbol, scope, orthogonal);
		}, 60_000);
		return () => window.clearInterval(timer);
	}, [autoRefresh, config, target.symbol, benchmark.symbol, scope, orthogonal, loadCompare, loadScan]);

	const swapPair = () => {
		const prevTarget = target;
		const prevBenchmark = benchmark;
		setTarget(prevBenchmark);
		setBenchmark(prevTarget);
	};

	const visibleCandidates = useMemo(() => {
		if (!scanResult) return [];
		if (roleFilter === 'seesaw') return scanResult.seesaw_items;
		if (roleFilter === 'index') return scanResult.items.filter((item) => item.instrument_type === 'index');
		if (roleFilter === 'all') return scanResult.items;
		return scanResult.items.filter((item) => item.role_key === roleFilter);
	}, [scanResult, roleFilter]);

	const roleCounts = useMemo(() => {
		const items = scanResult?.items || [];
		return {
			all: items.length,
			index: items.filter((item) => item.instrument_type === 'index').length,
			lead: items.filter((item) => item.role_key === 'lead').length,
			sync: items.filter((item) => item.role_key === 'sync').length,
			lag: items.filter((item) => item.role_key === 'lag').length,
			seesaw: scanResult?.seesaw_items?.length || 0,
		};
	}, [scanResult]);

	const handleAskAI = () => {
		const asOf = compareResult?.as_of || scanResult?.as_of || new Date().toLocaleTimeString('zh-CN', { hour: '2-digit', minute: '2-digit' });
		onAskAI(buildResonancePrompt(compareResult, scanResult, asOf));
	};

	const scoreGrade = compareResult ? resonanceScoreGrade(compareResult.session_score, compareResult.signed_corr) : null;

	return (
		<div className="resonance-workspace">
			{/* Top control strip */}
			<section className="resonance-control-bar" aria-label="盘中共振参数控制">
				<div className="resonance-control-row">
					<SecurityPicker
						config={config}
						label="目标个股"
						placeholder="输入代码/名称/拼音，如 600519"
						value={target}
						presets={RESONANCE_DEFAULT_TARGETS}
						onSelect={(picked) => {
							if (picked.symbol === benchmark.symbol) {
								setBenchmark(target);
							}
							setTarget(picked);
						}}
					/>

					<button type="button" className="resonance-swap-btn" onClick={swapPair} title="互换目标与对比基准">
						<ArrowLeftRight size={14} />
						互换
					</button>

					<SecurityPicker
						config={config}
						label="对比基准"
						placeholder="个股 / 指数 / ETF，如 000300 / 半导体ETF"
						value={benchmark}
						presets={RESONANCE_BENCHMARK_PRESETS}
						onSelect={(picked) => {
							if (picked.symbol === target.symbol) return;
							setBenchmark(picked);
						}}
					/>

					<div className="resonance-control-right">
						<button
							type="button"
							className={`resonance-action-btn ${autoRefresh ? 'primary' : ''}`}
							aria-pressed={autoRefresh}
							onClick={() => setAutoRefresh((v) => !v)}
							title="盘中每 60 秒自动更新分时跟随与共振榜"
						>
							{autoRefresh ? <Pause size={13} /> : <Play size={13} />}
							{autoRefresh ? '自动刷新中(60s)' : '开启盘中自动刷新'}
						</button>
						<button
							type="button"
							className="resonance-action-btn primary"
							onClick={handleAskAI}
							disabled={!compareResult && !scanResult}
						>
							<Bot size={14} />
							交给 AI 解读
						</button>
					</div>
				</div>

				<div className="resonance-preset-strip">
					<span>快捷基准：</span>
					{RESONANCE_BENCHMARK_PRESETS.map((preset) => (
						<button
							key={preset.symbol}
							type="button"
							className={`resonance-pill ${benchmark.symbol === preset.symbol ? 'active' : ''}`}
							onClick={() => {
								if (preset.symbol !== target.symbol) {
									setBenchmark({ symbol: preset.symbol, name: preset.name });
								}
							}}
						>
							{preset.name}
						</button>
					))}

					<span
						className={`resonance-matrix-badge ${matrixStatus?.ready_for_scan ? 'ready' : ''}`}
						title="后台复用监控全市场快照按分钟沉淀内存矩阵，达到 10 分钟后自动切换为全市场毫秒级粗筛"
					>
						<Radar size={13} />
						{matrixStatus?.ready_for_scan
							? `全市场矩阵已采样 ${matrixStatus.minute_count} 分钟 · ${matrixStatus.stock_count} 股`
							: `内存采样 ${matrixStatus?.minute_count ?? 0}/10 分钟 · 冷启动多路召回`}
					</span>
				</div>
			</section>

			{/* Main two-column split */}
			<div className="resonance-grid">
				{/* Left: Automated Resonance Ranking */}
				<section className="resonance-panel" aria-label="自动共振选股榜">
					<header className="resonance-panel-head">
						<div>
							<h3>自动共振榜</h3>
							<small>
								围绕 {target.name}（{target.symbol}）自动发现当日最共振个股与主要指数
							</small>
						</div>
						<div className="resonance-segmented" role="group" aria-label="共振扫描范围">
							<button
								type="button"
								className={scope === 'market' ? 'active' : ''}
								onClick={() => setScope('market')}
							>
								全市场
							</button>
							<button
								type="button"
								className={scope === 'sector' ? 'active' : ''}
								onClick={() => setScope('sector')}
							>
								同行业/题材
							</button>
						</div>
					</header>

					<div className="resonance-role-filters">
						{(
							[
								['all', `全部 ${roleCounts.all}`],
								['index', `指数 ${roleCounts.index}`],
								['lead', `先手 ${roleCounts.lead}`],
								['sync', `同步 ${roleCounts.sync}`],
								['lag', `跟风 ${roleCounts.lag}`],
								['seesaw', `跷跷板 ${roleCounts.seesaw}`],
							] as [RoleFilter, string][]
						).map(([key, label]) => (
							<button
								key={key}
								type="button"
								className={`resonance-pill ${roleFilter === key ? 'active' : ''}`}
								onClick={() => setRoleFilter(key)}
							>
								{label}
							</button>
						))}

						<button
							type="button"
							className={`resonance-pill ${orthogonal ? 'active' : ''}`}
							style={{ marginLeft: 'auto' }}
							onClick={() => setOrthogonal((v) => !v)}
							title="剔除大盘共性波动，避免普涨普跌日全榜都是大盘权重股"
						>
							<Layers size={11} />
							去大盘
						</button>
					</div>

					{(scanResult || scanRefining) && (
						<div className="resonance-scan-meta">
							{scanRefining ? (
								<span>
									<LoaderCircle size={12} className="spin" style={{ verticalAlign: '-2px', marginRight: 5 }} />
									已秒出全市场初筛预览，正在精算 5 日同位量比与四维得分…
								</span>
							) : scanResult ? (
								<span>
									{scanResult.scan_mode === 'intraday_matrix' ? '矩阵粗筛→4D精排' : '冷启动多路召回→4D精排'} · 扫描{' '}
									{scanResult.universe_count} 股 · 精排 {scanResult.refined_count} 股 · 粗筛 {scanResult.compute_ms}ms / 总计{' '}
									{(scanResult.total_ms / 1000).toFixed(1)}s
								</span>
							) : null}
						</div>
					)}

					<div className="resonance-rank-list">
						{scanLoading && !scanResult && (
							<div className="resonance-state-box">
								<LoaderCircle size={22} className="spin" />
								<strong>正在检索与 {target.name} 最共振的个股…</strong>
								<span>Stage 1 过滤全市场活跃股并按四维分时模型精算排序</span>
							</div>
						)}
						{!scanLoading && scanError && !scanResult && (
							<div className="resonance-state-box">
								<AlertTriangle size={22} />
								<strong>自动共振检索暂不可用</strong>
								<span>{scanError}</span>
							</div>
						)}
						{scanResult && !visibleCandidates.length && (
							<div className="resonance-state-box">
								<Sparkles size={20} />
								<strong>当前角色筛选下暂无命中标的</strong>
								<span>可切回「全部」查看完整共振榜，或切换到「全市场」扩大检索范围</span>
							</div>
						)}
						{visibleCandidates.map((item, idx) => (
							<ResonanceRow
								key={item.symbol}
								rank={idx + 1}
								item={item}
								active={benchmark.symbol === item.symbol}
								onSelect={() => setBenchmark({ symbol: item.symbol, name: item.name })}
							/>
						))}
					</div>
				</section>

				{/* Right: 1v1 Intraday 4D Followership Analysis */}
				<section className="resonance-panel" aria-label="1v1 盘中四维跟随度精算">
					<header className="resonance-panel-head">
						<div>
							<h3>
								{compareResult
									? `${compareResult.target.name} vs ${compareResult.benchmark.name}`
									: `${target.name} vs ${benchmark.name}`}
							</h3>
							<small>
								{compareResult
									? `${compareResult.trade_date} 截至 ${compareResult.as_of} · 有效盘中 ${compareResult.effective_minutes} 分钟 · 对比类型：${instrumentTypeLabel(compareResult.benchmark.instrument_type)}`
									: '当日分时价格节奏、脉冲响应、分钟级领滞与同位量比四维精算'}
							</small>
						</div>
						{compareResult && (
							<div className="resonance-rank-badges">
								{compareResult.tags.map((tag) => (
									<span key={tag} className={`resonance-tag ${tagTone(tag)}`}>
										{tag}
									</span>
								))}
							</div>
						)}
					</header>

					{compareLoading && !compareResult && (
						<div className="resonance-state-box">
							<LoaderCircle size={24} className="spin" />
							<strong>正在拉取 5 日同位分时基线并计算四维跟随度…</strong>
						</div>
					)}

					{!compareLoading && compareError && !compareResult && (
						<div className="resonance-state-box">
							<AlertTriangle size={24} />
							<strong>盘中对比加载失败</strong>
							<span>{compareError}</span>
						</div>
					)}

					{compareResult && scoreGrade && (
						<div className="resonance-detail-body">
							{compareError && (
								<div className="resonance-notice" role="status">
									<AlertTriangle size={14} />
									<span>最新刷新失败，当前展示上次成功结果：{compareError}</span>
								</div>
							)}
							{compareResult.confidence_note && (
								<div className="resonance-notice info">
									<Activity size={14} />
									<span>{compareResult.confidence_note}</span>
								</div>
							)}
							{compareResult.limit_status.note && (
								<div className="resonance-notice info">
									<Zap size={14} />
									<span>{compareResult.limit_status.note}</span>
								</div>
							)}
							{compareResult.market_control?.market_driven && (
								<div className="resonance-notice">
									<AlertTriangle size={14} />
									<span>{compareResult.market_control.note}</span>
								</div>
							)}

							{/* Headline 4 KPIs */}
							<section className="resonance-kpi-grid">
								<article className="resonance-kpi-card">
									<small>当日全天跟随度</small>
									<strong className={scoreGrade.tone}>
										{compareResult.session_score} <span style={{ fontSize: 12, fontWeight: 500 }}>分 · {scoreGrade.label}</span>
									</strong>
									<em>
										有向相关 {compareResult.signed_corr.toFixed(2)}
										{compareResult.market_control
											? ` · 去大盘 ${compareResult.market_control.excess_price_corr.toFixed(2)}`
											: ''}
									</em>
								</article>
								<article className="resonance-kpi-card">
									<small>近 30 分钟实时跟随</small>
									<strong className={compareResult.regime_delta >= 5 ? 'strong' : 'medium'}>
										{compareResult.recent_30m_score} <span style={{ fontSize: 12, fontWeight: 500 }}>分</span>
									</strong>
									<em>{compareResult.regime_change}</em>
								</article>
								<article className="resonance-kpi-card">
									<small>时序领滞角色</small>
									<strong style={{ fontSize: 17 }}>{compareResult.lead_lag.role}</strong>
									<em>
										同步 {compareResult.lead_lag.zero_corr.toFixed(2)} / 峰值 {compareResult.lead_lag.best_corr.toFixed(2)}
									</em>
								</article>
								<article className="resonance-kpi-card">
									<small>攻守弹性画像</small>
									<strong style={{ fontSize: 17 }}>{compareResult.asymmetry.label}</strong>
									<em>
										上行 {compareResult.asymmetry.upside_capture.toFixed(2)}x · 下行 {compareResult.asymmetry.downside_capture.toFixed(2)}x
									</em>
								</article>
							</section>

							{/* 4 Dimension Bars */}
							<section className="resonance-dims-grid" aria-label="四维拆解评分">
								<DimensionCard
									label="价格节奏同向"
									weight="35%"
									score={compareResult.dimensions.price_sync}
									detail={`${compareResult.opening.note}（${formatSignedPct(compareResult.opening.target_gap_percent)} / ${formatSignedPct(compareResult.opening.benchmark_gap_percent)}）`}
								/>
								<DimensionCard
									label="弹性与脉冲响应"
									weight="20%"
									score={compareResult.dimensions.elasticity_asymmetry}
									detail={`Beta ${compareResult.asymmetry.beta.toFixed(2)} · R² ${compareResult.asymmetry.r2.toFixed(2)} · 脉冲 ${compareResult.impulses.followed_count}/${compareResult.impulses.benchmark_count}`}
								/>
								<DimensionCard
									label="分钟级领滞同步"
									weight="15%"
									score={compareResult.dimensions.lead_lag_score}
									detail={`最优滞后 ${compareResult.lead_lag.lag_minutes > 0 ? `+${compareResult.lead_lag.lag_minutes}` : compareResult.lead_lag.lag_minutes} 分钟（正=跟风，负=先手）`}
								/>
								<DimensionCard
									label="量比共振度"
									weight="30%"
									score={compareResult.dimensions.volume_ratio_sync}
									detail={`${compareResult.volume.status} · 累计 ${formatVR(compareResult.volume.target_cum_vr)} / ${formatVR(compareResult.volume.benchmark_cum_vr)} · 放量响应 ${(compareResult.volume.surge_response_rate * 100).toFixed(0)}%`}
								/>
							</section>

							{/* Summary line */}
							<div className="resonance-summary-box">{compareResult.summary}</div>

							{/* Dual-pane intraday price & 5m volume-ratio chart */}
							<section className="resonance-chart-card">
								<div className="resonance-chart-header">
									<h4>当日分时涨跌幅 + 5 分钟同位脉冲量比叠加</h4>
									<button
										type="button"
										className={`resonance-pill ${showVWAP ? 'active' : ''}`}
										onClick={() => setShowVWAP((v) => !v)}
									>
										{showVWAP ? '隐藏分时均价线' : '显示分时均价线'}
									</button>
								</div>
								<IntradayResonanceChart
									points={compareResult.chart}
									targetName={compareResult.target.name}
									benchmarkName={compareResult.benchmark.name}
									showVWAP={showVWAP}
								/>
							</section>

							{/* Lead-lag curve + Impulse response list */}
							<section className="resonance-subgrid">
								<div className="resonance-subcard">
									<h4>分钟级互相关曲线（−5m 先手 ← 0 同步 → +5m 跟风）</h4>
									<div className="resonance-lag-bars" role="img" aria-label="分钟级领滞互相关柱状图">
										{compareResult.lead_lag.curve.map((pt) => {
											const isPeak = pt.lag_minutes === compareResult.lead_lag.lag_minutes && compareResult.lead_lag.best_corr >= 0.2;
											const pct = Math.max(6, Math.min(100, Math.abs(pt.corr) * 100));
											return (
												<div key={pt.lag_minutes} className="resonance-lag-col" title={`滞后 ${pt.lag_minutes} 分钟：相关系数 ${pt.corr.toFixed(3)}`}>
													<div className="resonance-lag-bar-track">
														<div
															className={`resonance-lag-bar-fill ${isPeak ? 'peak' : pt.corr < 0 ? 'neg' : ''}`}
															style={{ height: `${pct}%` }}
														/>
													</div>
													<small>{pt.lag_minutes > 0 ? `+${pt.lag_minutes}` : pt.lag_minutes}</small>
												</div>
											);
										})}
									</div>
								</div>

								<div className="resonance-subcard">
									<h4>
										<Flame size={13} style={{ verticalAlign: '-2px', marginRight: 4 }} />
										基准盘中关键脉冲跟踪（{compareResult.impulses.followed_count}/{compareResult.impulses.benchmark_count}）
									</h4>
									{compareResult.impulses.events.length === 0 ? (
										<div style={{ color: 'var(--theme-subtle)', fontSize: 'var(--fs-caption)', padding: '12px 0' }}>
											{compareResult.impulses.summary}
										</div>
									) : (
										<div className="resonance-impulse-list">
											{compareResult.impulses.events.map((evt) => (
												<div key={`${evt.time}-${evt.direction}`} className="resonance-impulse-row">
													<strong>{evt.time}</strong>
													<span className={evt.direction === 'up' ? 'up' : 'down'}>
														{evt.direction === 'up' ? '急拉' : '急杀'} {formatSignedPct(evt.benchmark_change)}
													</span>
													<span>
														目标 {formatSignedPct(evt.target_change)} · 5m量比 {formatVR(evt.target_vr_5m)}
														{evt.followed ? ` · 滞后${evt.lag_minutes}m` : ''}
													</span>
													<span className={`resonance-tag ${evt.volume_confirmed ? 'strong' : evt.followed ? 'blue' : 'warn'}`}>
														{evt.volume_confirmed ? '放量跟进' : evt.followed ? '无量跟进' : '未跟进'}
													</span>
												</div>
											))}
										</div>
									)}
								</div>
							</section>
						</div>
					)}
				</section>
			</div>
		</div>
	);
}

function DimensionCard({ label, weight, score, detail }: { label: string; weight: string; score: number; detail: string }) {
	return (
		<article className="resonance-dim-card">
			<div className="resonance-dim-head">
				<span>
					{label} <em style={{ fontStyle: 'normal', opacity: 0.7 }}>({weight})</em>
				</span>
				<strong>{score}</strong>
			</div>
			<div className="resonance-dim-bar">
				<i className={score >= 75 ? 'strong' : ''} style={{ width: `${Math.max(4, Math.min(100, score))}%` }} />
			</div>
			<small>{detail}</small>
		</article>
	);
}

function ResonanceRow({
	rank,
	item,
	active,
	onSelect,
}: {
	rank: number;
	item: ResonanceCandidate;
	active: boolean;
	onSelect: () => void;
}) {
	const grade = resonanceScoreGrade(item.session_score, item.signed_corr);
	const chgTone = item.change_percent > 0 ? 'up' : item.change_percent < 0 ? 'down' : 'flat';
	const isIndex = item.instrument_type === 'index';
	const subText = isIndex ? `${item.symbol} · 主要指数` : item.industry ? `${item.symbol} · ${item.industry}` : item.symbol;
	return (
		<button type="button" className={`resonance-rank-item ${active ? 'active' : ''}`} onClick={onSelect}>
			<span className="resonance-rank-num">{String(rank).padStart(2, '0')}</span>
			<div className="resonance-rank-main">
				<div className="resonance-rank-head">
					<span className="resonance-rank-name-wrap">
						<strong title={item.name}>{item.name}</strong>
						{isIndex && <span className="resonance-tag index">指数</span>}
					</span>
					<span className={`resonance-score-pill ${grade.tone}`}>
						{item.role_key === 'seesaw' ? item.signed_corr.toFixed(2) : `${item.session_score}分`}
					</span>
				</div>
				<div className="resonance-rank-subrow">
					<span className="resonance-rank-sub" title={subText}>
						{subText}
					</span>
					<span className="resonance-rank-quote">
						<em className={chgTone}>{formatSignedPct(item.change_percent)}</em>
						<small> · 量比 {formatVR(item.cum_volume_ratio)}</small>
					</span>
				</div>
				<div className="resonance-rank-foot">
					<div className="resonance-rank-badges">
						<span className={`resonance-tag ${roleTone(item.role_key)}`}>{item.role}</span>
						<span className="resonance-tag">{item.volume_status}</span>
						{item.shared_themes?.slice(0, 1).map((theme) => (
							<span key={theme} className="resonance-tag blue">
								{theme}
							</span>
						))}
					</div>
					<small className="resonance-rank-amount">{formatCompactAmount(item.amount)}</small>
				</div>
			</div>
		</button>
	);
}

function SecurityPicker({
	config,
	label,
	placeholder,
	value,
	presets,
	onSelect,
}: {
	config: BackendConfig | null;
	label: string;
	placeholder: string;
	value: PickedSecurity;
	presets: PickedSecurity[];
	onSelect: (picked: PickedSecurity) => void;
}) {
	const [editing, setEditing] = useState(false);
	const [query, setQuery] = useState('');
	const blurTimer = useRef<number | null>(null);
	const { suggestions } = useStockSuggestions(config, editing ? query : '');

	const combined = useMemo(() => {
		const q = query.trim().toUpperCase();
		const presetHits = presets.filter((item) => !q || item.symbol.toUpperCase().includes(q) || item.name.toUpperCase().includes(q));
		const seen = new Set<string>();
		const out: PickedSecurity[] = [];
		for (const item of [...presetHits, ...suggestions]) {
			if (seen.has(item.symbol)) continue;
			seen.add(item.symbol);
			out.push({ symbol: item.symbol, name: item.name });
		}
		return out.slice(0, 10);
	}, [presets, query, suggestions]);

	const commit = (picked: PickedSecurity) => {
		if (blurTimer.current) window.clearTimeout(blurTimer.current);
		setEditing(false);
		setQuery('');
		onSelect(picked);
	};

	const submitRaw = () => {
		if (combined.length > 0 && query.trim()) {
			commit(combined[0]);
			return;
		}
		const direct = directStockCode(query.trim());
		if (direct) {
			commit({ symbol: direct, name: direct });
		}
	};

	const displayText = editing ? query : `${value.name} (${value.symbol})`;

	return (
		<div className="resonance-picker">
			<Search size={14} />
			<label>{label}</label>
			<input
				aria-label={label}
				placeholder={placeholder}
				value={displayText}
				onFocus={() => {
					setEditing(true);
					setQuery('');
				}}
				onChange={(event) => {
					setEditing(true);
					setQuery(event.target.value);
				}}
				onBlur={() => {
					blurTimer.current = window.setTimeout(() => setEditing(false), 180);
				}}
				onKeyDown={(event) => {
					if (event.key === 'Enter') {
						event.preventDefault();
						submitRaw();
					} else if (event.key === 'Escape') {
						setEditing(false);
						setQuery('');
					}
				}}
			/>
			{editing && combined.length > 0 && (
				<div className="resonance-picker-dropdown" role="listbox" aria-label={`${label}候选项`}>
					{combined.map((item) => (
						<button
							key={item.symbol}
							type="button"
							role="option"
							onMouseDown={(event) => {
								event.preventDefault();
								commit(item);
							}}
						>
							<span>{item.name}</span>
							<small>{item.symbol}</small>
						</button>
					))}
				</div>
			)}
		</div>
	);
}

function roleTone(roleKey: ResonanceRoleKey) {
	if (roleKey === 'lead' || roleKey === 'sync') return 'strong';
	if (roleKey === 'lag') return 'blue';
	if (roleKey === 'seesaw') return 'seesaw';
	return '';
}

function tagTone(tag: string) {
	if (tag.includes('强共振') || tag.includes('量价同步') || tag.includes('跟涨抗跌') || tag.includes('升温')) return 'strong';
	if (tag.includes('大盘驱动') || tag.includes('滞涨') || tag.includes('无量')) return 'warn';
	if (tag.includes('跷跷板') || tag.includes('背离')) return 'seesaw';
	return 'blue';
}
