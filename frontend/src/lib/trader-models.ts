import { BackendConfig, requestJSON } from './backend';

export type BenchmarkIndex = {
	symbol: string;
	name: string;
	role: string;
};

export type MACDStateSnapshot = {
	state: number;
	label: string;
	dif: number;
	dea: number;
	hist: number;
	streak: number;
	prev_state: number;
	prev_label: string;
	bar_time: string;
};

export type LineRelation = {
	value: number;
	available: boolean;
	distance_pct: number;
	position: string;
	consecutive_above: number;
	consecutive_below: number;
	effective_break_down: boolean;
	effective_break_up: boolean;
	long_candle_break_down?: boolean;
	long_candle_break_up?: boolean;
	spike_only?: boolean;
	break_note?: string;
	pullback_count: number;
	pullback_reset_higher?: boolean;
	dea_confirmed?: boolean;
};

export type FirstTouchStatus = {
	direction: 'support' | 'resistance' | 'none';
	status: 'none' | 'armed' | 'triggered' | 'held' | 'invalidated';
	label: string;
	trigger_at?: string;
	level?: number;
	note?: string;
};

export type DivergenceSignal = {
	kind: 'none' | 'top' | 'bottom';
	label: string;
	protection_status: 'none' | 'protected' | 'active';
	protection_label: string;
	protection_reason?: string;
	pivot1_time?: string;
	pivot1_price?: number;
	pivot1_dif?: number;
	pivot2_time?: string;
	pivot2_price?: number;
	pivot2_dif?: number;
};

export type CycleSnapshot = {
	id: string;
	label: string;
	group: 'group1' | 'group2';
	order: number;
	source_period: string;
	synthetic: boolean;
	resample_rule?: string;
	available: boolean;
	warning?: string;
	bar_count: number;
	close: number;
	change_pct: number;
	last_bar_time: string;
	intraday_forming: boolean;
	partial_bar?: boolean;
	confirmed: MACDStateSnapshot;
	live: MACDStateSnapshot;
	live_shift_hint?: string;
	ma20: LineRelation;
	ma55: LineRelation;
	ma233: LineRelation;
	boll_upper: number;
	boll_lower: number;
	first_touch: FirstTouchStatus;
	n2_protection?: string;
	n1_maintain_ref?: string;
	divergence: DivergenceSignal;
	trend_segment: 'main_up' | 'main_down' | 'x_candidate_up' | 'x_candidate_down' | 'range';
	trend_label: string;
	reject_cross: 'none' | 'reject_death' | 'reject_golden';
	reject_cross_note?: string;
	action_hint: string;
};

export type ConfluenceContributor = {
	cycle_id: string;
	cycle_label: string;
	group: string;
	line: string;
	value: number;
};

export type ConfluenceZone = {
	kind: 'support' | 'resistance' | 'contested';
	label: string;
	center: number;
	low: number;
	high: number;
	distance_pct: number;
	strength: number;
	contributors: ConfluenceContributor[];
};

export type FibLevel = {
	ratio: string;
	price: number;
	distance_pct: number;
};

export type SwingFibonacci = {
	cycle_id: string;
	cycle_label: string;
	direction: 'up_swing' | 'down_swing';
	swing_low: number;
	swing_high: number;
	low_time: string;
	high_time: string;
	levels: FibLevel[];
};

export type TransmissionItem = {
	group: string;
	kind: string;
	title: string;
	detail: string;
	severity: 'positive' | 'warning' | 'danger' | 'neutral';
};

export type DisciplinePlan = {
	dominant_group: 'group1' | 'group2';
	dominant_group_label: string;
	dominant_reason: string;
	recommended_op_cycle: string;
	recommended_op_label: string;
	bias: 'bullish_protected' | 'bullish_cautious' | 'neutral_range' | 'bearish_cautious' | 'bearish_protected';
	bias_label: string;
	hard_guardrail: string;
	position_posture: string;
	if_then_rules: string[];
	watch_triggers: string[];
	risk_warnings: string[];
};

export type BreadthOverlay = {
	available: boolean;
	trade_date?: string;
	session_status?: string;
	source?: string;
	stale?: boolean;
	warning?: string;
	temperature?: number;
	sample_count?: number;
	up_count?: number;
	down_count?: number;
	flat_count?: number;
	up_percent?: number;
	median_change_pct?: number;
	emotion_score?: number;
	emotion_phase?: string;
	limit_up_count?: number;
	limit_down_count?: number;
	max_board_height?: number;
	total_amount_billion?: number;
	divergence_alert?: string;
	filter_conclusion: string;
	data_gap_note: string;
};

export type ChartMarker = {
	bar_index: number;
	time: string;
	price: number;
	kind: string;
	label: string;
	tone: 'up' | 'down' | 'warn';
};

export type ChartBar = {
	time: string;
	open: number;
	high: number;
	low: number;
	close: number;
	volume: number;
	amount: number;
	ma20?: number;
	ma55?: number;
	ma233?: number;
	boll_upper?: number;
	boll_lower?: number;
	dif: number;
	dea: number;
	hist: number;
	macd_state: number;
	forming?: boolean;
};

export type ChartSeries = {
	cycle_id: string;
	cycle_label: string;
	group: string;
	intraday_forming: boolean;
	bars: ChartBar[];
	markers: ChartMarker[];
};

export type PlaybookScenario = {
	name: string;
	trigger: string;
	expectation: string;
	confirmation: string;
	invalidation: string;
	posture: string;
	key_levels?: string[];
};

export type XueZongAIPlaybook = {
	symbol: string;
	name: string;
	generated_at: string;
	model?: string;
	headline: string;
	cycle_positioning: string;
	core_conflict: string;
	breadth_synthesis: string;
	scenarios: PlaybookScenario[];
	execution_rules: string[];
	data_gaps: string[];
	disclaimer: string;
};

export type XueZongMarketAnalysis = {
	symbol: string;
	name: string;
	role: string;
	supported_indexes: BenchmarkIndex[];
	generated_at: string;
	session_phase: string;
	latest_price: number;
	daily_change_pct: number;
	group1: CycleSnapshot[];
	group2: CycleSnapshot[];
	confluences: ConfluenceZone[];
	fibonacci?: SwingFibonacci;
	transmissions: TransmissionItem[];
	discipline: DisciplinePlan;
	breadth: BreadthOverlay;
	chart: ChartSeries;
	ai_playbook?: XueZongAIPlaybook;
	warnings?: string[];
	disclaimer: string;
};

export async function fetchXueZongMarket(
	config: BackendConfig,
	symbol: string,
	chartPeriod?: string,
	refresh = false,
	signal?: AbortSignal,
): Promise<XueZongMarketAnalysis> {
	const params = new URLSearchParams({ symbol });
	if (chartPeriod) params.set('chart_period', chartPeriod);
	if (refresh) params.set('refresh', '1');
	const payload = await requestJSON<{ data: XueZongMarketAnalysis }>(
		config,
		`/api/v1/trader-models/xuezong?${params.toString()}`,
		{ signal },
	);
	return payload.data;
}

export async function generateXueZongPlaybook(
	config: BackendConfig,
	symbol: string,
	chartPeriod?: string,
	refresh = false,
): Promise<XueZongAIPlaybook> {
	const payload = await requestJSON<{ data: XueZongAIPlaybook }>(
		config,
		'/api/v1/trader-models/xuezong/ai',
		{
			method: 'POST',
			headers: { 'Content-Type': 'application/json' },
			body: JSON.stringify({
				symbol,
				chart_period: chartPeriod || '',
				refresh,
			}),
		},
	);
	return payload.data;
}
