import { logRuntimeEvent, runtimeErrorDetails, runtimeFeatureForPath } from './runtime-log';
import type { ResearchReport } from './stock-research';

export type BackendConfig = {
  backendUrl: string;
  token: string;
};

export type TokenUsageSummary = {
	rows: Array<{
		runtime?: string;
		date: string;
		module: string;
		original_module?: string;
		model: string;
		prompt_tokens: number;
		completion_tokens: number;
		total_tokens: number;
		estimated_prompt_tokens: number;
		estimated_completion_tokens: number;
		estimated_total_tokens: number;
	}>;
	modules: string[];
	models: string[];
	total: {
		prompt_tokens: number;
		completion_tokens: number;
		total_tokens: number;
		estimated_prompt_tokens: number;
		estimated_completion_tokens: number;
		estimated_total_tokens: number;
	};
};

export type ReviewBrowserSource = 'xueqiu' | 'taoguba' | 'x';

export type BackendBridge = {
  getBackendConfig: () => Promise<BackendConfig>;
  setTitleBarTheme?: (dark: boolean) => Promise<boolean>;
	getRuntimeLogStatus?: () => Promise<RuntimeLogStatus>;
	openRuntimeLogs?: () => Promise<void>;
	logRuntimeEvent?: (entry: RuntimeLogEntry) => Promise<boolean>;
  getBrowserAuthStatus?: (profileId: string, source?: ReviewBrowserSource) => Promise<BrowserAuthStatus>;
  openReviewSourceLogin?: (source: ReviewBrowserSource, profileId: string, homepageURL: string) => Promise<BrowserAuthStatus>;
  openXueqiuLogin?: (profileId: string, homepageURL: string) => Promise<BrowserAuthStatus>;
  getUpdateStatus?: () => Promise<AppUpdateStatus>;
  checkForUpdates?: () => Promise<AppUpdateStatus>;
  downloadUpdate?: () => Promise<AppUpdateStatus>;
  installUpdate?: () => Promise<AppUpdateStatus>;
  openUpdateRelease?: () => Promise<void>;
  openUpdateBackups?: () => Promise<void>;
  openOfficialWebsite?: () => Promise<void>;
  onUpdateStatus?: (listener: (status: AppUpdateStatus) => void) => () => void;
};

export type RuntimeLogStatus = {
	available: boolean;
	directory: string;
	max_file_mb: number;
	backup_files: number;
};

export type RuntimeLogEntry = {
	level: 'debug' | 'info' | 'warn' | 'error';
	feature: string;
	message: string;
};

export type AppUpdateState = 'disabled' | 'idle' | 'checking' | 'available' | 'downloading' | 'downloaded' | 'not-available' | 'error' | 'installing';

export type AppUpdateStatus = {
	state: AppUpdateState;
	supported: boolean;
	installMode?: 'automatic' | 'manual';
	currentVersion: string;
	latestVersion?: string;
	releaseName?: string;
	releaseNotes?: string;
	message: string;
	progress: number;
	transferred?: number;
	total?: number;
	bytesPerSecond?: number;
	backupPath?: string;
	backupCreatedAt?: string;
};

export type BrowserAuthStatus = {
	configured: boolean;
	updated_at?: string;
	message: string;
};

export type SecretSettingStatus = {
	configured: boolean;
	masked?: string;
};

export type AppSettings = {
	notifications?: NotificationSettings;
	agent_runtime?: 'hermes' | 'codex' | 'eino';
	runtimes?: Record<string, { available: boolean; configured: boolean; version?: string; message?: string; }>;
	agent: {
        configuration_id?: string;
		available: boolean;
		configured: boolean;
		api_key_configured: boolean;
		version?: string;
		message?: string;
	};
	llm: {
		provider: string;
		base_url: string;
		model: string;
		api_mode: 'chat_completions' | 'responses' | 'anthropic_messages' | string;
		response_timeout_seconds: number;
		api_key: SecretSettingStatus;
	};
	llm_profiles: LLMProfile[];
	active_llm_profile_id: string;
	credentials: {
		tushare_token: SecretSettingStatus;
		ths_cookie: SecretSettingStatus;
		xueqiu_cookie: SecretSettingStatus;
		eastmoney_cookie: SecretSettingStatus;
	};
	review_automation: {
		profiles: ReviewAutomationProfile[];
	};
	updated_at?: string;
};

export type NotificationChannelSettings = {
	enabled: boolean;
	webhook: SecretSettingStatus;
	secret: SecretSettingStatus;
	keyword: string;
};

export type NotificationSettings = {
	feishu: NotificationChannelSettings;
	dingtalk: NotificationChannelSettings;
	events: { stock_research: boolean; portfolio_inspection: boolean; task_failed: boolean };
};

export type LLMProfile = {
	id: string;
	name: string;
	provider: string;
	base_url: string;
	model: string;
	api_mode: 'chat_completions' | 'responses' | 'codex_responses' | 'anthropic_messages' | string;
	api_key: SecretSettingStatus;
};

export type AgentSkillSetting = {
	name: string;
	description: string;
	category: string;
	enabled: boolean;
};

export type AgentMCPServerSetting = {
	name: string;
	enabled: boolean;
	transport: 'stdio' | 'http' | 'sse';
	command?: string;
	args?: string[];
	env?: Record<string, SecretSettingStatus>;
	url?: string;
	headers?: Record<string, SecretSettingStatus>;
	timeout?: number;
	connect_timeout?: number;
	supports_parallel_tool_calls?: boolean;
};

export type ReasoningCapability = {
 options: { value: string; label: string }[];
 default: string;
 source: string;
 note: string;
};

export type AgentSettings = {
 reasoning?: ReasoningCapability;
 reasoning_context?: string;
  reasoning_effort: 'none' | 'minimal' | 'low' | 'medium' | 'high' | 'xhigh' | 'max' | string;
  skills: AgentSkillSetting[];
  mcp_servers: AgentMCPServerSetting[];
};

export type AgentInstalledSkill = AgentSkillSetting & {
	source: string;
	path: string;
};

export type AgentSkillMarketEntry = {
	id: string;
	name: string;
	description: string;
	repository: string;
	path: string;
	category: string;
};

export type AgentSkillMarketSource = {
	id: string;
	name: string;
	region: string;
	url: string;
	description: string;
};

export type LLMConnectionTestResult = {
	ok: boolean;
	provider: string;
	model: string;
	api_mode: string;
	runtime: 'hermes' | 'codex' | 'eino' | string;
	latency_ms: number;
	response: string;
};

export type LLMModelOption = {
 reasoning?: ReasoningCapability;
	id: string;
	owned_by?: string;
	display_name?: string;
};

export type LLMModelsResult = {
	models: LLMModelOption[];
	source_url: string;
};

export type ReviewAutomationProfile = {
	id: string;
	source: 'wechat' | 'xueqiu' | 'taoguba' | string;
	name: string;
	base_url: string;
	credential: SecretSettingStatus;
	sync_hour: number;
	auto_analyze: boolean;
	enabled: boolean;
};

export type ResolveInput = {
  bridge?: BackendBridge;
  env?: Record<string, string | undefined>;
};

export type SourceHealth = {
  id: string;
  name: string;
  category: string;
  ok: boolean;
	enabled?: boolean;
	status?: 'healthy' | 'partial' | 'unhealthy' | 'unknown' | 'disabled';
  probe_summary?: string;
  message?: string;
  checked_at?: string;
};

export type SourceMeta = {
  source: string;
  source_url?: string;
  available_fields?: string[];
  fetched_at: string;
  latency_ms: number;
  stale: boolean;
  trade_date?: string;
  snapshot_id?: string;
  next_refresh_at?: string;
  fallback_reason?: string;
  carry_forward?: boolean;
};

export type Quote = {
 board_lot?: number;
 cny_conversion?: { rate: number; date: string };
 currency?: string;
 instrument_type?: 'stock' | 'etf';
 volume?: number;
 amount?: number;
  symbol: string;
  name: string;
  price: number;
  open: number;
  previous_close: number;
  high: number;
  low: number;
  change: number;
  change_percent: number;
  trade_time?: string;
  meta: SourceMeta;
};

export type KLine = {
  symbol: string;
  time: string;
  open: number;
  high: number;
  low: number;
  close: number;
  previous_close?: number;
  volume: number;
  amount: number;
  turnover_rate?: number;
  change_percent?: number;
  meta: SourceMeta;
};

export type MarketIndexSnapshot = {
	id: string;
	secid: string;
	code: string;
	name: string;
	region: string;
	market: string;
	currency: string;
	price: number;
	change: number;
	change_percent: number;
	trade_time?: string;
	status: string;
	meta: SourceMeta;
};

export type MarketIndexSeries = {
	index: MarketIndexSnapshot;
	lines: KLine[];
	meta: SourceMeta;
};

export type MarketIndustryMomentum = {
	code: string;
	name: string;
	change_percent: number;
	five_day_change_percent: number;
	twenty_day_change_percent: number;
	turnover_rate: number;
	rising_count: number;
	falling_count: number;
	main_net_inflow: number;
	leader_name?: string;
	leader_change_percent: number;
	score: number;
	meta: SourceMeta;
};

export type MarketFundFlow = {
	dimension: 'industry' | 'theme' | 'stock' | string;
	code: string;
	symbol?: string;
	name: string;
	price: number;
	change_percent: number;
	inflow: number;
	outflow: number;
	net_inflow: number;
	net_inflow_ratio: number;
	main_inflow: number;
	main_outflow: number;
	main_net_inflow: number;
	main_net_inflow_ratio: number;
	retail_inflow: number;
	retail_outflow: number;
	retail_net_inflow: number;
	retail_net_inflow_ratio: number;
	super_large_net_inflow: number;
	super_large_net_inflow_ratio: number;
	large_net_inflow: number;
	large_net_inflow_ratio: number;
	medium_net_inflow: number;
	medium_net_inflow_ratio: number;
	small_net_inflow: number;
	small_net_inflow_ratio: number;
	leader_symbol?: string;
	leader_name?: string;
	leader_price: number;
	leader_change_percent: number;
	leader_net_inflow_ratio: number;
	meta: SourceMeta;
};

// 资金流向：东方财富板块口径（概念/行业），主力净流入 = 超大单 + 大单。
export type SectorFlowRank = {
	code: string;
	name: string;
	change_percent: number;
	main_net_inflow: number;
	main_net_inflow_ratio: number;
	super_large_net_inflow: number;
	large_net_inflow: number;
	medium_net_inflow: number;
	small_net_inflow: number;
	five_day_main_net_inflow: number;
	five_day_main_net_inflow_ratio: number;
	ten_day_main_net_inflow: number;
	ten_day_main_net_inflow_ratio: number;
	meta: SourceMeta;
};

export type SectorFlowPoint = {
	time: string;
	main: number;
	super_large: number;
	large: number;
	medium: number;
	small: number;
};

export type SectorFlowSeries = {
	code: string;
	name: string;
	trade_date: string;
	points: SectorFlowPoint[];
	latest_main: number;
	meta: SourceMeta;
};

// 板块分时价格：东方财富分时行情（trends2），价格为板块指数点位，涨跌幅相对昨收。
export type SectorPricePoint = {
	time: string;
	price: number;
	average: number;
	change_percent: number;
};

export type SectorPriceSeries = {
	code: string;
	name: string;
	trade_date: string;
	pre_close: number;
	points: SectorPricePoint[];
	latest_change_percent: number;
	meta: SourceMeta;
};

// 题材库：开盘啦公开题材库的静态快照，按题材 → 细分 → 标的组织。
export type ThemeLibraryStock = {
	code: string;
	name: string;
	price: number;
	change_percent: number;
	is_limit_up: boolean;
	hot: number;
	tags?: string[];
	description?: string;
};

export type ThemeLibraryLiveQuote = {
	price: number;
	change_percent: number;
	trade_time?: string;
};

export type ThemeLibraryGroup = {
	source_id: string;
	name: string;
	parent_source_id?: string;
	parent_name?: string;
	path?: string[];
	change_percent: number;
	limit_up_count: number;
	stock_count: number;
	stocks: ThemeLibraryStock[];
};

export type ThemeLibraryTheme = {
	id?: number;
	source_id: string;
	name: string;
	description: string;
	introduction?: string;
	change_percent: number;
	stock_count: number;
	limit_up_count: number;
	rising_count: number;
	falling_count: number;
	flat_count: number;
	hot: number;
	group_count: number;
	relation_count: number;
	theme_updated_at: string;
	as_of: string;
	source_url: string;
	source_api_url?: string;
	groups?: ThemeLibraryGroup[];
};

export type ThemeLibraryMeta = {
	schema_version: number;
	source: string;
	source_name: string;
	source_url: string;
	api_url: string;
	source_updated_at: string;
	generated_at: string;
	selection: string;
};

export type ThemeLibraryStats = {
	themes: number;
	groups: number;
	relations: number;
	stocks: number;
};

export type ThemeLibraryLibrary = {
	available: boolean;
	message?: string;
	meta: ThemeLibraryMeta;
	stats: ThemeLibraryStats;
	total: number;
	items: ThemeLibraryTheme[];
};

export type MarketMarginPoint = {
	trade_date: string;
	financing_balance: number;
	securities_lending_balance: number;
	margin_balance: number;
	margin_balance_change: number;
	financing_buy_amount: number;
	financing_repay_amount: number;
	financing_net_buy_amount: number;
	securities_lending_sell_volume: number;
	securities_lending_repay_volume: number;
	meta: SourceMeta;
};
export type MarketFuturesPositionRow = {
	trade_date: string;
	long_position: number;
	long_change?: number | null;
	short_position: number;
	short_change?: number | null;
	net_position: number;
	settle_price?: number | null;
	index_close?: number | null;
	index_change?: number | null;
	basis?: number | null;
};

export type MarketFuturesPositionSeries = {
	variety: string;
	variety_name: string;
	contract_code: string;
	index_code: string;
	rows: MarketFuturesPositionRow[];
	meta: SourceMeta;
};

export type MarketFuturesMemberRank = {
	contract: string;
	rank: number;
	long_name: string;
	long_position: number;
	long_change?: number | null;
	short_name: string;
	short_position: number;
	short_change?: number | null;
};

export type MarketFuturesMembers = {
	contract_code: string;
	trade_date: string;
	members: MarketFuturesMemberRank[];
	meta: SourceMeta;
};

export type MarketFuturesConsensusVariety = {
	variety: string;
	trade_date: string;
	contract_count: number;
	long_position: number;
	short_position: number;
	net_short_position: number;
	net_long_position: number;
	long_change: number;
	short_change: number;
	net_short_change: number;
	net_long_change: number;
	citic_net_short_change: number;
	citic_net_long_change: number;
};

export type MarketFuturesConsensus = {
	trade_date: string;
	varieties: MarketFuturesConsensusVariety[];
	top20_net_short_position: number;
	top20_net_long_position: number;
	top20_net_short_change: number;
	top20_net_long_change: number;
	citic_net_short_change: number;
	citic_net_long_change: number;
	meta: SourceMeta;
};

export type MarketBillboardItem = {
	trade_date: string;
	symbol: string;
	name: string;
	close_price: number;
	change_percent: number;
	turnover_rate: number;
	reason: string;
	summary?: string;
	buy_amount: number;
	sell_amount: number;
	net_amount: number;
	institution_buyers: number;
	buy_seats: number;
	sell_seats: number;
	meta: SourceMeta;
};

export type MarketBillboardSeat = {
	direction: 'buy' | 'sell' | string;
	rank: number;
	name: string;
	buy_amount: number;
	buy_ratio: number;
	sell_amount: number;
	sell_ratio: number;
	net_amount: number;
	institution: boolean;
	source_label?: string;
	source?: string;
	label_confidence?: string;
	label_note?: string;
};

export type MarketBillboardDetail = {
	trade_date: string;
	symbol: string;
	reason: string;
	buy_seats: MarketBillboardSeat[];
	sell_seats: MarketBillboardSeat[];
	meta: SourceMeta;
};

export type MarketResearchItem = {
	kind: 'announcement' | 'stock' | 'industry' | string;
	id: string;
	symbol?: string;
	stock_name?: string;
	industry_code?: string;
	industry_name?: string;
	title: string;
	content?: string;
	organization?: string;
	researchers?: string;
	rating?: string;
	previous_rating?: string;
	rating_change?: string;
	target_low?: number;
	target_high?: number;
	eps?: number;
	pe?: number;
	category?: string;
	published_at: string;
	url: string;
	meta: SourceMeta;
};

export type MarketResearchDetail = {
	kind: string;
	id: string;
	title?: string;
	content: string;
	url?: string;
	meta: SourceMeta;
};

export type StockDirectoryEntry = {
	instrument_type?: 'stock' | 'etf';
	fund_type?: string;
	symbol: string;
	code: string;
	name: string;
};

export type StockDirectoryData = {
	warnings?: string[];
	stocks: StockDirectoryEntry[];
	total: number;
	source: string;
	updated_at: string;
	expires_at: string;
	stale: boolean;
};

export type HotStockRankSource = 'ths' | 'eastmoney';

export type HotStockRankEntry = {
	symbol: string;
	code: string;
	name: string;
	source_count: number;
	consensus_score: number;
	ranks: Partial<Record<HotStockRankSource, number>>;
};

export type HotStockRankSourceStatus = {
	id: HotStockRankSource;
	name: string;
	available: boolean;
	count: number;
	error?: string;
	fetched_at?: string;
};

export type HotStockRankData = {
	stocks: HotStockRankEntry[];
	sources: HotStockRankSourceStatus[];
	total: number;
	updated_at: string;
	expires_at: string;
	stale: boolean;
};

export type StockAIProfile = {
	primary_type: 'new_listing' | 'emotion_leader' | 'trend_capacity' | 'trend_growth' | 'range_watch' | 'weak_risk' | string;
	type_label: string;
	price_phase: string;
	market_role: string;
	tags: string[];
	confidence: number;
};

export type StockAITrend = {
	score: number;
	strength: string;
	phase: string;
	setup: string;
	latest_close: number;
	ma20: number;
	ma60: number;
	ma120: number;
	return_20d: number;
	return_60d: number;
	return_120d: number;
	range_position_60d: number;
	drawdown_from_high_120d: number;
	volume_ratio_5d_20d: number;
	atr_14_percent: number;
	support: number;
	resistance: number;
	invalidation: string;
	reasons: string[];
	history_days?: number;
	listing_return?: number;
	listing_high?: number;
	listing_low?: number;
	listing_range_position?: number;
	listing_drawdown?: number;
	average_turnover?: number;
	average_amount?: number;
	observed_volatility?: number;
};

export type StockAIDimensionScore = {
	key: string;
	label: string;
	score: number;
	weight: number;
	status: string;
	detail: string;
};

export type StockAIScorecard = {
	algorithm_version?: string;
	overall: number;
	opportunity_score?: number;
	risk_score?: number;
	data_coverage?: number;
	grade: string;
	direction: string;
	conviction: string;
	dimensions: StockAIDimensionScore[];
	positive_signals: string[];
	negative_signals: string[];
};

export type StockAITimeframe = {
	key: string;
	label: string;
	window: number;
	score: number;
	state: string;
	return_percent: number;
	moving_average: number;
	slope_percent: number;
	above_moving_average: boolean;
	support: number;
	resistance: number;
};

export type StockAIRelativeStrength = {
	available: boolean;
	benchmark_symbol?: string;
	benchmark_name?: string;
	stock_return_20d: number;
	stock_return_60d: number;
	benchmark_return_20d: number;
	benchmark_return_60d: number;
	excess_return_20d: number;
	excess_return_60d: number;
	score: number;
	state: string;
	detail: string;
};

export type StockAISignal = {
	key: string;
	label: string;
	tone: 'positive' | 'negative' | 'neutral' | string;
	strength: number;
	detail: string;
};

export type StockAIPriceLevel = {
	label: string;
	price: number;
	detail: string;
};

export type StockAINextDayScenario = {
	key: string;
	name: string;
	priority: string;
	trigger: string;
	confirmation: string;
	action: string;
	invalidation: string;
};

export type StockAINextDayPlan = {
	bias: string;
	score: number;
	expectation: string;
	expected_low: number;
	expected_high: number;
	levels: StockAIPriceLevel[];
	scenarios: StockAINextDayScenario[];
	pre_open_checks: string[];
	opening_checks: string[];
	intraday_checks: string[];
	close_checks: string[];
};

export type StockAIRiskControl = {
	level: string;
	score: number;
	entry_reference: number;
	stop_price: number;
	stop_percent: number;
	existing_position_stop_price?: number;
	existing_position_stop_percent?: number;
	take_profit_first: number;
	take_profit_second: number;
	risk_reward: number;
	suggested_position_min_percent: number;
	suggested_position_max_percent: number;
	single_trade_risk_percent: number;
	position_formula: string;
	risk_factors?: Array<{ key: string; label: string; points: number; detail: string }>;
	rules: string[];
};

export type StockAIShortTerm = {
	state: string;
	limit_up_count_20d: number;
	max_limit_streak_20d: number;
	exact_limit_up_data: boolean;
	latest_streak: number;
	latest_open_count: number;
	latest_turnover_rate: number;
	average_amount_20d: number;
	return_5d: number;
	return_10d: number;
	tradability: string;
	reasons: string[];
};

export type StockAITheme = {
	primary: string;
	business: string;
	hot_theme?: string;
	is_hot: boolean;
	concepts: string[];
	source: string;
	as_of?: string;
	evidence?: string[];
	route: 'short_term' | 'trend' | string;
	trend_score: number;
	trend_stage: string;
	active_days: number;
	max_streak: number;
	role: string;
	description: string;
	hot_score: number;
	confidence: string;
	business_theme?: string;
	confirmed_themes?: StockAIThemeTag[];
	speculative_themes?: StockAIThemeTag[];
	evidence_items?: StockAIThemeEvidence[];
	resonance: StockAIThemeResonance;
};

export type StockAIThemeTag = {
	name: string;
	layer: string;
	confidence: string;
	score: number;
	evidence_count: number;
	detail: string;
};

export type StockAIThemeEvidence = {
	theme: string;
	type: string;
	relation?: string;
	direction?: string;
	source: string;
	title: string;
	url?: string;
	published_at?: string;
	snippet?: string;
	strength: number;
	freshness: number;
};

export type StockAIThemeResonance = {
	available: boolean;
	score: number;
	state: string;
	detail: string;
	stock_momentum: number;
	relative_strength: number;
	breadth: number;
	limit_up_energy: number;
	persistence: number;
	leader_position: number;
	evidence_quality: number;
	capital_diffusion: number;
};

export type StockAIFundamental = {
	available: boolean;
	score: number;
	quality: string;
	sustainability?: string;
	sustainability_flags?: string[];
	currency?: string;
	report_date: string;
	report_name: string;
	revenue: number | null;
	revenue_yoy: number | null;
	net_profit: number | null;
	net_profit_yoy: number | null;
	recurring_net_profit_available?: boolean;
	recurring_net_profit?: number | null;
	recurring_net_profit_yoy?: number | null;
	non_recurring_profit?: number | null;
	non_recurring_profit_ratio?: number | null;
	eps: number | null;
	roe: number | null;
	gross_margin: number | null;
	debt_ratio: number | null;
	operating_cash_flow_per_share: number | null;
	summary: string;
	source: string;
};

export type StockAIResearch = {
	available: boolean;
	score: number;
	coverage: string;
	report_count: number;
	organization_count: number;
	latest_rating?: string;
	rating_changes?: string[];
	summary: string;
	reports: MarketResearchItem[];
};

export type StockAINewsAnalysis = {
	available: boolean;
	window_days: number;
	article_count: number;
	source_count: number;
	latest_at?: string;
	tone: '偏多' | '中性' | '偏空' | '信息不足' | string;
	summary: string;
	catalysts: string[];
	risks: string[];
	keywords: string[];
	articles: NewsItem[];
	analysis_source: 'hermes-ai' | 'local-rules' | string;
};

export type StockAIMarket = {
	trade_date: string;
	phase: string;
	score: number;
	confidence: string;
	source: string;
};

export type StockAIActionPriceZone = {
	label: string;
	price_low: number;
	price_high: number;
	price_text: string;
	reason: string;
	action: string;
};

export type StockAIShortTermDecisionStage = {
	label: string;
	status: string;
	summary: string;
	required: string[];
	avoid: string[];
};

export type StockAIShortTermDecisionScenario = {
	name: string;
	tone: 'positive' | 'neutral' | 'negative' | string;
	condition: string;
	action: string;
};

export type StockAIShortTermQuantitativePlan = {
	baseline_date: string;
	stock: {
		reference_close: number;
		limit_up_percent: number;
		auction_change_min: number;
		auction_change_max: number;
		auction_price_min: number;
		auction_price_max: number;
		auction_amount_min: number;
		auction_amount_max: number;
		opening_drawdown_max: number;
		opening_amount_min: number;
		relative_index_min: number;
	};
	benchmark: {
		symbol: string;
		name: string;
		reference_close: number;
		auction_change_min: number;
		opening_change_min: number;
		failure_change: number;
	};
	theme: {
		name: string;
		limit_up_count: number;
		board_count: number;
		max_streak: number;
		active_days: number;
		minimum_positive_peers: number;
		maximum_weak_peers: number;
		positive_threshold: number;
		weak_threshold: number;
		source: string;
	};
	peers: Array<{
		symbol: string;
		name: string;
		role: string;
		streak: number;
		change_percent: number;
		has_quote: boolean;
	}>;
	missing?: string[];
};

export type StockAIShortTermPlaybook = {
	positioning: string;
	sentiment_cycle: string;
	expected_pattern: string;
	overnight_conclusion: string;
	data_status: string;
	quantitative?: StockAIShortTermQuantitativePlan;
	auction: StockAIShortTermDecisionStage;
	opening: StockAIShortTermDecisionStage;
	participation_conditions: string[];
	hold_conditions: string[];
	exit_conditions: string[];
	veto_conditions: string[];
	scenarios: StockAIShortTermDecisionScenario[];
};

export type StockAIActionPlan = {
	decision_mode?: 'short_term' | 'non_short' | string;
	decision_label?: string;
	decision_confidence?: number;
	horizon?: string;
	rationale?: string;
	pricing_source?: 'hermes-ai' | 'local-rules' | 'not-applicable' | string;
	current_action: string;
	entry?: StockAIActionPriceZone;
	hold?: StockAIActionPriceZone;
	take_profit?: StockAIActionPriceZone;
	stop_loss?: StockAIActionPriceZone;
	short_term_playbook?: StockAIShortTermPlaybook;
	/** 兼容价格决策升级前的本地分析缓存。 */
	forbidden?: StockAIActionPriceZone;
	entry_conditions: string[];
	hold_conditions: string[];
	avoid_conditions: string[];
	invalidation: string;
	position_hint: string;
};

export type StockAIEvidence = {
	category: string;
	title: string;
	detail: string;
	source: string;
	as_of?: string;
};

export type StockAIDataQuality = {
	key: string;
	status: 'ready' | 'limited' | 'missing' | string;
	message: string;
};

export type StockAITrendPoint = {
	date: string;
	close: number;
	ma20?: number;
	ma60?: number;
	ma120?: number;
};

export type StockAIAnalysis = {
	instrument_type?: 'stock';
	analysis_id?: string;
	snapshot_id?: string;
	research_report?: ResearchReport;
	symbol: string;
	name: string;
	generated_at: string;
	quote: Quote;
	profile: StockAIProfile;
	conclusion: {
		headline: string;
		summary: string;
		action: string;
		best_path: string;
		main_risk: string;
		source: string;
	};
	trend: StockAITrend;
	short_term: StockAIShortTerm;
	theme: StockAITheme;
	fundamental?: StockAIFundamental;
	research?: StockAIResearch;
	stock_news?: StockAINewsAnalysis;
	theme_news?: StockAINewsAnalysis;
	market?: StockAIMarket;
	scorecard: StockAIScorecard;
	timeframes: StockAITimeframe[];
	relative_strength: StockAIRelativeStrength;
	signals: StockAISignal[];
	next_day: StockAINextDayPlan;
	risk_control: StockAIRiskControl;
	action_plan: StockAIActionPlan;
	risks: string[];
	evidence: StockAIEvidence[];
	data_quality: StockAIDataQuality[];
	chart: StockAITrendPoint[];
	ai: {
		status: 'ready' | 'rules' | 'unavailable' | 'error' | string;
		message?: string;
		model?: string;
	};
};

export type PortfolioTraderProfile = 'aggressive' | 'balanced' | 'steady';

export type PortfolioHolding = {
	symbol: string;
	name?: string;
	weight_percent: number;
	cost_price?: number;
};

export type PortfolioProfileRules = {
	id: PortfolioTraderProfile;
	label: string;
	description: string;
	max_single_percent: number;
	max_top_three_percent: number;
	minimum_cash_percent: number;
	max_high_risk_percent: number;
	max_stop_loss_risk_percent: number;
	preferred_short_term_max_percent: number;
};

export type PortfolioResearchRequest = {
	portfolio_plan_id?: string;
	portfolio_plan_name?: string;
 source_optimization_id?: string;
 trader_profile: PortfolioTraderProfile;
 holdings: PortfolioHolding[];
 horizon?: 'short' | 'swing' | 'medium';
 research_level?: 'standard' | 'deep';
 force_symbols?: string[];
};
export type PortfolioFact = { value: unknown; available: boolean; method: string; as_of?: string; limitation?: string };
export type PortfolioEvidenceRef = { report_id?: string; source_id?: string; fact?: string };
export type PortfolioScoreDimension = {
 key: string; label: string; score: number; weight: number; reason: string;
 adjustments: Array<{ risk_id: string; reason: string; points: number }>;
 evidence_refs: PortfolioEvidenceRef[]; limitations: string[];
};
export type PortfolioETFScoring = {
 rule_version: string; evaluated_at: string; base_risk_score: number; final_risk_score: number;
 diversification_bonus: number; premium_penalty: number; minimum_risk_level?: string;
 reversion_loss_percent?: number; reversion_coverage_percent: number;
 adjustments: Array<{
  symbol: string; weight_percent: number; diversification_bonus: number; diversification_reason: string;
  premium_percent?: number; premium_penalty: number; premium_eligible: boolean; premium_basis: string; premium_reason: string;
  observed_at?: string; iopv_at?: string; bonus_contribution: number; penalty_contribution: number;
  reversion_loss_percent?: number; evidence_refs: PortfolioEvidenceRef[];
 }>;
};
export type PortfolioHoldingResult = {
	holding: PortfolioHolding;
	status: 'queued' | 'running' | 'succeeded' | 'failed' | string;
 error?: string;
 completed_at?: string;
 analysis?: InstrumentAnalysis;
 analysis_id?: string;
 research_origin?: 'reused' | 'new' | 'shared_running';
 report_completed_at?: string;
 research_cutoff_at?: string;
 research_started_at?: string;
 research_duration_ms?: number;
 current_quote?: Quote;
 quote_status?: string;
 quote_message?: string;
};

export type PortfolioMetrics = {
	total_position_percent: number;
	cash_percent: number;
	coverage_percent: number;
	max_single_percent: number;
	top_three_percent: number;
	concentration_hhi: number;
	weighted_stock_score: number;
 stock_score_coverage_percent?: number;
	weighted_risk_score: number;
	stop_loss_risk_percent: number;
	stop_loss_coverage_percent?: number;
	ai_research_coverage_percent?: number;
	short_term_percent: number;
	new_listing_percent: number;
	high_risk_percent: number;
	health_score: number;
	health_score_available: boolean;
	risk_resilience_score: number;
	diversification_score: number;
	style_match_score: number;
	style_breaches: string[];
	theme_exposures: Array<{ theme: string; weight_percent: number; stock_count: number }>;
	high_correlations: Array<{ left_symbol: string; right_symbol: string; correlation: number }>;
	risk_contributions: Array<{ symbol: string; name: string; weight_percent: number; score: number; contribution_percent: number }>;
};

export type PortfolioAIReport = {
 contract_version?: string;
 adjustment_action_ids?: string[];
 actions?: Array<{ action_id: string; symbol: string; report_id: string; kind: string; condition_ids?: string[]; anchor_ids?: string[]; execution_prerequisites?: string[]; execution_status: string; text: string; confirmation: string; invalidation: string }>;
 etf_scoring?: PortfolioETFScoring;
 explanation_details?: Record<string, { evidence_refs?: PortfolioEvidenceRef[]; symbols?: string[] }>;
 total_score?: number;
 score_available?: boolean;
 dimensions?: PortfolioScoreDimension[];
 confidence_level?: string;
 confidence_reason?: string;
 risk_reason?: string;
 risk_groups?: Array<{ name: string; symbols: string[]; weight_percent: number; reason: string; evidence_refs: PortfolioEvidenceRef[] }>;
	health_score: number;
	risk_level: string;
	style_match: string;
	executive_summary: string;
	primary_risks: string[];
	concentration_findings: string[];
	holdings: Array<{
		action_id?: string;
		symbol: string;
		portfolio_role: string;
		risk_contribution: number;
		conclusion: string;
		action_priority: string;
		action: string;
		confirmation: string;
		invalidation: string;
	}>;
	adjustment_order: string[];
	scenarios: Array<{ name: string; condition: string; portfolio_action: string; action_ids?: string[] }>;
	next_checklist: string[];
	data_limitations: string[];
	standard_disclosures?: string[];
	confidence: number;
	source: string;
};

export type PortfolioInspectionReport = {
 evaluated_at?: string;
 request?: PortfolioResearchRequest;
 facts?: Record<string, PortfolioFact>;
 model?: string;
	id: string;
	prompt_version: string;
	algorithm_version?: string;
	profile: PortfolioProfileRules;
	holdings: PortfolioHoldingResult[];
	metrics: PortfolioMetrics;
	conclusion: PortfolioAIReport;
	generated_at: string;
};

export type PortfolioInspectionJob = {
 validation_issues?: Array<{ code: string; path: string; message: string }>;
 scoring_attempts?: number;
 schedule_id?: string;
 resumed_from?: string;
 resume_available?: boolean;
 reused_stocks?: number;
 new_stocks?: number;
 shared_stocks?: number;
 aggregation_started_at?: string;
 aggregation_duration_ms?: number;
	id: string;
	status: 'running' | 'succeeded' | 'partial' | 'failed' | 'interrupted' | string;
	stage: string;
	request: PortfolioResearchRequest;
	results: PortfolioHoldingResult[];
	completed_stocks: number;
	total_stocks: number;
	coverage_percent: number;
	current_symbols: string[];
	message: string;
	error?: string;
	started_at?: string;
	updated_at?: string;
	completed_at?: string;
	report_available: boolean;
	report?: PortfolioInspectionReport;
};

export type PortfolioExpectationConclusion = {
	headline: string;
	portfolio_bias: '有利' | '中性' | '承压' | string;
	core_conflict: string;
	review_exposure: Array<{
		symbol: string;
		alignment: '共振' | '部分共振' | '背离' | '无直接关联' | string;
		review_evidence: string[];
		structure_evidence: string[];
	}>;
	scenarios: Array<{
		key: 'strong' | 'base' | 'weak' | string;
		name: string;
		market_triggers: string[];
		portfolio_impact: string;
		total_position_response: string;
		holding_responses: Array<{ symbol: string; expected_behavior: string; action: string; confirmation: string; invalidation: string }>;
	}>;
	holdings: Array<{
		symbol: string;
		priority: string;
		opening_expectation: string;
		intraday_expectation: string;
		close_expectation: string;
		cost_context: string;
		before_trigger: string;
		positive_trigger: string;
		negative_trigger: string;
		invalidation: string;
	}>;
	timeline: { pre_open: string[]; opening_30m: string[]; intraday: string[]; close: string[] };
	risk_alerts: string[];
	data_limitations: string[];
	confidence: number;
	source: string;
};

export type PortfolioExpectationReport = {
	id: string;
	trade_date: string;
	prompt_version: string;
	profile: PortfolioProfileRules;
	holdings: PortfolioHoldingResult[];
	metrics: PortfolioMetrics;
	conclusion: PortfolioExpectationConclusion;
	generated_at: string;
};

export type PortfolioExpectationJob = {
	id: string;
	status: 'running' | 'succeeded' | 'partial' | 'failed' | 'interrupted' | string;
	stage: string;
	prompt_version: string;
	portfolio_hash: string;
	summary_hash: string;
	request: { summary_date: string; trader_profile: PortfolioTraderProfile; holdings: PortfolioHolding[]; force?: boolean };
	results: PortfolioHoldingResult[];
	completed_stocks: number;
	total_stocks: number;
	coverage_percent: number;
	current_symbols: string[];
	message: string;
	error?: string;
	started_at?: string;
	updated_at?: string;
	completed_at?: string;
	report_available: boolean;
	cached?: boolean;
	report?: PortfolioExpectationReport;
};

export type NewsItem = {
	id?: string;
	title: string;
	content?: string;
  url?: string;
  published_at?: string;
  tags?: string[];
	meta: SourceMeta;
};

export type BoardStock = {
	symbol: string;
	name: string;
	price: number;
	change: number;
	change_percent: number;
	volume: number;
	amount: number;
	total_market_cap: number;
	float_market_cap: number;
	main_net_inflow: number;
	limit_up_streak?: number;
	limit_up_days?: number;
	limit_up_count?: number;
	first_limit_time?: string;
	last_limit_time?: string;
	first_limit_date?: string;
	last_limit_date?: string;
	limit_regime?: '10cm' | '20cm' | '30cm' | string;
	rank_score?: number;
	rank_role?: string;
	meta: SourceMeta;
};

export type SectorMapNode = {
	id: string;
	name: string;
	description?: string;
	board_code?: string;
	board_name?: string;
	board_source?: string;
	change_percent: number;
	main_net_inflow: number;
	stocks: BoardStock[];
	stock_source?: string;
	match_status: 'matched' | 'unmatched' | string;
	matched_by?: string[];
	warnings?: string[];
	candidate_count?: number;
};

export type SectorMapGroup = {
	id: string;
	name: string;
	nodes: SectorMapNode[];
};

export type SectorMapTab = {
	id: string;
	name: string;
};

export type ThemeOverview = {
	aliases?: string[];
	leader_stocks?: BoardStock[];
	theme: string;
	name: string;
	change_percent: number;
	main_net_inflow: number;
	rising_nodes: number;
	falling_nodes: number;
	matched_nodes: number;
	total_nodes: number;
	top_node?: string;
	top_node_change_percent: number;
	trend_score?: number;
	daily_strength_score?: number;
	five_day_strength_score?: number;
	trend_stage?: '主升' | '扩散' | '发酵' | '分歧' | '退潮' | string;
	limit_up_count?: number;
	board_count?: number;
	previous_count?: number;
	active_days?: number;
	max_streak?: number;
	leaders?: string[];
	source?: string;
	source_rank?: number;
	daily_rank?: number;
	five_day_rank?: number;
	provider_rank?: number;
	source_strength?: number;
	industry_daily_score?: number;
	industry_five_day_score?: number;
	kaipanla_daily_score?: number;
	kaipanla_five_day_score?: number;
	trade_date?: string;
	snapshot_id?: string;
	carry_forward?: boolean;
	provisional?: boolean;
};

export type SectorMap = {
	theme: string;
	name: string;
	tabs: string[];
	theme_tabs?: SectorMapTab[];
	groups: SectorMapGroup[];
	meta: SourceMeta;
};

export type ThemeScreenSort = 'rank_score' | 'change_percent' | 'amount' | 'limit_up_streak';
export type ThemeScreenLane = 'all' | '10cm' | '20cm' | '30cm';

export type ThemeScreenPagination = {
	page: number;
	page_size: number;
	total: number;
	total_pages: number;
	has_more: boolean;
};

export type ThemeScreenData = {
	order?: string[];
	complete?: boolean;
	coverage?: string;
	source_snapshot_id?: string;
	map_revision?: string;
	map: SectorMap;
	pagination: ThemeScreenPagination;
	snapshot_id: string;
	sort: ThemeScreenSort;
};

export type LimitUpLadderStock = {
	symbol: string;
	name: string;
	price: number;
	change_percent: number;
	current_change_percent?: number;
	amount: number;
	float_market_cap: number;
	turnover_rate: number;
	streak: number;
	first_limit_time?: string;
	last_limit_time?: string;
	open_count: number;
	industry?: string;
	days: number;
	count: number;
	streak_label?: string;
	board_type?: string;
	is_st: boolean;
	limit_regime: '10cm' | '20cm' | '30cm' | string;
	raw_concepts: string[];
	primary_theme: string;
	secondary_themes: string[];
	theme_confidence: number;
	theme_evidence: string[];
	theme_leader_role?: string;
	theme_source?: string;
	source?: string;
};

export type LimitUpLadderLevel = {
	level: number;
	label: string;
	count: number;
	stocks: LimitUpLadderStock[];
};

export type LimitUpLadderDay = {
	trade_date: string;
	limit_up_count: number;
	board_count: number;
	first_board_count: number;
	max_streak: number;
	reopened_count: number;
	st_count: number;
	total_amount: number;
	levels: LimitUpLadderLevel[];
};

export type LimitUpAdvanceStep = {
	from_level: number;
	to_level: number;
	base: number;
	success: number;
	rate: number;
};

export type LimitUpIndustryHeat = {
	name: string;
	count: number;
	board_count: number;
	max_streak: number;
	heat: number;
};

export type LimitUpConceptHeat = {
	name: string;
	count: number;
	board_count: number;
	max_streak: number;
	previous_count: number;
	heat: number;
	leaders: string[];
};

export type LimitUpLadderData = {
	comparison_ready?: boolean;
	intraday?: MarketEmotionIntraday;
	session_status: string;
	current: LimitUpLadderDay;
	previous: LimitUpLadderDay;
	advance: LimitUpAdvanceStep[];
	industry_heat: LimitUpIndustryHeat[];
	concept_heat?: LimitUpConceptHeat[];
	concept_status?: 'ready' | 'degraded' | 'unavailable' | string;
	concept_error?: string;
	concept_meta?: SourceMeta;
	meta: SourceMeta;
};

export type MarketEmotionRaw = {
	limit_up_count: number;
	limit_down_count: number;
	broken_count: number;
	first_board_count: number;
	board_count: number;
	max_streak: number;
	reopened_count: number;
	final_break_rate: number;
	reopen_success_rate: number;
	previous_limit_up_return: number;
	previous_board_return: number;
	open_premium: number;
	core_return: number;
	advance_rate: number;
	theme_focus: number;
	leader_gap: number;
	ladder_continuity: number;
	high_sample_count: number;
	high_weak_count: number;
	high_kill: number;
	high_limit_down: number;
	high_average_return: number;
	high_down_rate: number;
	high_advance_rate: number;
	height_collapse: number;
	high_risk_score: number;
	mid_kill: number;
	low_kill: number;
	quote_coverage: number;
	limit_up_10cm: number;
	limit_up_20cm: number;
	limit_up_30cm: number;
	max_streak_10cm: number;
	max_streak_20cm: number;
	max_streak_30cm: number;
};

export type MarketEmotionPoint = {
	model_version: number;
	trade_date: string;
	emotion_score: number;
	phase: '冰点' | '启动/修复' | '发酵/主升' | '高潮' | '强分歧' | '退潮' | '混沌/过渡' | string;
	confidence: string;
	history_samples: number;
	raw: MarketEmotionRaw;
	scores: {
		heat: number;
		profit: number;
		structure: number;
		total: number;
	};
	source: string;
	updated_at: string;
};

export type MarketEmotionIntraday = {
	trade_date: string;
	base_trade_date?: string;
	session_status: string;
	status: string;
	breadth: string;
	summary: string;
	risk_score: number;
	confidence: string;
	metrics: {
		previous_max_streak: number;
		current_max_streak: number;
		height_collapse: number;
		high_levels: number[];
		high_sample_count: number;
		high_quote_count: number;
		high_average_return: number;
		high_down_count: number;
		high_down_rate: number;
		high_weak_count: number;
		high_weak_rate: number;
		high_severe_count: number;
		high_severe_rate: number;
		high_limit_down: number;
		high_advance_base: number;
		high_advance_count: number;
		high_advance_rate: number;
		limit_up_count: number;
		board_count: number;
		first_board_count: number;
	};
	updated_at: string;
	next_refresh_at: string;
	cache_ttl_seconds: number;
	stale: boolean;
};

export type MarketEmotionHistory = {
	points: MarketEmotionPoint[];
	latest?: MarketEmotionPoint;
	intraday?: MarketEmotionIntraday;
	intraday_error?: string;
	cache: {
		mode: string;
		cached_days: number;
		bootstrap_days: number;
		last_external_sync?: string;
		last_error?: string;
		updated_at?: string;
	};
};

export type MasteryTraderSummary = {
	id: string;
	name: string;
	document_count: number;
	character_count: number;
	reading_minutes: number;
	placeholder_count: number;
	tags?: string[];
	quote?: string;
	source_url: string;
};

export type MasterySnapshot = {
	traders: MasteryTraderSummary[];
	fetched_at: string;
	source_url: string;
	source_commit?: string;
	stale: boolean;
	knowledge_status: 'ready' | 'limited' | string;
	knowledge_message?: string;
};

export type MasteryDocument = {
	id: string;
	title: string;
	kind: 'deep_report' | 'study_notes' | 'article' | string;
	content: string;
	source_url: string;
	character_count: number;
	placeholder_count: number;
	tags?: string[];
};

export type MasteryTraderDetail = MasteryTraderSummary & {
	documents: MasteryDocument[];
};

export type StreamMessage = {
	type: 'quotes' | 'error';
	quotes?: Quote[];
  error?: string;
  fetched_at: string;
};

export type ReviewSource = {
	id: 'wechat' | 'xueqiu' | 'taoguba' | 'zsxq' | string;
	name: string;
	status: string;
	message: string;
	import_ready: boolean;
	sync_ready: boolean;
};

export type ReviewZsxqGroup = {
	id: string;
	name: string;
	type?: string;
	members?: number;
	owner?: string;
	readable: boolean;
	status: string;
	message: string;
};

// 知识星球设备授权会话。device_code 只在后端保存，页面拿不到。
export type ReviewZsxqAuthSession = {
	id: string;
	status: 'pending' | 'authorized' | 'denied' | 'expired' | 'failed';
	message: string;
	user_code: string;
	verification_url: string;
	created_at: string;
	expires_at: string;
};

export type ReviewAuthor = {
	id: string;
	source: string;
	name: string;
	post_count: number;
	latest_at: string;
};

export type ReviewAuthorDeleteResult = {
	author_id: string;
	author_name: string;
	source: string;
	posts_deleted: number;
	subscriptions_deleted: number;
	summary_cache_cleared: boolean;
};

export type ReviewPost = {
	id: string;
	source: string;
	external_id: string;
	author_id: string;
	author_name: string;
	title: string;
	digest: string;
	content_text: string;
	cover_url?: string;
	original_url: string;
	published_at: string;
	fetched_at: string;
	related_stocks: string[];
	related_themes: string[];
	read: boolean;
	favorite: boolean;
	ai_summary?: string;
	ai_key_points: string[];
	ai_outlook?: string;
	ai_analyzed_at?: string;
	ai_error?: string;
};

export type ReviewSubscription = {
	id: string;
	source: string;
	name: string;
	homepage_url: string;
	external_id?: string;
	config_id?: string;
	enabled: boolean;
	last_sync_at?: string;
	next_sync_at?: string;
	last_status: string;
	last_error?: string;
	created_at: string;
};

export type ReviewSyncResult = {
	subscription_id: string;
	found: number;
	imported: number;
	analyzed: number;
	error?: string;
};

export type ReviewDailyConsensus = {
	topic: string;
	conclusion: string;
	support_count: number;
	authors: string[];
	evidence: string[];
};

export type ReviewDailyDisagreement = {
	topic: string;
	views: string[];
	authors: string[];
	positions: Array<{
		author: string;
		stance: string;
		view: string;
		evidence: string;
	}>;
};

export type ReviewDailyStockView = {
	name: string;
	symbol?: string;
	logic: string;
	support_count: number;
	authors: string[];
	evidence: string[];
	trigger?: string;
	invalidation?: string;
	risk?: string;
};

export type ReviewDailySummarySource = {
	post_id?: string;
	author: string;
	title: string;
	source: string;
	url?: string;
	published_at?: string;
};

export type ReviewDailyAuthorView = {
	author: string;
	source: string;
	article_count: number;
	available_article_count: number;
	time_range: string;
	core_view: string;
	market_interpretation: string;
	view_evolution: string[];
	themes: string[];
	today_surprises: ReviewDailyStockView[];
	tomorrow_focus: ReviewDailyStockView[];
	tomorrow_outlook: string;
	catalysts: string[];
	risks: string[];
	confidence: string;
	evidence: string[];
	sources: ReviewDailySummarySource[];
};

export type ReviewDailyUSMarket = {
	captured_at?: string;
	as_of?: string;
	indexes: Array<{
		id: string;
		name: string;
		price: number;
		change_percent: number;
		trade_time?: string;
		status?: string;
		source?: string;
	}>;
	leading_sectors: Array<{
		proxy_symbol: string;
		name: string;
		price: number;
		change_percent: number;
		trade_time?: string;
		source?: string;
	}>;
	lagging_sectors: Array<{
		proxy_symbol: string;
		name: string;
		price: number;
		change_percent: number;
		trade_time?: string;
		source?: string;
	}>;
	data_quality: string[];
};

export type ReviewDailySummary = {
	trade_date: string;
	generated_at: string;
	prompt_version: string;
	window_start: string;
	window_end: string;
	freshness_rule: string;
	article_count: number;
	author_count: number;
	authors: string[];
	sources: ReviewDailySummarySource[];
	author_views: ReviewDailyAuthorView[];
	executive_summary: string;
	market_regime: string;
	market_analysis: string;
	us_market_summary?: string;
	us_market?: ReviewDailyUSMarket;
	market_framework: {
		cycle: string;
		capital_pricing: string;
		direction_competition: string;
		trading_method: string;
	};
	consensus: ReviewDailyConsensus[];
	disagreements: ReviewDailyDisagreement[];
	scenarios: Array<{
		key: 'base' | 'strong' | 'weak';
		name: string;
		summary: string;
		trigger: string;
		confirmation: string;
		invalidation: string;
		focus: string[];
	}>;
	directions: Array<{
		name: string;
		stance: string;
		summary: string;
		supporting_authors: string[];
		opposing_authors: string[];
		stocks: string[];
		trigger: string;
		invalidation: string;
		risks: string[];
	}>;
	today_surprises: ReviewDailyStockView[];
	tomorrow_focus: ReviewDailyStockView[];
	tomorrow_outlook: string;
	tomorrow_outlook_degraded?: boolean;
	tomorrow_playbook: {
		pre_open: string[];
		opening: string[];
		intraday: string[];
		close: string[];
	};
	catalysts: string[];
	risks: string[];
	verification_checklist: string[];
	limitations: string[];
	partial?: boolean;
	generation_errors?: string[];
};

export type ReviewDailySummaryHistoryItem = Pick<ReviewDailySummary, 'trade_date' | 'article_count' | 'author_count' | 'generated_at'>;

export type ReviewDailySummaryJob = {
	trade_date: string;
	window_start?: string;
	window_end?: string;
	freshness_rule?: string;
	status: 'idle' | 'running' | 'succeeded' | 'partial' | 'failed';
	stage: 'idle' | 'preparing' | 'authors' | 'finalizing' | 'completed' | 'partial' | 'failed' | 'interrupted';
	completed_authors: number;
	total_authors: number;
	article_count: number;
	message: string;
	error?: string;
	started_at?: string;
	updated_at?: string;
	completed_at?: string;
	summary_available: boolean;
};

export type ReviewDailySummaryWindow = {
	trade_date: string;
	window_start: string;
	window_end: string;
	freshness_rule: string;
};

export type ReviewDailyValidationSnapshot = {
	captured_at: string;
	trade_date: string;
	indexes: Array<{ id: string; name: string; change_percent: number; trade_date?: string; source?: string }>;
	emotion?: {
		phase: string;
		emotion_score: number;
		heat: number;
		profit: number;
		structure: number;
		limit_up_count: number;
		limit_down_count: number;
		broken_count: number;
		first_board_count: number;
		board_count: number;
		max_streak: number;
		previous_limit_up_return: number;
		final_break_rate: number;
		advance_rate: number;
		high_average_return: number;
		high_advance_rate: number;
		height_collapse: number;
		high_risk_score: number;
		quote_coverage: number;
		confidence?: string;
	};
	intraday?: {
		trade_date?: string;
		status: string;
		breadth: string;
		risk_score: number;
		current_max_streak: number;
		height_collapse: number;
		high_average_return: number;
		high_down_rate: number;
		high_advance_rate: number;
		limit_up_count: number;
		board_count: number;
		first_board_count: number;
		confidence?: string;
	};
	themes: Array<{ name: string; change_percent: number; net_inflow: number; rising_count: number; falling_count: number; limit_up_count: number; max_streak: number; trend_score: number; stage?: string; leaders?: string[]; source?: string }>;
	industries: Array<{ name: string; change_percent: number; net_inflow: number; rising_count: number; falling_count: number; score: number; leader_name?: string }>;
	flows: Array<{ dimension: string; name: string; change_percent: number; net_inflow: number; main_net_inflow: number; leader_name?: string }>;
	limit_up: { current_trade_date: string; previous_trade_date: string; current_count: number; previous_count: number; current_board_count: number; previous_board_count: number; current_max_streak: number; previous_max_streak: number; concepts?: Array<{ name: string; limit_up_count: number; max_streak: number; trend_score: number; leaders?: string[] }> };
	stocks: Array<{ name: string; symbol: string; open: number; high: number; low: number; price: number; previous_close: number; change_percent: number; trade_date?: string; limit_up_streak?: number; source?: string; matched: boolean; match_note?: string }>;
	data_quality: string[];
};

export type ReviewDailyValidation = {
	summary_date: string;
	verification_date: string;
	generated_at: string;
	prompt_version: string;
	summary_hash: string;
	status: string;
	ai_status: string;
	ai_message?: string;
	score: number;
	coverage: number;
	correct_count: number;
	partial_count: number;
	wrong_count: number;
	unverified_count: number;
	headline: string;
	actual_scenario: string;
	market: { expected_regime: string; actual_phase: string; verdict: string; summary: string; evidence: string[] };
	scenario: { expected_key: string; expected_name: string; actual_key: string; actual_name: string; verdict: string; summary: string };
	directions: Array<{ name: string; verdict: string; score: number; rank?: number; actual_change?: number; evidence: string[] }>;
	stocks: Array<{ name: string; symbol?: string; verdict: string; actual_change?: number; open_change?: number; intraday_high?: number; intraday_low?: number; trigger_hit?: string; invalidation_hit?: string; summary: string; evidence: string[] }>;
	checklist: Array<{ text: string; verdict: string; evidence: string[] }>;
	realized_risks: string[];
	lessons: string[];
	data_quality: string[];
	snapshot: ReviewDailyValidationSnapshot;
};

export type ReviewDailyValidationJob = {
	summary_date: string;
	verification_date?: string;
	status: 'idle' | 'running' | 'succeeded' | 'failed' | string;
	stage: 'idle' | 'collecting' | 'evaluating' | 'explaining' | 'completed' | 'failed' | string;
	message: string;
	error?: string;
	started_at?: string;
	updated_at?: string;
	completed_at?: string;
	result_available: boolean;
	ready_at?: string;
	can_start?: boolean;
};

export async function resolveBackendConfig(input: ResolveInput = {}): Promise<BackendConfig> {
  const bridge = input.bridge ?? globalThis.window?.aStock;
  const bridged = await bridge?.getBackendConfig().catch(() => undefined);
  if (bridged?.backendUrl) {
    return normalizeConfig(bridged);
  }

  const env = input.env ?? import.meta.env;
  return normalizeConfig({
    backendUrl: env.VITE_A_STOCK_BACKEND_URL || 'http://127.0.0.1:20081',
    token: env.VITE_A_STOCK_TOKEN || '',
  });
}

export function buildStreamUrl(config: BackendConfig, symbols: string[], intervalMS: number): string {
  const url = new URL('/api/v1/ws/stream', config.backendUrl);
  url.protocol = url.protocol === 'https:' ? 'wss:' : 'ws:';
  url.searchParams.set('symbols', symbols.join(','));
  url.searchParams.set('interval_ms', String(intervalMS));
  if (config.token) {
    url.searchParams.set('token', config.token);
  }
  return url.toString();
}

export class BackendRequestError extends Error {
	constructor(message: string, public status: number, public code?: string) {
		super(message);
		this.name = 'BackendRequestError';
	}
}

export async function requestJSON<T>(config: BackendConfig, path: string, init: RequestInit = {}): Promise<T> {
	const headers = new Headers(init.headers);
	if (config.token) headers.set('Authorization', `Bearer ${config.token}`);
	const requestID = createRuntimeRequestID();
	headers.set('X-Request-ID', requestID);
	const requestURL = new URL(path, config.backendUrl);
	let response: Response;
	try {
		response = await fetch(requestURL, { ...init, headers });
	} catch (error) {
		if (!init.signal?.aborted) logRuntimeEvent('error', runtimeFeatureForPath(requestURL.pathname), {
			event: 'network_failure', request_id: requestID, method: init.method || 'GET', path: requestURL.pathname, error: runtimeErrorDetails(error),
		});
		throw error;
	}
  if (!response.ok) {
		const responseRequestID = response.headers.get('X-Request-ID') || requestID;
		logRuntimeEvent('warn', runtimeFeatureForPath(requestURL.pathname), {
			event: 'http_failure', request_id: responseRequestID, method: init.method || 'GET', path: requestURL.pathname, status: response.status,
		});
    const text = await response.text();
		let message = text;
		let code: string | undefined;
		try {
			const details = JSON.parse(text) as { error?: string; code?: string };
			message = details.error || text;
			code = details.code;
		} catch {
			// Keep plain-text upstream errors readable.
		}
		throw new BackendRequestError(message || `HTTP ${response.status}`, response.status, code);
  }
	if (response.status === 204) return undefined as T;
	return response.json() as Promise<T>;
}

function createRuntimeRequestID() {
	if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') return crypto.randomUUID();
	return `renderer-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 10)}`;
}

function normalizeConfig(config: BackendConfig): BackendConfig {
  return {
    backendUrl: config.backendUrl.replace(/\/+$/, ''),
    token: config.token || '',
  };
}

export type PortfolioOptimizationAllocation = {
 symbol: string; min_weight: number; max_weight: number; preferred_weight: number;
 reason: string; funding_reason: string; suitable_for_increase: boolean; suitability_reason: string;
 confirmation_ids: string[]; invalidation_ids: string[]; evidence_refs: PortfolioEvidenceRef[];
 investment?: {role:string;action:'allocate'|'hold'|'wait'|'reduce';horizon:string;business:string;growth:string;valuation:string;timing:string;portfolio_fit:string;risk:string;exit:string;opportunity_cost:string;prior_opinion:string;period_suitability:string};
 allocation_conditions?: Array<{kind:'entry'|'exit';text:string;verification:string;status:'pending';anchor_id?:string;operator?:string;threshold?:number;evidence_refs:PortfolioEvidenceRef[]}>;
};
export type PortfolioOptimizationChecks = {
 valid: boolean; total_position_percent: number; cash_percent: number; sold_percent: number;
 bought_percent: number; retained_percent: number; replacement_ratio_percent: number;
 maximum_replacement_ratio_percent: number; change_budget_mode: string; errors: string[];
};
export type PortfolioOptimizationPlan = {
 rejection_reasons?: string[];
 risk_checks?: Array<{name:string;symbols?:string[];before_percent:number;after_percent:number;limit_percent?:number;hard:boolean;passed:boolean;basis:string}>;
 allocation_search?: { method:string; evaluated_allocations:number; profitable_weight_percent:number; deducted_loss_weight_percent:number; volatility_proxy_percent:number };
 name: string; status: string; target: PortfolioHolding[]; checks: PortfolioOptimizationChecks;
 trade_sold_percent?: number; trade_bought_percent?: number; funding?: Array<{from_symbol:string;to_symbol:string;weight_percent:number}>;
 allocations: PortfolioOptimizationAllocation[];
 improvements: Array<{ issue: string; metric: string; before: number; after: number;kind?:string;from_symbol?:string;to_symbol?:string;weight_percent?:number;reason?:string;tradeoff?:string;evidence_refs?:PortfolioEvidenceRef[] }>;
 original_comparison: PortfolioInspectionReport; target_comparison: PortfolioInspectionReport;
 assessment?: { accepted: boolean; preferred_configuration?: 'a'|'b'|'neither'; reason: string; original_issue: string; tradeoffs: string[]; residual_risks: string[]; evidence_refs: PortfolioEvidenceRef[];investment_comparisons?:Array<{preferred_symbol:string;other_symbol:string;dimension:string;reason:string;tradeoff:string;evidence_refs:PortfolioEvidenceRef[]}> };
 assessment_order: string; error?: string;
};
export type PortfolioOptimizationJob = {
 result_status?: {viewable:boolean;applicable:boolean;reasons:string[]};
 execution_duration_ms?:number;
 checkpoint_progress?: {saved_stocks:number;total_stocks:number;pending_parts:number;saved_review_blocks:number;reviewed_configurations:number};
 id: string; source_id: string; root_source_id: string; baseline: PortfolioHolding[];
 baseline_fingerprint: string; fingerprint: string; version: string; source_report: PortfolioInspectionReport;
 status: string; stage: string; message: string; error?: string; resume_available: boolean;
 started_at: string; updated_at: string; completed_at?: string; snapshot_at?: string;
 latest_trade_date?: string; union_facts?: Record<string,PortfolioFact>; model?: string; model_duration_ms: number;
 model_prompt_bytes?: number; model_prompt_version?: string; model_stage_duration_ms?: Record<string,number>;
 reused_stocks: number; new_stocks: number; outcome?: string; outcome_reason?: string; selected_plan?: number;
 completed_research?: number; total_research?: number;
 portfolio_needs?:string[];
 revision_count?:number;
 proposal?: {range_adjustments?:Array<{symbol:string;min_weight:number;max_weight:number;reason:string}>;range_bound_corrections?:string[]};
 revision_history?: Array<{round:number;name:string;target:PortfolioHolding[];conclusion:PortfolioInspectionReport['conclusion'];assessment?:PortfolioOptimizationPlan['assessment'];checks:PortfolioOptimizationChecks;error:string}>;
 model_progress?: {elapsed_ms:number; text_bytes:number; reasoning_bytes:number; retry_count:number; event?:string};
 model_attempts?: Array<{stage:string; round?:number; duration_ms:number; prompt_bytes:number; response_bytes:number; budget_ms?:number; prompt_version?:string; error?:string; progress:{elapsed_ms:number; text_bytes:number; reasoning_bytes:number; retry_count:number}}>;
 screening_audit?: {checked:number;qualified:number;retained:number;diverse:number;check_limit:number;budget_ms:number;duration_ms:number;stop_reason:string;records?:Array<{symbol:string;name:string;industry:string;qualified:boolean;reason:string}>};
 candidates: Array<{ symbol: string; name: string; source: string; reason: string; selected: boolean; industry_group?:string;portfolio_fit_bonus?:number;portfolio_fit_reason?:string; screening?: {
  qualified: boolean; score: number; industry: { name: string; reason: string; five_day_percent: number; twenty_day_percent: number };
  completed_session: string; recent_return_percent?: number; return_sessions: number; growth_kind?: string;
  revenue_yoy?: number; previous_revenue_yoy?: number; financial_reports?: string[]; financial_method: string;
  deducted_profit_share?:number; profit_quality_bonus?:number;
  valuation_reason?:string; valuation?:{symbol:string;pe_ttm?:number;pb?:number;trade_time:string;meta:{source:string}};
  reasons: string[];
 } }>;

 eligibility: Array<{ symbol: string; can_increase: boolean; locked: boolean; conditional: boolean; reason: string; trade_date: string; quote_trade_date?: string; liquidity_trade_date?: string; liquidity_source?: string; missing_fields?: string[]; volume?: number; amount?: number }>;
 results: PortfolioHoldingResult[]; plans: PortfolioOptimizationPlan[]; limitations: string[];
};

export type ETFProfile = StockDirectoryEntry & {
 full_name: string; asset_class: 'equity' | 'bond' | 'commodity' | 'money' | 'unknown'; cross_border: boolean;
 manager: string; benchmark: string; tracking_target: string; investment_scope: string; strategy: string;
 risk_description: string; distribution: string; management_fee: string; custody_fee: string;
 size: string; shares: string; inception: string; price_precision: number; meta: SourceMeta;
};
export type ETFNAVPoint = { date: string; value: number; distribution?: string };
export type ETFHoldings = { symbol: string; asset_type: string; report_date: string; scope: string; items: Array<{code:string; symbol?:string; name:string; weight_percent:number}>; disclosed_weight_percent:number; meta: SourceMeta };
export type ETFAnnouncement = { id:string; symbol:string; title:string; published_at:string; url:string; content?:string; content_status:string; meta:SourceMeta };
export type ETFExecution = { session_status?: string; observation_premium_percent?: number | null; observation_basis?: string; snapshot:{ symbol:string; price:number|null; bid:number|null; ask:number|null; bid_units:number|null; ask_units:number|null; quote_at:string; iopv:number|null; iopv_at:string; quote_status:string; raw_status:string; meta:SourceMeta }; spread_percent:number|null; premium_percent:number|null; comparable:boolean; limitations:string[]; trading_rule:string; subscription_status:string };
export type ETFDirectionFacts = {
 classification: { primary: {key:string;label:string}; tags:Array<{key:string;label:string}>; focus:string; basis:string; status:string; sector?:string; queries:string[]; match_terms:string[]; research_focus:string[] };
 technical?: {symbol:string;name:string;relationship:'tracking_index'|'sector_reference'|'etf_price_proxy';as_of:string;trend:string;metrics:ETFFacts['metrics'];bars:KLine[];limitations:string[]};
 news:Array<{source_id:string;item:NewsItem;matched_terms:string[];relevance:string}>;
 news_coverage:{status:string;from:string;to:string;queries:string[];failed_queries:string[];count:number};limitations:string[];
};
export type ETFFacts = {
 direction?: ETFDirectionFacts;
 holdings?: ETFHoldings[]; announcements?: ETFAnnouncement[]; execution?: ETFExecution;
 actions?: {symbol: string; items: Array<{kind:string;date:string;value:number;price_effective_date?:string}>;meta:SourceMeta};
 trend_bars?: KLine[];
 underlying?: Array<{holding: ETFHoldings['items'][number];holding_report_date:string;financials?:Array<{symbol:string;report_date:string;published_at?:string;fields:Record<string,number>;meta:SourceMeta}> | null;valuation?:{pe_ttm?:number;pb?:number;trade_time:string}}>;

 profile: ETFProfile;
 net_values: { symbol: string; points: ETFNAVPoint[]; income_per_ten_thousand?: ETFNAVPoint[]; seven_day_annualized?: ETFNAVPoint[]; meta: SourceMeta };
 metrics: Array<{ label: string; value: number | null; unit: string; as_of: string; method: string }>;
 peers: Array<{ profile: ETFProfile; quote?: Quote }>; peer_scope: string; price_basis: string;
 limitations: string[]; execution_blockers: string[]; bars: KLine[]; benchmark_symbol?: string; benchmark_bars?: KLine[];
};
export type ETFAnalysis = Pick<StockAIAnalysis, 'analysis_id' | 'snapshot_id' | 'research_report' | 'symbol' | 'name' | 'generated_at' | 'quote' | 'conclusion' | 'risks' | 'ai'> & { instrument_type: 'etf'; etf: ETFFacts };
export type InstrumentAnalysis = StockAIAnalysis | ETFAnalysis;
