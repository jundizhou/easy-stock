import type { BackendConfig, SourceMeta } from './backend';
import { requestJSON } from './backend';

export type ResonanceInstrumentType = 'stock' | 'etf' | 'index';
export type ResonanceScope = 'market' | 'sector';
export type ResonanceRoleKey = 'sync' | 'lag' | 'lead' | 'weak' | 'seesaw';
export type ResonanceMode = 'intraday' | 'daily';
export type DailyResonanceRangeKey = '1w' | '2w' | '1m' | '3m' | '6m' | '1y' | 'custom';

export const DAILY_RESONANCE_RANGE_PRESETS: Array<{ key: Exclude<DailyResonanceRangeKey, 'custom'>; label: string }> = [
	{ key: '1w', label: '近1周' },
	{ key: '2w', label: '近2周' },
	{ key: '1m', label: '近1个月' },
	{ key: '3m', label: '近3个月' },
	{ key: '6m', label: '近6个月' },
	{ key: '1y', label: '近1年' },
];

export type DailyResonanceSecuritySummary = {
	symbol: string;
	name: string;
	instrument_type: ResonanceInstrumentType;
	start_close: number;
	end_close: number;
	period_return: number;
	latest_change_percent: number;
	avg_amount: number;
	avg_volume_ratio: number;
	industry?: string;
};

export type DailyResonanceLagPoint = {
	lag_days: number;
	corr: number;
};

export type DailyResonanceLeadLag = {
	lag_days: number;
	zero_corr: number;
	best_corr: number;
	role: string;
	role_key: ResonanceRoleKey;
	curve: DailyResonanceLagPoint[];
};

export type DailyResonanceVolumeDetail = {
	target_avg_vr: number;
	benchmark_avg_vr: number;
	recent_5d_vr_target: number;
	recent_5d_vr_benchmark: number;
	directed_sync: number;
	surge_response_rate: number;
	divergence_count: number;
	baseline_days: number;
	status: string;
};

export type DailyResonanceImpulseEvent = {
	date: string;
	direction: 'up' | 'down';
	benchmark_change: number;
	target_change: number;
	target_vr: number;
	lag_days: number;
	followed: boolean;
	volume_confirmed: boolean;
};

export type DailyResonanceImpulses = {
	benchmark_count: number;
	followed_count: number;
	volume_confirmed_count: number;
	avg_lag_days: number;
	summary: string;
	events: DailyResonanceImpulseEvent[];
};

export type DailyResonanceLimitStatus = {
	target_limit_days: number;
	benchmark_limit_days: number;
	target_one_word_days: number;
	benchmark_one_word_days: number;
	note?: string;
};

export type DailyResonanceChartPoint = {
	date: string;
	target_cum_return: number;
	benchmark_cum_return: number;
	target_daily_change: number;
	benchmark_daily_change: number;
	target_ma5_return: number;
	benchmark_ma5_return: number;
	target_vr: number;
	benchmark_vr: number;
	target_amount: number;
	benchmark_amount: number;
	impulse_dir?: 'up' | 'down';
	impulse_followed?: boolean;
};

export type DailyResonanceCompareResult = {
	target: DailyResonanceSecuritySummary;
	benchmark: DailyResonanceSecuritySummary;
	range_key: DailyResonanceRangeKey;
	range_label: string;
	start_date: string;
	end_date: string;
	trading_days: number;
	confidence: 'high' | 'medium' | 'low';
	confidence_note?: string;
	period_score: number;
	recent_score: number;
	recent_window_days: number;
	regime_delta: number;
	regime_change: string;
	signed_corr: number;
	same_direction_rate: number;
	dimensions: ResonanceDimensions;
	lead_lag: DailyResonanceLeadLag;
	asymmetry: ResonanceAsymmetry;
	volume: DailyResonanceVolumeDetail;
	impulses: DailyResonanceImpulses;
	limit_status: DailyResonanceLimitStatus;
	market_control?: ResonanceMarketControl | null;
	tags: string[];
	summary: string;
	chart: DailyResonanceChartPoint[];
	meta: SourceMeta;
};

export type DailyResonanceCandidate = {
	symbol: string;
	name: string;
	instrument_type?: ResonanceInstrumentType;
	industry?: string;
	shared_themes?: string[];
	latest_price: number;
	period_return: number;
	latest_change_percent: number;
	avg_amount: number;
	avg_volume_ratio: number;
	recent_5d_vr: number;
	period_score: number;
	recent_score: number;
	regime_delta: number;
	signed_corr: number;
	same_direction_rate: number;
	excess_price_corr?: number;
	role: string;
	role_key: ResonanceRoleKey;
	lag_days: number;
	asymmetry_label: string;
	volume_status: string;
	impulse_summary?: string;
	dimensions: ResonanceDimensions;
	tags: string[];
};

export type DailyResonanceScanResult = {
	target: DailyResonanceSecuritySummary;
	range_key: DailyResonanceRangeKey;
	range_label: string;
	start_date: string;
	end_date: string;
	trading_days: number;
	scope: ResonanceScope;
	market_orthogonal: boolean;
	universe_count: number;
	candidate_count: number;
	refined_count: number;
	cache_hits: number;
	total_ms: number;
	note?: string;
	items: DailyResonanceCandidate[];
	seesaw_items: DailyResonanceCandidate[];
	meta: SourceMeta;
};

export type ResonanceSecuritySummary = {
	symbol: string;
	name: string;
	instrument_type: ResonanceInstrumentType;
	pre_close: number;
	latest_price: number;
	change_percent: number;
	amount: number;
	cum_volume_ratio: number;
	industry?: string;
};

export type ResonanceDimensions = {
	price_sync: number;
	elasticity_asymmetry: number;
	lead_lag_score: number;
	volume_ratio_sync: number;
};

export type ResonanceOpening = {
	target_gap_percent: number;
	benchmark_gap_percent: number;
	aligned: boolean;
	note: string;
};

export type ResonanceLagPoint = {
	lag_minutes: number;
	corr: number;
};

export type ResonanceLeadLag = {
	lag_minutes: number;
	zero_corr: number;
	best_corr: number;
	role: string;
	role_key: ResonanceRoleKey;
	curve: ResonanceLagPoint[];
};

export type ResonanceAsymmetry = {
	beta: number;
	r2: number;
	upside_capture: number;
	downside_capture: number;
	label: string;
};

export type ResonanceVolumeDetail = {
	target_cum_vr: number;
	benchmark_cum_vr: number;
	recent_5m_vr_target: number;
	recent_5m_vr_benchmark: number;
	directed_sync: number;
	surge_response_rate: number;
	divergence_count: number;
	history_baseline_days: number;
	status: string;
};

export type ResonanceImpulseEvent = {
	time: string;
	direction: 'up' | 'down';
	benchmark_change: number;
	target_change: number;
	target_vr_5m: number;
	lag_minutes: number;
	followed: boolean;
	volume_confirmed: boolean;
};

export type ResonanceImpulses = {
	benchmark_count: number;
	followed_count: number;
	volume_confirmed_count: number;
	avg_lag_minutes: number;
	summary: string;
	events: ResonanceImpulseEvent[];
};

export type ResonanceLimitStatus = {
	target_sealed: boolean;
	target_sealed_at?: string;
	benchmark_sealed: boolean;
	benchmark_sealed_at?: string;
	note?: string;
};

export type ResonanceMarketControl = {
	index_symbol: string;
	index_name: string;
	raw_price_corr: number;
	excess_price_corr: number;
	market_driven: boolean;
	note: string;
};

export type ResonanceChartPoint = {
	time: string;
	target_change: number;
	benchmark_change: number;
	target_vwap_change: number;
	benchmark_vwap_change: number;
	target_vr_5m: number;
	benchmark_vr_5m: number;
	target_amount: number;
	benchmark_amount: number;
	impulse_dir?: 'up' | 'down';
	impulse_followed?: boolean;
};

export type ResonanceCompareResult = {
	target: ResonanceSecuritySummary;
	benchmark: ResonanceSecuritySummary;
	trade_date: string;
	as_of: string;
	effective_minutes: number;
	confidence: 'high' | 'medium' | 'low';
	confidence_note?: string;
	session_score: number;
	recent_30m_score: number;
	regime_delta: number;
	regime_change: string;
	signed_corr: number;
	dimensions: ResonanceDimensions;
	opening: ResonanceOpening;
	lead_lag: ResonanceLeadLag;
	asymmetry: ResonanceAsymmetry;
	volume: ResonanceVolumeDetail;
	impulses: ResonanceImpulses;
	limit_status: ResonanceLimitStatus;
	market_control?: ResonanceMarketControl | null;
	tags: string[];
	summary: string;
	chart: ResonanceChartPoint[];
	meta: SourceMeta;
};

export type ResonanceCandidate = {
	symbol: string;
	name: string;
	instrument_type?: ResonanceInstrumentType;
	industry?: string;
	shared_themes?: string[];
	latest_price: number;
	change_percent: number;
	amount: number;
	cum_volume_ratio: number;
	recent_5m_vr: number;
	session_score: number;
	recent_30m_score: number;
	regime_delta: number;
	signed_corr: number;
	excess_price_corr?: number;
	coarse_score: number;
	refined: boolean;
	role: string;
	role_key: ResonanceRoleKey;
	lag_minutes: number;
	asymmetry_label: string;
	volume_status: string;
	impulse_summary?: string;
	dimensions: ResonanceDimensions;
	tags: string[];
};

export type ResonanceScanResult = {
	target: ResonanceSecuritySummary;
	trade_date: string;
	as_of: string;
	scope: ResonanceScope;
	scan_mode: 'intraday_matrix' | 'cold_start_recall';
	market_orthogonal: boolean;
	fast_only: boolean;
	universe_count: number;
	candidate_count: number;
	refined_count: number;
	matrix_minutes: number;
	compute_ms: number;
	total_ms: number;
	note?: string;
	items: ResonanceCandidate[];
	seesaw_items: ResonanceCandidate[];
	meta: SourceMeta;
};

export type ResonanceMatrixStatus = {
	trade_date: string;
	stock_count: number;
	minute_count: number;
	last_clock: string;
	ready_for_scan: boolean;
	last_updated_at?: string;
};

export type BenchmarkPreset = {
	symbol: string;
	name: string;
	kind: ResonanceInstrumentType;
};

export const RESONANCE_BENCHMARK_PRESETS: BenchmarkPreset[] = [
	{ symbol: '000300.SH', name: '沪深300', kind: 'index' },
	{ symbol: '000001.SH', name: '上证指数', kind: 'index' },
	{ symbol: '399006.SZ', name: '创业板指', kind: 'index' },
	{ symbol: '000688.SH', name: '科创50', kind: 'index' },
	{ symbol: '000698.SH', name: '科创100', kind: 'index' },
	{ symbol: '000905.SH', name: '中证500', kind: 'index' },
	{ symbol: '000852.SH', name: '中证1000', kind: 'index' },
	{ symbol: '510300.SH', name: '沪深300ETF', kind: 'etf' },
	{ symbol: '512480.SH', name: '半导体ETF', kind: 'etf' },
	{ symbol: '512880.SH', name: '证券ETF', kind: 'etf' },
];

export const RESONANCE_DEFAULT_TARGETS = [
	{ symbol: '600519.SH', name: '贵州茅台' },
	{ symbol: '300750.SZ', name: '宁德时代' },
	{ symbol: '002594.SZ', name: '比亚迪' },
	{ symbol: '601318.SH', name: '中国平安' },
	{ symbol: '300059.SZ', name: '东方财富' },
];

export async function fetchResonanceStatus(config: BackendConfig): Promise<ResonanceMatrixStatus> {
	const payload = await requestJSON<{ data: ResonanceMatrixStatus }>(config, '/api/v1/market/resonance/status');
	return payload.data;
}

export async function fetchResonanceCompare(
	config: BackendConfig,
	target: string,
	benchmark: string,
): Promise<{ data: ResonanceCompareResult; meta: SourceMeta }> {
	const params = new URLSearchParams({ target, benchmark });
	return requestJSON<{ data: ResonanceCompareResult; meta: SourceMeta }>(
		config,
		`/api/v1/market/resonance/compare?${params.toString()}`,
	);
}

export async function fetchResonanceScan(
	config: BackendConfig,
	options: {
		symbol: string;
		scope: ResonanceScope;
		limit?: number;
		orthogonal?: boolean;
		fast?: boolean;
	},
): Promise<{ data: ResonanceScanResult; meta: SourceMeta }> {
	const params = new URLSearchParams({
		symbol: options.symbol,
		scope: options.scope,
		limit: String(options.limit ?? 10),
		orthogonal: options.orthogonal === false ? '0' : '1',
		fast: options.fast ? '1' : '0',
	});
	return requestJSON<{ data: ResonanceScanResult; meta: SourceMeta }>(
		config,
		`/api/v1/market/resonance/scan?${params.toString()}`,
	);
}

export async function fetchDailyResonanceCompare(
	config: BackendConfig,
	options: {
		target: string;
		benchmark: string;
		range: DailyResonanceRangeKey;
		startDate?: string;
		endDate?: string;
	},
): Promise<{ data: DailyResonanceCompareResult; meta: SourceMeta }> {
	const params = new URLSearchParams({
		target: options.target,
		benchmark: options.benchmark,
		range: options.range,
	});
	if (options.range === 'custom' && options.startDate && options.endDate) {
		params.set('start_date', options.startDate);
		params.set('end_date', options.endDate);
	}
	return requestJSON<{ data: DailyResonanceCompareResult; meta: SourceMeta }>(
		config,
		`/api/v1/market/resonance/daily/compare?${params.toString()}`,
	);
}

export async function fetchDailyResonanceScan(
	config: BackendConfig,
	options: {
		symbol: string;
		scope: ResonanceScope;
		limit?: number;
		orthogonal?: boolean;
		range: DailyResonanceRangeKey;
		startDate?: string;
		endDate?: string;
	},
): Promise<{ data: DailyResonanceScanResult; meta: SourceMeta }> {
	const params = new URLSearchParams({
		symbol: options.symbol,
		scope: options.scope,
		limit: String(options.limit ?? 12),
		orthogonal: options.orthogonal === false ? '0' : '1',
		range: options.range,
	});
	if (options.range === 'custom' && options.startDate && options.endDate) {
		params.set('start_date', options.startDate);
		params.set('end_date', options.endDate);
	}
	return requestJSON<{ data: DailyResonanceScanResult; meta: SourceMeta }>(
		config,
		`/api/v1/market/resonance/daily/scan?${params.toString()}`,
	);
}

export function resonanceScoreGrade(score: number, signedCorr?: number): { label: string; tone: 'strong' | 'medium' | 'weak' | 'seesaw' } {
	if (signedCorr != null && signedCorr <= -0.25) return { label: '反向跷跷板', tone: 'seesaw' };
	if (score >= 75) return { label: '强共振', tone: 'strong' };
	if (score >= 55) return { label: '中度跟随', tone: 'medium' };
	if (score >= 35) return { label: '弱跟随', tone: 'weak' };
	return { label: '独立走势', tone: 'weak' };
}

export function formatSignedPct(value: number | null | undefined): string {
	if (value == null || !Number.isFinite(value)) return '--';
	return `${value > 0 ? '+' : ''}${value.toFixed(2)}%`;
}

export function formatVR(value: number | null | undefined): string {
	if (value == null || !Number.isFinite(value) || value <= 0) return '--';
	return `${value.toFixed(2)}x`;
}

export function formatCompactAmount(value: number | null | undefined): string {
	if (value == null || !Number.isFinite(value) || value <= 0) return '--';
	if (value >= 1e8) return `${(value / 1e8).toFixed(2)}亿`;
	if (value >= 1e4) return `${(value / 1e4).toFixed(0)}万`;
	return `${value.toFixed(0)}元`;
}

export function instrumentTypeLabel(kind?: string): string {
	if (kind === 'index') return '指数';
	if (kind === 'etf') return 'ETF';
	return '个股';
}

export function buildResonancePrompt(
	compare: ResonanceCompareResult | null,
	scan: ResonanceScanResult | null,
	asOf: string,
): string {
	const lines: string[] = [
		`请基于以下 easy-stock「当日盘中共振对比」结构化分时证据，生成截至 ${asOf} 的盘中联动分析。`,
		'要求：严格区分事实与推断；先判断当前联动强度、资金量比是否真共振、谁先手谁跟风，再分析攻守不对称（跟涨抗跌还是跟跌不跟涨）和潜在假跟随/大盘驱动风险，最后给出盘中后续验证观察条件。',
	];
	if (compare) {
		lines.push(
			'',
			`【1v1 盘中四维精算：${compare.target.name}（${compare.target.symbol}） vs ${compare.benchmark.name}（${compare.benchmark.symbol}，${instrumentTypeLabel(compare.benchmark.instrument_type)}）】`,
			`交易日 ${compare.trade_date} 截至 ${compare.as_of}（有效分钟 ${compare.effective_minutes}，置信度 ${compare.confidence}）`,
			`全天跟随度 ${compare.session_score} 分，近30分钟 ${compare.recent_30m_score} 分（${compare.regime_change}），有向相关 ${compare.signed_corr.toFixed(3)}`,
			`四维拆解：价格同向 ${compare.dimensions.price_sync} / 弹性与脉冲 ${compare.dimensions.elasticity_asymmetry} / 领滞同步 ${compare.dimensions.lead_lag_score} / 量比共振 ${compare.dimensions.volume_ratio_sync}`,
			`领滞关系：${compare.lead_lag.role}（lag=${compare.lead_lag.lag_minutes}m，同步相关 ${compare.lead_lag.zero_corr.toFixed(3)}，最优相关 ${compare.lead_lag.best_corr.toFixed(3)}）`,
			`攻守弹性：${compare.asymmetry.label}（Beta ${compare.asymmetry.beta.toFixed(2)}，R² ${compare.asymmetry.r2.toFixed(3)}，上行捕获 ${compare.asymmetry.upside_capture.toFixed(2)}x，下行捕获 ${compare.asymmetry.downside_capture.toFixed(2)}x）`,
			`量比共振：${compare.volume.status}（目标同位累计量比 ${formatVR(compare.volume.target_cum_vr)} / 基准 ${formatVR(compare.volume.benchmark_cum_vr)}；近5m脉冲量比 ${formatVR(compare.volume.recent_5m_vr_target)} / ${formatVR(compare.volume.recent_5m_vr_benchmark)}；放量响应率 ${(compare.volume.surge_response_rate * 100).toFixed(0)}%；放量背离 ${compare.volume.divergence_count} 次）`,
			`脉冲统计：${compare.impulses.summary}`,
		);
		if (compare.market_control) {
			lines.push(`大盘剥离核验：${compare.market_control.note}`);
		}
		if (compare.limit_status.note) {
			lines.push(`涨跌停保护：${compare.limit_status.note}`);
		}
		lines.push(`标签：${compare.tags.join('、') || '无'}`);
	}
	if (scan && scan.items.length > 0) {
		lines.push(
			'',
			`【自动共振榜 Top ${Math.min(12, scan.items.length)}（目标 ${scan.target.name} ${scan.target.symbol}，含主要指数统一排序，范围 ${scan.scope === 'sector' ? '同行业/题材' : '全市场'}）】`,
			...scan.items.slice(0, 12).map((item, idx) =>
				`${idx + 1}. ${item.instrument_type === 'index' ? '[指数] ' : ''}${item.name}（${item.symbol}${item.industry ? ` · ${item.industry}` : ''}）：全天 ${item.session_score} 分 / 近30m ${item.recent_30m_score} 分，${item.role}，${item.asymmetry_label}，${item.volume_status}，当日 ${formatSignedPct(item.change_percent)}，量比 ${formatVR(item.cum_volume_ratio)}${item.shared_themes?.length ? `，共性题材：${item.shared_themes.join('/')}` : ''}`,
			),
		);
		if (scan.seesaw_items.length > 0) {
			lines.push(
				'【反向跷跷板警示】',
				...scan.seesaw_items.map((item, idx) =>
					`${idx + 1}. ${item.name}（${item.symbol}）：有向相关 ${item.signed_corr.toFixed(2)}，当日 ${formatSignedPct(item.change_percent)}，量比 ${formatVR(item.cum_volume_ratio)}`,
				),
			);
		}
	}
	return lines.join('\n');
}

export function buildDailyResonancePrompt(
	compare: DailyResonanceCompareResult | null,
	scan: DailyResonanceScanResult | null,
): string {
	const rangeText = compare
		? `${compare.range_label}（${compare.start_date} ~ ${compare.end_date}，共 ${compare.trading_days} 个交易日）`
		: scan
			? `${scan.range_label}（${scan.start_date} ~ ${scan.end_date}，共 ${scan.trading_days} 个交易日）`
			: '近1个月';
	const lines: string[] = [
		`请基于以下 easy-stock「日K多周期共振对比」结构化日线证据，生成区间 ${rangeText} 的波段联动研究结论。`,
		'要求：严格区分事实与推断；先判断区间波段共振强度、量能是否同步放大、日级先手/滞后关系，再分析攻守弹性（跟涨抗跌还是跟跌不跟涨）与大盘剥离后的真实主线联动度，最后给出后续波段跟踪与失效条件。',
	];
	if (compare) {
		lines.push(
			'',
			`【1v1 日K四维精算：${compare.target.name}（${compare.target.symbol}） vs ${compare.benchmark.name}（${compare.benchmark.symbol}，${instrumentTypeLabel(compare.benchmark.instrument_type)}）】`,
			`时间区间 ${compare.start_date} ~ ${compare.end_date}（${compare.trading_days} 个有效交易日，置信度 ${compare.confidence}）`,
			`区间涨跌：目标 ${formatSignedPct(compare.target.period_return)} / 基准 ${formatSignedPct(compare.benchmark.period_return)}；日均成交额 ${formatCompactAmount(compare.target.avg_amount)} / ${formatCompactAmount(compare.benchmark.avg_amount)}`,
			`区间共振度 ${compare.period_score} 分，近${compare.recent_window_days}日 ${compare.recent_score} 分（${compare.regime_change}），有向相关 ${compare.signed_corr.toFixed(3)}，同向交易日占比 ${(compare.same_direction_rate * 100).toFixed(0)}%`,
			`四维拆解：价格节奏 ${compare.dimensions.price_sync} / 弹性与脉冲 ${compare.dimensions.elasticity_asymmetry} / 日级领滞 ${compare.dimensions.lead_lag_score} / 量能共振 ${compare.dimensions.volume_ratio_sync}`,
			`领滞关系：${compare.lead_lag.role}（lag=${compare.lead_lag.lag_days}日，同日相关 ${compare.lead_lag.zero_corr.toFixed(3)}，最优相关 ${compare.lead_lag.best_corr.toFixed(3)}）`,
			`攻守弹性：${compare.asymmetry.label}（Beta ${compare.asymmetry.beta.toFixed(2)}，R² ${compare.asymmetry.r2.toFixed(3)}，上行捕获 ${compare.asymmetry.upside_capture.toFixed(2)}x，下行捕获 ${compare.asymmetry.downside_capture.toFixed(2)}x）`,
			`量能共振：${compare.volume.status}（区间20日均量比 ${formatVR(compare.volume.target_avg_vr)} / ${formatVR(compare.volume.benchmark_avg_vr)}；近5日均量比 ${formatVR(compare.volume.recent_5d_vr_target)} / ${formatVR(compare.volume.recent_5d_vr_benchmark)}；放量响应率 ${(compare.volume.surge_response_rate * 100).toFixed(0)}%；背离 ${compare.volume.divergence_count} 次）`,
			`关键异动日：${compare.impulses.summary}`,
		);
		if (compare.market_control) {
			lines.push(`大盘剥离核验：${compare.market_control.note}`);
		}
		if (compare.limit_status.note) {
			lines.push(`涨跌停统计：${compare.limit_status.note}`);
		}
		lines.push(`标签：${compare.tags.join('、') || '无'}`);
	}
	if (scan && scan.items.length > 0) {
		lines.push(
			'',
			`【日K自动共振榜 Top ${Math.min(12, scan.items.length)}（目标 ${scan.target.name} ${scan.target.symbol}，含主要指数统一排序，范围 ${scan.scope === 'sector' ? '同行业/题材' : '全市场'}）】`,
			...scan.items.slice(0, 12).map((item, idx) =>
				`${idx + 1}. ${item.instrument_type === 'index' ? '[指数] ' : ''}${item.name}（${item.symbol}${item.industry ? ` · ${item.industry}` : ''}）：区间 ${item.period_score} 分 / 近5日 ${item.recent_score} 分，${item.role}，${item.asymmetry_label}，${item.volume_status}，区间 ${formatSignedPct(item.period_return)}，均量比 ${formatVR(item.avg_volume_ratio)}${item.shared_themes?.length ? `，共性题材：${item.shared_themes.join('/')}` : ''}`,
			),
		);
		if (scan.seesaw_items.length > 0) {
			lines.push(
				'【日K反向跷跷板警示】',
				...scan.seesaw_items.map((item, idx) =>
					`${idx + 1}. ${item.name}（${item.symbol}）：有向相关 ${item.signed_corr.toFixed(2)}，区间 ${formatSignedPct(item.period_return)}，均量比 ${formatVR(item.avg_volume_ratio)}`,
				),
			);
		}
	}
	return lines.join('\n');
}
