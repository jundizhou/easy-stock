import {
	Activity,
	BarChart3,
	Bot,
	BookOpen,
	BrainCircuit,
	CheckCircle2,
	ChevronDown,
	ChevronRight,
	Clock3,
	Compass,
	Database,
	ExternalLink,
	Flame,
	Gauge,
	Globe,
	History,
	LayoutDashboard,
	LoaderCircle,
	Moon,
	PanelLeftClose,
	PanelLeftOpen,
	Radio,
	RefreshCw,
	Radar,
	Search,
	Server,
	Settings,
	ShieldAlert,
	ShieldCheck,
	Sun,
	Target,
	Wifi,
	WalletCards,
} from 'lucide-react';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { sourceSummaryLabel, sourceHealthSummary, sourceStatusLabel } from './lib/source-health';
import {
	BackendConfig,
	KLine,
	Quote,
	SectorMap,
	SourceHealth,
	StreamMessage,
	ThemeOverview,
	StockAIAnalysis,
	InstrumentAnalysis,
	ThemeScreenLane,
	ThemeScreenPagination,
	ThemeScreenSort,
	buildStreamUrl,
	requestJSON,
	resolveBackendConfig,
} from './lib/backend';
import {
	QuoteLookup,
	StockRole,
	ThemeStrengthWindow,
	ThemeStock,
	buildThemeStocks,
	calculateThemeEmotion,
	rankThemeOverviews,
	themeStrengthScore,
} from './lib/short-term';
import { LimitUpWorkspace } from './components/LimitUpWorkspace';
import { ReviewDiary } from './components/ReviewDiary';
import { MonitorWorkspace } from './components/MonitorWorkspace';
import { MonitorAlertToast } from './components/MonitorAlertToast';
import { SettingsDrawer } from './components/SettingsDrawer';
import { SidebarUpdateNotice } from './components/SidebarUpdateNotice';
import { AIChatWorkspace } from './components/AIChatWorkspace';
import { MarketOverviewWorkspace } from './components/MarketOverviewWorkspace';
import { TradingMasteryDialog } from './components/TradingMasteryDialog';
import { StockAIAnalysisWorkspace, StockAIWorkspaceMode } from './components/StockAIAnalysisWorkspace';
import { PortfolioInspectionWorkspace } from './components/PortfolioInspectionWorkspace';
import { TokenUsageWorkspace } from './components/TokenUsageWorkspace';
import { TraderModelsWorkspace } from './components/TraderModelsWorkspace';
import { logRuntimeEvent } from './lib/runtime-log';
import { useTheme } from './lib/theme';
import { installTableTools } from './lib/table-tools';
import { bindStockMenu, installStockMenu, type StockMenuTarget } from './lib/stock-menu';
import { ConfirmDialogHost } from './components/ConfirmDialog';
import { addMonitorWatch, fetchMonitorWatchlist, removeMonitorWatch } from './lib/monitor';
import { useLimitUpWorkspace } from './lib/use-limit-up-workspace';
import { useThemeOverview } from './lib/use-theme-overview';
import { useThemeConstituents, sameTheme } from './lib/use-theme-constituents';
import { useThemeKLines } from './lib/use-theme-klines';
import { ThemeIndexPanel } from './components/ThemeIndexPanel';
import { CockpitWorkspace } from './components/CockpitWorkspace';
import { useLLMSetupRequired } from './lib/llm-setup';
import { openOfficialWebsite } from './lib/official-website';

type LoadState = 'idle' | 'loading' | 'ready' | 'error';
type WorkspaceMode = 'cockpit' | 'themes' | 'limit-up' | 'reviews' | 'stock-ai' | 'portfolio-inspection' | 'trader-models' | 'monitor' | 'ai' | 'market' | 'token-usage';
type WorkspaceTarget = WorkspaceMode | 'mastery';

// 顶部栏标题图标按页面语义区分：每个工作台用自己的图标与色调，替代原来所有页面一样的应用 LOGO。
const workspaceTopbarMarks: Record<WorkspaceMode, { tone: 'blue' | 'green' | 'red' | 'amber' | 'purple'; icon: React.ReactNode }> = {
	cockpit: { tone: 'blue', icon: <Target size={21} aria-hidden="true" /> },
	themes: { tone: 'blue', icon: <LayoutDashboard size={21} aria-hidden="true" /> },
	'limit-up': { tone: 'red', icon: <Flame size={21} aria-hidden="true" /> },
	reviews: { tone: 'amber', icon: <BookOpen size={21} aria-hidden="true" /> },
	'stock-ai': { tone: 'purple', icon: <BrainCircuit size={21} aria-hidden="true" /> },
	'portfolio-inspection': { tone: 'green', icon: <WalletCards size={21} aria-hidden="true" /> },
	'trader-models': { tone: 'purple', icon: <Compass size={21} aria-hidden="true" /> },
	market: { tone: 'blue', icon: <BarChart3 size={21} aria-hidden="true" /> },
	ai: { tone: 'blue', icon: <Bot size={21} aria-hidden="true" /> },
	'token-usage': { tone: 'amber', icon: <Gauge size={21} aria-hidden="true" /> },
	monitor: { tone: 'blue', icon: <Radar size={21} aria-hidden="true" /> },
};

const emptyStockPagination = (): ThemeScreenPagination => ({
	page: 1,
	page_size: 20,
	total: 0,
	total_pages: 0,
	has_more: false,
});

const SIDEBAR_MODE_KEY = 'easy-stock.sidebar-mode.v2';

function loadInitialSidebarPinned(): boolean {
	try {
		return window.localStorage.getItem(SIDEBAR_MODE_KEY) === 'pinned';
	} catch {
		return false;
	}
}

function loadInitialSidebarExpanded(): boolean {
	return typeof window === 'undefined' || window.innerWidth >= 1024;
}

export function App() {
	const { theme, toggleTheme } = useTheme();
	const [workspaceMode, setWorkspaceMode] = useState<WorkspaceMode>(() => {
		if (window.location.hash === '#cockpit' || window.location.hash === '') return 'cockpit';
		if (window.location.hash === '#themes') return 'themes';
		if (window.location.hash === '#limit-up') return 'limit-up';
		if (window.location.hash === '#mastery') return 'limit-up';
		if (window.location.hash === '#reviews') return 'reviews';
		if (window.location.hash === '#stock-ai') return 'stock-ai';
		if (window.location.hash === '#portfolio-inspection') return 'portfolio-inspection';
		if (window.location.hash.startsWith('#trader-models')) return 'trader-models';
		if (window.location.hash.startsWith('#monitor')) return 'monitor';
		if (window.location.hash === '#ai') return 'ai';
		if (window.location.hash.startsWith('#market')) return 'market';
		if (/^#sector-flow(?:[?&]|$)/.test(window.location.hash)) return 'market';
		if (window.location.hash === '#token-usage') return 'token-usage';
		return 'cockpit';
	});
	const [sidebarPinned, setSidebarPinned] = useState<boolean>(() => loadInitialSidebarPinned());
	const [sidebarExpanded, setSidebarExpanded] = useState<boolean>(() => loadInitialSidebarExpanded());
	const [sidebarPeeked, setSidebarPeeked] = useState(false);
	const peekOpenTimerRef = useRef<number | null>(null);
	const peekCloseTimerRef = useRef<number | null>(null);
	const suppressPeekUntilLeaveRef = useRef(false);

	const clearPeekTimers = useCallback(() => {
		if (peekOpenTimerRef.current !== null) {
			window.clearTimeout(peekOpenTimerRef.current);
			peekOpenTimerRef.current = null;
		}
		if (peekCloseTimerRef.current !== null) {
			window.clearTimeout(peekCloseTimerRef.current);
			peekCloseTimerRef.current = null;
		}
	}, []);

	const dismissSidebarPeek = useCallback((suppressUntilLeave = true) => {
		clearPeekTimers();
		if (suppressUntilLeave) suppressPeekUntilLeaveRef.current = true;
		setSidebarPeeked(false);
	}, [clearPeekTimers]);

	const toggleSidebar = useCallback(() => {
		clearPeekTimers();
		const next = !sidebarExpanded;
		if (!next) suppressPeekUntilLeaveRef.current = true;
		setSidebarExpanded(next);
		setSidebarPinned(next);
		setSidebarPeeked(false);
		try {
			window.localStorage.setItem(SIDEBAR_MODE_KEY, next ? 'pinned' : 'auto');
		} catch {
			// ignore storage errors
		}
	}, [clearPeekTimers, sidebarExpanded]);

	const handleSidebarMouseEnter = useCallback(() => {
		clearPeekTimers();
		if (sidebarExpanded || suppressPeekUntilLeaveRef.current) return;
		peekOpenTimerRef.current = window.setTimeout(() => {
			peekOpenTimerRef.current = null;
			setSidebarPeeked(true);
		}, 110);
	}, [clearPeekTimers, sidebarExpanded]);

	const handleSidebarMouseLeave = useCallback(() => {
		clearPeekTimers();
		suppressPeekUntilLeaveRef.current = false;
		if (!sidebarPeeked) return;
		peekCloseTimerRef.current = window.setTimeout(() => {
			peekCloseTimerRef.current = null;
			setSidebarPeeked(false);
		}, 160);
	}, [clearPeekTimers, sidebarPeeked]);

	useEffect(() => () => clearPeekTimers(), [clearPeekTimers]);

	useEffect(() => {
		const onKeyDown = (event: KeyboardEvent) => {
			if (event.key === 'Escape' && sidebarPeeked) {
				dismissSidebarPeek(true);
				return;
			}
			if ((event.metaKey || event.ctrlKey) && !event.altKey && !event.shiftKey && event.key.toLowerCase() === 'b') {
				const target = event.target as HTMLElement | null;
				if (target && (target.tagName === 'INPUT' || target.tagName === 'TEXTAREA' || target.tagName === 'SELECT' || target.isContentEditable)) {
					return;
				}
				event.preventDefault();
				toggleSidebar();
			}
		};
		window.addEventListener('keydown', onKeyDown);
		return () => window.removeEventListener('keydown', onKeyDown);
	}, [dismissSidebarPeek, sidebarPeeked, toggleSidebar]);
	const [masteryOpen, setMasteryOpen] = useState(() => window.location.hash === '#mastery');
	// 顶部栏全局默认收起，只在需要看标题、数据源与刷新入口时手动展开。
	const [topbarExpanded, setTopbarExpanded] = useState(false);
	const [config, setConfig] = useState<BackendConfig | null>(null);
	const [themeStrengthWindow, setThemeStrengthWindow] = useState<ThemeStrengthWindow>('daily');
	const [activeTheme, setActiveTheme] = useState('');
	const [selectedNode, setSelectedNode] = useState('all');
	const [selectedSymbol, setSelectedSymbol] = useState('');
	const [liveQuotes, setLiveQuotes] = useState<QuoteLookup>({});
	const [sources, setSources] = useState<SourceHealth[]>([]);
	const sourceSummary = sourceHealthSummary(sources);
	const [streamStatus, setStreamStatus] = useState('实时流待命');
	const [configError, setConfigError] = useState('');
	const [themeRefreshKey, setThemeRefreshKey] = useState(0);
	const [sourcesRetryKey, setSourcesRetryKey] = useState(0);
	const [sourcesError, setSourcesError] = useState('');
	const [stockQuery, setStockQuery] = useState('');
	const [debouncedStockQuery, setDebouncedStockQuery] = useState('');
	const [stockPage, setStockPage] = useState(1);
	const [stockSort, setStockSort] = useState<ThemeScreenSort>('rank_score');
	const [stockLane, setStockLane] = useState<ThemeScreenLane>('all');
	const limitUp = useLimitUpWorkspace(config, workspaceMode === 'limit-up');
	const { data: limitUpData, state: limitUpState, error: limitUpError } = limitUp.ladder;
	const { data: marketEmotionData, state: marketEmotionState, error: marketEmotionError } = limitUp.history;
	const refreshLimitUpWorkspace = limitUp.refresh;
	const [reviewRefreshKey, setReviewRefreshKey] = useState(0);
	const [stockAIRefreshKey, setStockAIRefreshKey] = useState(0);
	const [settingsVersion, setSettingsVersion] = useState(0);
	const [portfolioInspectionRefreshKey, setPortfolioInspectionRefreshKey] = useState(0);
	const [stockAIWorkspaceMode, setStockAIWorkspaceMode] = useState<StockAIWorkspaceMode>('analysis');
	const [stockAIInitialAnalysis, setStockAIInitialAnalysis] = useState<InstrumentAnalysis | null>(null);
	const [aiRefreshKey, setAIRefreshKey] = useState(0);
	const [aiWorkspaceMounted, setAIWorkspaceMounted] = useState(workspaceMode === 'ai');
	const [marketRefreshKey, setMarketRefreshKey] = useState(0);
	const [aiPrefill, setAIPrefill] = useState('');
	const [aiAnalysisID, setAIAnalysisID] = useState<string | undefined>();
	const [settingsOpen, setSettingsOpen] = useState(false);
	const [settingsInitialSection, setSettingsInitialSection] = useState<'llm' | 'updates' | 'notifications' | undefined>();
	const llmSetupRequired = useLLMSetupRequired(config);
	const [settingsSavedNotice, setSettingsSavedNotice] = useState(0);
	const [tokenUsageRefreshKey, setTokenUsageRefreshKey] = useState(0);
	const [cockpitRefreshKey, setCockpitRefreshKey] = useState(0);
	const [monitorRefreshKey, setMonitorRefreshKey] = useState(0);
	const [traderModelsRefreshKey, setTraderModelsRefreshKey] = useState(0);

	useEffect(() => {
		if (!llmSetupRequired) return;
		setSettingsInitialSection('llm');
		setSettingsOpen(true);
	}, [llmSetupRequired]);

	useEffect(() => {
		if (workspaceMode === 'ai') setAIWorkspaceMounted(true);
	}, [workspaceMode]);

	useEffect(() => {
		if (!settingsSavedNotice) return;
		const timer = window.setTimeout(() => setSettingsSavedNotice(0), 3000);
		return () => window.clearTimeout(timer);
	}, [settingsSavedNotice]);

	const overview = useThemeOverview(config, workspaceMode === 'themes');
	const themeOverviews = overview.data;
	const overviewMeta = overview.meta;
	const foundationState = overview.state;
	const activeOverviewRef = useRef<{ selection: string; data: ThemeOverview } | null>(null);
	const previousOverview = activeOverviewRef.current?.selection === activeTheme ? activeOverviewRef.current.data : null;
	const activeOverview = themeOverviews.find(item => sameTheme(item, activeTheme))
		|| themeOverviews.find(item => previousOverview && (sameTheme(previousOverview, item.theme) || item.aliases?.includes(previousOverview.theme)))
		|| previousOverview;
	if (activeOverview) activeOverviewRef.current = { selection: activeTheme, data: activeOverview };
	const rankedThemes = useMemo(() => {
		const items = rankThemeOverviews(themeOverviews, themeStrengthWindow).slice(0, 16);
		if (activeOverview && !items.some(item => item.theme === activeOverview.theme)) return [...items.slice(0, 15), activeOverview];
		return items;
	}, [themeOverviews, themeStrengthWindow, activeOverview]);
	const activeStrengthScore = activeOverview && !activeOverview.provisional ? themeStrengthScore(activeOverview, themeStrengthWindow) : null;
	const activeEmotion = activeOverview && activeStrengthScore !== null ? calculateThemeEmotion(activeOverview, activeStrengthScore) : null;
	const isTrendOverview = typeof activeOverview?.trend_score === 'number';
	const isKaipanlaOverview = activeOverview?.theme.startsWith('kpl:') || activeOverview?.theme.startsWith('fusion:') || false;
	const constituents = useThemeConstituents(config, workspaceMode === 'themes', activeOverview, { page: stockPage, node: selectedNode, lane: stockLane, sort: stockSort, query: debouncedStockQuery }, themeRefreshKey, overview.refresh);
	const sectorMap = constituents.data?.map || null;
	const stockPagination = constituents.data?.pagination || emptyStockPagination();
	const themeState = constituents.status;
	const constituentsComplete = constituents.data?.complete === true;
	const baseThemeStocks = useMemo(() => {
		const order = new Map((constituents.data?.order || []).map((symbol, index) => [symbol, index]));
		return buildThemeStocks(sectorMap).sort((a,b) => (order.get(a.symbol) ?? 999) - (order.get(b.symbol) ?? 999));
	}, [sectorMap, constituents.data?.order]);
	const selectedBaseRef = useRef<{ theme: string; stock: ThemeStock } | null>(null);
	const selectedBase = baseThemeStocks.find(stock => stock.symbol === selectedSymbol)
		|| (selectedBaseRef.current?.theme === activeTheme && selectedBaseRef.current.stock.symbol === selectedSymbol ? selectedBaseRef.current.stock : null)
		|| baseThemeStocks[0] || null;
	if (selectedBase) selectedBaseRef.current = { theme: activeTheme, stock: selectedBase };
	const historySymbols = useMemo(() => baseThemeStocks.map(stock => stock.symbol), [baseThemeStocks]);
	const prefetchSymbols = useMemo(() => rankedThemes.filter(item => item.theme !== activeOverview?.theme).slice(0, 2).flatMap(item => item.leader_stocks?.slice(0, 5).map(stock => stock.symbol) || []), [rankedThemes, activeOverview?.theme]);
	const history = useThemeKLines(config, workspaceMode === 'themes', historySymbols, selectedBase?.symbol || '', prefetchSymbols, themeRefreshKey);
	const leadershipHistories = history.histories;
	const historyErrorSymbols = history.failed;
	const historyState = history.historyState;
	const historyReadyCount = history.ready;
	const kLines = history.lines;
	const klineState = history.klineState;
	const themeStocks = useMemo(() => {
		if (!sectorMap || !selectedBase || baseThemeStocks.some(stock => stock.symbol === selectedBase.symbol)) return buildThemeStocks(sectorMap, liveQuotes, leadershipHistories);
		const withSelection = { ...sectorMap, groups: [...sectorMap.groups, { id: 'selected', name: '当前选择', nodes: [{ id: 'selected', name: selectedBase.nodes[0] || '当前选择', change_percent: 0, main_net_inflow: 0, match_status: 'matched', stocks: [selectedBase] }] }] };
		return buildThemeStocks(withSelection, liveQuotes, leadershipHistories);
	}, [leadershipHistories, liveQuotes, sectorMap, selectedBase, baseThemeStocks]);
	// The server orders the complete pool. Keep rows stable as individual metrics arrive.
	const visibleStocks = useMemo(() => {
		const order = new Map(baseThemeStocks.map((stock, index) => [stock.symbol, index]));
		return themeStocks.filter(stock => order.has(stock.symbol)).sort((a, b) => (order.get(a.symbol) ?? 0) - (order.get(b.symbol) ?? 0));
	}, [baseThemeStocks, themeStocks]);
	const selectedStock = themeStocks.find(stock => stock.symbol === selectedBase?.symbol) || selectedBase;
	const selectedHistoryReady = Boolean(selectedStock && leadershipHistories[selectedStock.symbol]?.length);
	const selectedHistoryFailed = Boolean(selectedStock && historyErrorSymbols.has(selectedStock.symbol));
	const themeNodes = useMemo(() => sectorMap?.groups.flatMap(group => group.nodes) || [], [sectorMap]);
	const streamSymbols = useMemo(() => [...new Set([...historySymbols, selectedStock?.symbol || ''].filter(Boolean))], [historySymbols, selectedStock?.symbol]);
	const streamKey = streamSymbols.join(',');
	const marketPulse = useMemo(() => {
		if (!rankedThemes.length) {
			return { average: 0, active: 0 };
		}
		const scores = rankedThemes.filter(theme => !theme.provisional).map(theme => themeStrengthScore(theme, themeStrengthWindow));
		if (!scores.length) return { average: 0, active: 0 };
		return {
			average: Math.round(scores.reduce((total, score) => total + score, 0) / scores.length),
			active: scores.filter((score) => score >= 60).length,
		};
	}, [rankedThemes, themeStrengthWindow]);

	useEffect(() => {
		resolveBackendConfig()
			.then(setConfig)
			.catch((error) => {
				setConfigError(error instanceof Error ? error.message : '后端配置失败');
			});
	}, []);

	useEffect(() => {
		if (!config || workspaceMode !== 'themes') return;
		const abort = new AbortController();
		setSourcesError('');
		void requestJSON<{ sources: SourceHealth[] }>(config, '/api/v1/sources', { signal: abort.signal })
			.then(payload => { if (!abort.signal.aborted) setSources(payload.sources); })
			.catch(() => { if (!abort.signal.aborted) setSourcesError('数据源状态暂不可用'); });
		return () => abort.abort();
	}, [config, workspaceMode, themeRefreshKey, sourcesRetryKey]);

	useEffect(() => {
		if (!activeOverview && rankedThemes.length) setActiveTheme(rankedThemes[0].theme);
	}, [activeOverview, rankedThemes]);

	useEffect(() => {
		const timer = window.setTimeout(() => { setDebouncedStockQuery(stockQuery.trim()); setStockPage(1); }, 300);
		return () => window.clearTimeout(timer);
	}, [stockQuery]);

	useEffect(() => {
		if (selectedBase && selectedSymbol !== selectedBase.symbol) setSelectedSymbol(selectedBase.symbol);
	}, [selectedBase?.symbol, selectedSymbol]);

	useEffect(() => {
		if (!config || !streamKey || workspaceMode !== 'themes') {
			setStreamStatus('实时流待命');
			return;
		}
		let disposed = false;
		const socket = new WebSocket(buildStreamUrl(config, streamSymbols, 3000));
		socket.onopen = () => setStreamStatus('实时行情已连接');
		socket.onclose = () => {
			setStreamStatus('实时行情已断开');
			if (!disposed) logRuntimeEvent('warn', 'quotes', { event: 'websocket_closed' });
		};
		socket.onerror = () => {
			setStreamStatus('实时行情异常');
			logRuntimeEvent('error', 'quotes', { event: 'websocket_failure' });
		};
		socket.onmessage = (event) => {
			const message = JSON.parse(event.data) as StreamMessage;
			if (message.type === 'quotes' && message.quotes) {
				setLiveQuotes((current) => mergeQuotes(current, message.quotes || []));
				setStreamStatus('实时行情更新中');
			}
			if (message.type === 'error') {
				setStreamStatus(message.error || '实时行情异常');
				logRuntimeEvent('warn', 'quotes', { event: 'websocket_message_error' });
			}
		};
		return () => {
			disposed = true;
			socket.close();
		};
	}, [config, streamKey, workspaceMode]);

	const refreshAll = () => {
		if (workspaceMode === 'limit-up') {
			refreshLimitUpWorkspace();
			return;
		}
		if (workspaceMode === 'reviews') {
			setReviewRefreshKey((current) => current + 1);
			return;
		}
		if (workspaceMode === 'stock-ai') {
			setStockAIRefreshKey((current) => current + 1);
			return;
		}
		if (workspaceMode === 'portfolio-inspection') {
			setPortfolioInspectionRefreshKey((current) => current + 1);
			return;
		}
		if (workspaceMode === 'ai') {
			setAIRefreshKey((current) => current + 1);
			return;
		}
		if (workspaceMode === 'market') {
			setMarketRefreshKey((current) => current + 1);
			return;
		}
		if (workspaceMode === 'token-usage') {
			setTokenUsageRefreshKey((current) => current + 1);
			return;
		}
		if (workspaceMode === 'cockpit') {
			setCockpitRefreshKey((current) => current + 1);
			return;
		}
		if (workspaceMode === 'monitor') {
			setMonitorRefreshKey((current) => current + 1);
			return;
		}
		if (workspaceMode === 'trader-models') {
			setTraderModelsRefreshKey((current) => current + 1);
			return;
		}
		void overview.refresh();
		setThemeRefreshKey(key => key + 1);
		history.retry();
	};

	// subView 仅 market 工作区使用：跳到行情总览的某个模块（如 core-indexes / industry-flow）。
	const switchWorkspace = (mode: WorkspaceTarget, subView?: string) => {
		if (!sidebarPinned) {
			dismissSidebarPeek(true);
			setSidebarExpanded(false);
		} else if (sidebarPeeked) {
			dismissSidebarPeek(true);
		}
		if (mode === 'mastery') {
			setWorkspaceMode('limit-up');
			setMasteryOpen(true);
			window.history.replaceState(null, '', '#limit-up');
			return;
		}
		setMasteryOpen(false);
		setWorkspaceMode(mode);
		window.history.replaceState(null, '', mode === 'cockpit' ? '#cockpit' : mode === 'limit-up' ? '#limit-up' : mode === 'reviews' ? '#reviews' : mode === 'stock-ai' ? '#stock-ai' : mode === 'portfolio-inspection' ? '#portfolio-inspection' : mode === 'trader-models' ? '#trader-models' : mode === 'monitor' ? '#monitor' : mode === 'ai' ? '#ai' : mode === 'market' ? `#market/${subView || 'pulse'}` : mode === 'token-usage' ? '#token-usage' : '#themes');
	};
	const closeMastery = () => {
		setMasteryOpen(false);
		if (window.location.hash === '#mastery') window.history.replaceState(null, '', '#limit-up');
	};

	const askMasteryAI = (traderName: string) => {
		setAIAnalysisID(undefined);
		setAIPrefill(`请基于本地游资心法知识库，系统梳理${traderName}的核心交易理念、适用市场环境、选股与买卖规则、仓位风控，并指出资料中可能存在的事后归因、占位或不可验证之处。`);
		switchWorkspace('ai');
	};

	const askStockAnalysisAI = (analysis: InstrumentAnalysis) => {
		setAIAnalysisID(analysis.analysis_id);
		if (analysis.analysis_id) {
			setAIPrefill(`请基于绑定的 ${analysis.name}（${analysis.symbol}）研究报告和原始证据，挑战主判断：哪些结论证据最弱、什么新增事实会改变判断、下一步应核实什么？区分原文陈述与研究推断，沿用报告时点，不编造当前行情。`);
			switchWorkspace('ai');
			return;
		}
		if (analysis.instrument_type === 'etf') {
            setAIPrefill(`请解释 ${analysis.name}（${analysis.symbol}）ETF需要核实哪些底层资产、基金产品和介入条件。当前没有可绑定的完整报告，不推断实时情况。`);
            switchWorkspace('ai'); return;
        }
        const shortTermContext = analysis.action_plan.decision_mode === 'short_term'
			? `短线决策：${analysis.action_plan.decision_label || '超短次日作战'}；盘后结论：${analysis.action_plan.short_term_playbook?.overnight_conclusion || analysis.conclusion.summary}；竞价状态：${analysis.action_plan.short_term_playbook?.auction?.status || '待9:25确认'}；一票否决：${(analysis.action_plan.short_term_playbook?.veto_conditions || analysis.action_plan.avoid_conditions || []).join('、')}`
			: `非短线决策：${analysis.action_plan.decision_label || '趋势与价值定价'}；允许介入：${analysis.action_plan.entry?.price_text || '--'}；止盈：${analysis.action_plan.take_profit?.price_text || '--'}；止损：${analysis.action_plan.stop_loss?.price_text || '--'}`;
		setAIPrefill(`请继续推演 ${analysis.name}（${analysis.symbol}）的个股AI分析。当前画像：${analysis.profile.type_label} / ${analysis.profile.price_phase} / ${analysis.profile.market_role}；综合评分 ${analysis.scorecard.overall}（${analysis.scorecard.direction}）；趋势得分 ${analysis.trend.score}；短线状态 ${analysis.short_term.state}；${shortTermContext}；当前动作：${analysis.action_plan.current_action}。请重点挑战现有结论，给出支持证据、反对证据、最优验证路径和失效条件；如果是短线票，围绕竞价与开盘条件推演，不要把盘后静态价格当成确定买点，也不要编造实时数据。`);
		switchWorkspace('ai');
	};

	const openPortfolioStockAnalysis = (analysis: InstrumentAnalysis) => {
		setStockAIInitialAnalysis(analysis);
		setStockAIWorkspaceMode('analysis');
		switchWorkspace('stock-ai');
	};

	const askMarketAI = (prompt: string) => {
		setAIAnalysisID(undefined);
		setAIPrefill(prompt);
		switchWorkspace('ai');
	};

	// 个股右键菜单的动作：菜单本身在 lib/stock-menu 里按事件委托挂载，
	// 这里把「需要 App 才能做」的事（导航、预填 prompt、写后端）注入进去。
	useEffect(() => {
		installTableTools();
		installStockMenu();
	}, []);

	// 关注仓镜像在应用启动时先拉一次：右键菜单的「加入关注 / 删除关注」依赖它，
	// 否则用户没进过监控中心时，在其它页面右键已在关注仓的票会错显「加入关注」。
	// 拉不到不影响使用，后续任何一次关注仓读写都会把镜像补齐。
	useEffect(() => {
		if (!config) return;
		fetchMonitorWatchlist(config).catch(() => { /* 镜像缺失时按行内标记降级 */ });
	}, [config]);

	useEffect(() => {
		bindStockMenu({
			addWatch: async (target: StockMenuTarget) => {
				if (!config) throw new Error('后端尚未就绪，稍后再试');
				const label = target.name ? `${target.name}（${target.symbol}）` : target.symbol;
				await addMonitorWatch(config, { symbol: target.symbol, name: target.name, note: '' });
				setMonitorRefreshKey((current) => current + 1);
				return `已把 ${label} 加入关注仓`;
			},
			removeWatch: async (target: StockMenuTarget) => {
				if (!config) throw new Error('后端尚未就绪，稍后再试');
				const label = target.name ? `${target.name}（${target.symbol}）` : target.symbol;
				await removeMonitorWatch(config, target.symbol);
				setMonitorRefreshKey((current) => current + 1);
				return `已把 ${label} 移出关注仓`;
			},
			askAI: (target: StockMenuTarget) => {
				const label = target.name ? `${target.name}（${target.symbol}）` : target.symbol;
				askMarketAI(
					`请分析 ${label} 这只股票：先概括它当前的价格位置与所属板块/概念，`
					+ '再调用本地可用的个股分析技能，给出趋势判断、关键支撑与压力位、资金与题材共振情况，'
					+ '并列出支持证据、反对证据与失效条件。区分事实与推断，不编造实时数据。',
				);
			},
			openThemeLibrary: () => {
				switchWorkspace('market', 'theme-library');
			},
		});
	}, [config]);

	const activateTheme = (theme: string) => {
		if (theme === activeTheme) {
			return;
		}
		setSelectedNode('all');
		setStockPage(1);
		setStockQuery('');
		setDebouncedStockQuery('');
		setStockSort('rank_score');
		setStockLane('all');
		setSelectedSymbol('');
		setLiveQuotes({});
		setActiveTheme(theme);
	};

	const statusText = configError || (overview.fetching || constituents.fetching || historyState === 'loading' ? '部分数据更新中' : overview.error || constituents.error || historyErrorSymbols.size ? '部分数据暂不可用' : '题材数据已更新');
	const currentLoadState = workspaceMode === 'limit-up' ? limitUpState : workspaceMode === 'monitor' ? 'ready' : workspaceMode === 'cockpit' || workspaceMode === 'reviews' || workspaceMode === 'stock-ai' || workspaceMode === 'portfolio-inspection' || workspaceMode === 'trader-models' || workspaceMode === 'ai' || workspaceMode === 'market' || workspaceMode === 'token-usage' ? 'ready' : foundationState;
	const currentStatusText = workspaceMode === 'limit-up'
		? limitUpState === 'loading' || marketEmotionState === 'loading' ? '部分数据更新中' : limitUpState === 'error' || marketEmotionState === 'error' ? '部分数据暂不可用' : '连板结构已更新'
		: workspaceMode === 'cockpit' ? '总控台已汇总' : workspaceMode === 'monitor' ? '监控引擎已就绪' : workspaceMode === 'reviews' ? '复盘资料库已连接' : workspaceMode === 'stock-ai' ? '标的分析引擎已连接' : workspaceMode === 'portfolio-inspection' ? '持仓巡检引擎已连接' : workspaceMode === 'trader-models' ? '游资模型引擎已连接' : workspaceMode === 'ai' ? 'AI 助手已连接' : workspaceMode === 'market' ? '行情数据层已连接' : workspaceMode === 'token-usage' ? 'Token 统计已连接' : statusText;
	const themeSourceStatus = overviewMeta?.source === 'theme-radar:fusion'
		? overviewMeta.carry_forward ? '行业趋势 · 开盘啦衰减融合' : '行业趋势 · 开盘啦融合'
		: overviewMeta?.source === 'duanxianxia:kaipanla'
			? overviewMeta.carry_forward ? '沿用 ' + (overviewMeta.trade_date || '上一交易日') + ' 开盘啦' : (overviewMeta.trade_date || '当日') + ' 开盘啦'
			: '行业趋势强度';
	const currentSubStatus = workspaceMode === 'limit-up'
		? limitUpData ? `${limitUpData.current.trade_date} · ${limitUpData.session_status} · ${limitUpData.meta.source.includes('duanxianxia') ? '开盘啦涨停池' : '东方财富兜底'} · ${limitUpData.concept_status === 'ready' ? '题材已归因' : limitUpState === 'loading' ? '题材补充中' : '题材暂不完整'}` : '开盘啦涨停池优先'
		: workspaceMode === 'cockpit' ? '指数 · 情绪 · 持仓 · 数据源 · 各模块独立更新' : workspaceMode === 'monitor' ? '规则触发 · 盘中异动 · 持仓止盈止损 · 各 Tab 独立轮询' : workspaceMode === 'reviews' ? '雪球 · 淘股吧 · X · 微信公众号' : workspaceMode === 'stock-ai' ? '多周期评分 · 基准超额 · 隔日情景 · 动态风控' : workspaceMode === 'portfolio-inspection' ? '24 小时报告复用 · 组合 AI 评分 · 后台任务' : workspaceMode === 'trader-models' ? '学总看市场 · 14 周期双轨六态 · 宽度过滤 · 按需 AI 九步推演' : workspaceMode === 'ai' ? '本机 Agent AI 对话' : workspaceMode === 'market' ? '全球指数 · 行业资金 · 龙虎榜 · 公告研报' : workspaceMode === 'token-usage' ? '模型输入、输出与功能模块消耗' : themeSourceStatus + ' · ' + streamStatus;
	const topbarTitle = workspaceMode === 'cockpit' ? 'AI总控台' : workspaceMode === 'themes' ? '趋势题材雷达' : workspaceMode === 'limit-up' ? '短线连板雷达' : workspaceMode === 'reviews' ? '大V复盘日记' : workspaceMode === 'stock-ai' ? '股票 / ETF AI 分析' : workspaceMode === 'portfolio-inspection' ? '持仓 AI 巡检' : workspaceMode === 'trader-models' ? '游资模型' : workspaceMode === 'monitor' ? '监控中心' : workspaceMode === 'market' ? '行情总览' : workspaceMode === 'token-usage' ? 'Token 统计' : 'AI 对话';
	const topbarDescription = workspaceMode === 'cockpit' ? '今天要处理什么、盯什么、系统替你做了什么' : workspaceMode === 'themes' ? '炒作主线、趋势强度、个股梯队与日 K 联动工作台' : workspaceMode === 'limit-up' ? '连板高度、炒作概念与晋级结构工作台' : workspaceMode === 'reviews' ? '多平台复盘内容、作者观点与原文归档工作台' : workspaceMode === 'stock-ai' ? '股票与场内 ETF 研究、证据对照与条件核验工作台' : workspaceMode === 'portfolio-inspection' ? '逐股研判、集中度识别与组合风险巡检工作台' : workspaceMode === 'trader-models' ? '游资多周期盘面解析、结构定位与条件化应对工作台' : workspaceMode === 'monitor' ? '规则触发、盘中异动与持仓止盈止损的统一监控台' : workspaceMode === 'market' ? '从盘面快讯到资金与研究信号的统一行情工作台' : workspaceMode === 'token-usage' ? '按日、按月和功能模块查看模型 Token 消耗' : '';
	const topbarMark = workspaceTopbarMarks[workspaceMode];

	const sidebarOpen = sidebarExpanded || sidebarPeeked;
	const sidebarShortcutLabel = typeof navigator !== 'undefined' && /Mac|iPhone|iPad/i.test(navigator.platform || navigator.userAgent) ? '⌘B' : '^B';

	return (
		<main className={`workspace-frame ${sidebarExpanded ? 'sidebar-expanded' : 'sidebar-collapsed'}${sidebarPeeked && !sidebarExpanded ? ' sidebar-peeked' : ''} ${workspaceMode === 'ai' ? 'workspace-ai' : ''} ${workspaceMode === 'cockpit' ? 'workspace-cockpit' : ''} ${workspaceMode === 'monitor' ? 'workspace-monitor' : ''}`}>
			<div className="desktop-titlebar" aria-hidden="true" />
			<aside
				className="app-sidebar"
				aria-label="功能导航"
				onMouseEnter={handleSidebarMouseEnter}
				onMouseLeave={handleSidebarMouseLeave}
			>
				<div className="sidebar-brand"><div className="sidebar-logo"><img src={`${import.meta.env.BASE_URL}easy-stock-mark.svg`} alt="easy-stock" /></div>{sidebarOpen && <div className="sidebar-brand-name"><strong>easy-stock</strong><span>AI STOCK LAB</span></div>}<SidebarUpdateNotice onOpenUpdates={() => { if (sidebarPeeked) dismissSidebarPeek(true); setSettingsInitialSection('updates'); setSettingsOpen(true); }} /></div>
				<nav>
					<div className="sidebar-nav-group">
						<div className="sidebar-nav-label" aria-hidden="true">AI 投研</div>
						<button type="button" className={workspaceMode === 'cockpit' ? 'active' : ''} aria-current={workspaceMode === 'cockpit' ? 'page' : undefined} onClick={() => switchWorkspace('cockpit')} title="AI总控台"><Target size={16} strokeWidth={workspaceMode === 'cockpit' ? 2.15 : 1.85} /><span>AI总控台</span></button>
						<button type="button" className={workspaceMode === 'reviews' ? 'active' : ''} aria-current={workspaceMode === 'reviews' ? 'page' : undefined} onClick={() => switchWorkspace('reviews')} title="大V复盘日记"><BookOpen size={16} strokeWidth={workspaceMode === 'reviews' ? 2.15 : 1.85} /><span>大V复盘日记</span></button>
						<button type="button" className={workspaceMode === 'stock-ai' ? 'active' : ''} aria-current={workspaceMode === 'stock-ai' ? 'page' : undefined} onClick={() => switchWorkspace('stock-ai')} title="个股分析"><BrainCircuit size={16} strokeWidth={workspaceMode === 'stock-ai' ? 2.15 : 1.85} /><span>个股分析</span></button>
						<button type="button" className={workspaceMode === 'portfolio-inspection' ? 'active' : ''} aria-current={workspaceMode === 'portfolio-inspection' ? 'page' : undefined} onClick={() => switchWorkspace('portfolio-inspection')} title="持仓AI巡检"><WalletCards size={16} strokeWidth={workspaceMode === 'portfolio-inspection' ? 2.15 : 1.85} /><span>持仓AI巡检</span></button>
						<button type="button" className={workspaceMode === 'trader-models' ? 'active' : ''} aria-current={workspaceMode === 'trader-models' ? 'page' : undefined} onClick={() => switchWorkspace('trader-models')} title="游资模型"><Compass size={16} strokeWidth={workspaceMode === 'trader-models' ? 2.15 : 1.85} /><span>游资模型</span></button>
						<button type="button" className={workspaceMode === 'ai' ? 'active' : ''} aria-current={workspaceMode === 'ai' ? 'page' : undefined} onClick={() => switchWorkspace('ai')} title="AI 对话"><Bot size={16} strokeWidth={workspaceMode === 'ai' ? 2.15 : 1.85} /><span>AI 对话</span></button>
					</div>
					<div className="sidebar-nav-divider" aria-hidden="true" />
					<div className="sidebar-nav-group">
						<div className="sidebar-nav-label" aria-hidden="true">市场与盯盘</div>
						<button type="button" className={workspaceMode === 'monitor' ? 'active' : ''} aria-current={workspaceMode === 'monitor' ? 'page' : undefined} onClick={() => switchWorkspace('monitor')} title="监控中心"><Radar size={16} strokeWidth={workspaceMode === 'monitor' ? 2.15 : 1.85} /><span>监控中心</span></button>
						<button type="button" className={workspaceMode === 'limit-up' ? 'active' : ''} aria-current={workspaceMode === 'limit-up' ? 'page' : undefined} onClick={() => switchWorkspace('limit-up')} title="短线连板"><Flame size={16} strokeWidth={workspaceMode === 'limit-up' ? 2.15 : 1.85} /><span>短线连板</span></button>
						<button type="button" className={workspaceMode === 'themes' ? 'active' : ''} aria-current={workspaceMode === 'themes' ? 'page' : undefined} onClick={() => switchWorkspace('themes')} title="趋势题材"><LayoutDashboard size={16} strokeWidth={workspaceMode === 'themes' ? 2.15 : 1.85} /><span>趋势题材</span></button>
						<button type="button" className={workspaceMode === 'market' ? 'active' : ''} aria-current={workspaceMode === 'market' ? 'page' : undefined} onClick={() => switchWorkspace('market')} title="行情总览"><BarChart3 size={16} strokeWidth={workspaceMode === 'market' ? 2.15 : 1.85} /><span>行情总览</span></button>
					</div>
				</nav>
				<div className="sidebar-bottom-actions">
					<button type="button" className={`sidebar-settings ${workspaceMode === 'token-usage' ? 'active' : ''}`} aria-current={workspaceMode === 'token-usage' ? 'page' : undefined} onClick={() => switchWorkspace('token-usage')} aria-label="打开Token统计" title="Token统计"><Gauge size={15} strokeWidth={workspaceMode === 'token-usage' ? 2.15 : 1.85} />{sidebarOpen && <span>Token统计</span>}</button>
					<button type="button" className="sidebar-settings" onClick={toggleTheme} aria-label={theme === 'light' ? '切换至深色模式' : '切换至浅色模式'} title={theme === 'light' ? '切换至深色模式' : '切换至浅色模式'} aria-pressed={theme === 'dark'}>{theme === 'light' ? <Moon size={15} strokeWidth={1.85} /> : <Sun size={15} strokeWidth={1.85} />}{sidebarOpen && <span>{theme === 'light' ? '深色模式' : '浅色模式'}</span>}</button>
					<button type="button" className="sidebar-settings" onClick={() => { if (sidebarPeeked) dismissSidebarPeek(true); void openOfficialWebsite().catch(() => {}); }} aria-label="访问官网" title="访问官网 (easy-stock.org)"><Globe size={15} strokeWidth={1.85} />{sidebarOpen && <><span>访问官网</span><ExternalLink size={12} className="sidebar-ext-icon" aria-hidden="true" /></>}</button>
					<button type="button" className="sidebar-settings" onClick={() => { if (sidebarPeeked) dismissSidebarPeek(true); setSettingsOpen(true); }} aria-label="打开系统设置" title="系统设置"><Settings size={15} strokeWidth={1.85} />{sidebarOpen && <span>系统设置</span>}</button>
					<button type="button" className="sidebar-toggle" onClick={toggleSidebar} aria-label={sidebarExpanded ? '收起侧边栏' : '展开侧边栏'} title={sidebarExpanded ? '收起侧栏 (⌘B / Ctrl+B)' : '固定展开侧栏 (⌘B / Ctrl+B)'}>{sidebarExpanded ? <PanelLeftClose size={15} strokeWidth={1.85} /> : <PanelLeftOpen size={15} strokeWidth={1.85} />}{sidebarOpen && <><span>{sidebarExpanded ? '收起侧栏' : '固定侧栏'}</span><kbd className="sidebar-kbd">{sidebarShortcutLabel}</kbd></>}</button>
				</div>
			</aside>
			<div className="app-shell">
			{workspaceMode !== 'ai' && <div className={`workspace-topbar collapsible ${topbarExpanded ? 'expanded' : ''}`}>
				<button
					type="button"
					className="topbar-toggle"
					onClick={() => setTopbarExpanded((value) => !value)}
					aria-expanded={topbarExpanded}
					aria-controls="workspace-topbar-content"
					aria-label={topbarExpanded ? '收起顶部栏' : '展开顶部栏'}
					title={topbarExpanded ? '收起顶部栏' : '展开顶部栏'}
				><ChevronDown size={16} aria-hidden="true" /></button>
			<header id="workspace-topbar-content" className="topbar" hidden={!topbarExpanded}>
				<div className="brand-block">
					<div className={`brand-mark ${topbarMark.tone}`}>{topbarMark.icon}</div>
					<div>
						<h1>{topbarTitle}</h1>
						{topbarDescription && <p>{topbarDescription}</p>}
					</div>
				</div>
				<div className="top-actions">
					<div className={`data-status ${currentLoadState}`}>
						<span className="status-dot" />
						<div><strong>{currentStatusText}</strong><small>{currentSubStatus}</small></div>
					</div>
					<button type="button" className="icon-button" onClick={refreshAll} aria-label="刷新全部数据">
						<RefreshCw size={18} aria-hidden="true" />
					</button>
					<button type="button" className="icon-button theme-toggle" onClick={toggleTheme} aria-label={theme === 'light' ? '切换至深色模式' : '切换至浅色模式'} title={theme === 'light' ? '切换至深色模式' : '切换至浅色模式'} aria-pressed={theme === 'dark'}>
						{theme === 'light' ? <Moon size={18} aria-hidden="true" /> : <Sun size={18} aria-hidden="true" />}
					</button>
				</div>
			</header>
			</div>}

			{workspaceMode === 'cockpit' ? <CockpitWorkspace config={config} refreshKey={cockpitRefreshKey} onNavigate={switchWorkspace} onAskAI={askMarketAI} onRefresh={refreshAll} /> : workspaceMode === 'token-usage' ? <TokenUsageWorkspace config={config} refreshKey={tokenUsageRefreshKey} /> : workspaceMode === 'themes' ? <>
			<section className="market-strip" aria-label="市场概览">
				<div><Activity size={16} aria-hidden="true" /><span>主线平均热度</span><strong>{marketPulse.average || '--'}</strong></div>
				<div><Flame size={16} aria-hidden="true" /><span>活跃主线</span><strong>{rankedThemes.some(item => !item.provisional) ? marketPulse.active : '--'}</strong></div>
				<div
					className="source-health-summary"
					tabIndex={0}
					aria-label={`数据源状态，${sourceSummaryLabel(sourceSummary)}`}
				>
					<Database size={16} aria-hidden="true" />
					<span>数据源</span>
					<strong>{sourceSummary.healthy}/{sourceSummary.total || '--'}</strong>
					<div className="source-health-popover" role="tooltip">
						<header>
							<div><strong>数据源状态</strong><span>轻量接口探测 · 缓存 1 分钟 · 预留源不计入</span></div>
							<em>{sourceSummaryLabel(sourceSummary)}</em>
						</header>
						<div className="source-health-list">
							{sources.map((source) => (
								<div className={source.status === 'partial' ? 'partial' : source.ok ? 'healthy' : 'unhealthy'} key={source.id}>
									<i aria-hidden="true" />
									<span><strong>{source.name}</strong><small>{(source.status === 'partial' || source.id === 'cn-kline') && source.probe_summary ? source.probe_summary : sourceCategoryLabel(source.category)}</small></span>
									<em title={source.message || sourceStatusLabel(source)}>{sourceStatusLabel(source)}</em>
								</div>
							))}
							{!sources.length && !sourcesError && <p>数据源状态加载中…</p>}
							{sourcesError && <p className="load-notice">{sourcesError} <button type="button" onClick={() => setSourcesRetryKey(key => key + 1)}>重试</button></p>}
						</div>
					</div>
				</div>
				<div><Clock3 size={16} aria-hidden="true" /><span>题材快照</span><strong>{overviewMeta?.trade_date || formatTime(overviewMeta?.fetched_at)}</strong></div>
			</section>

			<div className="trading-layout">
				<aside className="theme-rail">
					<div className="rail-heading">
						<div className="rail-heading-copy">
							<strong>{rankedThemes.some(item => !item.provisional) ? `按${themeStrengthWindow === 'daily' ? '当日' : '5日'}强度排序` : '基础题材 · 来源顺序'}</strong>
							<div className="strength-window-toggle" role="group" aria-label="趋势强度周期">
								<button type="button" title="按题材成分股实时涨跌计算，最多每10分钟更新一次" className={themeStrengthWindow === 'daily' ? 'active' : ''} aria-pressed={themeStrengthWindow === 'daily'} onClick={() => setThemeStrengthWindow('daily')}>当日强度</button>
								<button type="button" title="按题材成分股近5个交易日累计涨跌计算，最多每10分钟更新一次" className={themeStrengthWindow === 'five_day' ? 'active' : ''} aria-pressed={themeStrengthWindow === 'five_day'} onClick={() => setThemeStrengthWindow('five_day')}>5日强度</button>
							</div>
						</div>
						<BarChart3 size={17} aria-hidden="true" />
					</div>
					<div className="theme-list">
						{rankedThemes.map((theme, index) => {
							const emotion = calculateThemeEmotion(theme, themeStrengthScore(theme, themeStrengthWindow));
							return (
								<button
									type="button"
									className={`theme-item ${theme.theme === activeOverview?.theme ? 'active' : ''}`}
									key={theme.theme}
									onClick={() => activateTheme(theme.theme)}
								>
									<span className="theme-rank">{String(index + 1).padStart(2, '0')}</span>
									<span className="theme-copy">
										<span className="theme-name-line">
											<strong>{theme.name}</strong>
										</span>
										<small>{theme.provisional ? (overview.fetching ? '基础题材 · 强度更新中' : '基础题材 · 强度未齐') : emotion.stage} · {theme.leaders?.[0] || theme.top_node || '等待主线证据'}</small>
										<span className="theme-meter"><i style={{ width: `${theme.provisional ? 0 : emotion.score}%` }} /></span>
									</span>
									<span className={`emotion-score ${emotion.tone}`}>{theme.provisional ? '--' : emotion.score}</span>
								</button>
							);
						})}
						{foundationState === 'loading' && !rankedThemes.length && <RailSkeleton />}
						{overview.error && <p className="load-notice">题材部分数据暂不可用 <button type="button" onClick={() => void overview.refresh()}>重试</button></p>}
					</div>
				</aside>

				<section className="theme-workspace">
					<header className="theme-hero">
						<div className="theme-title-row">
							<div>
								<h2>{sectorMap?.name || activeOverview?.name || '加载题材中'}</h2>
								<p>{isTrendOverview
									? activeOverview?.leaders?.length ? `核心标的：${activeOverview.leaders.join(' · ')}` : '等待主线共振证据'
									: activeOverview?.top_node ? `最强细分：${activeOverview.top_node} ${formatPercent(activeOverview.top_node_change_percent)}` : '等待板块映射数据'}</p>
							</div>
							{activeEmotion && (
								<div className={`hero-emotion ${activeEmotion.tone}`}>
									<span>{isTrendOverview ? '趋势热度' : '基础情绪'}</span>
									<strong>{activeEmotion.score}</strong>
									<small>{activeEmotion.label} · {activeEmotion.stage}</small>
								</div>
							)}
						</div>
						<div className="theme-metrics">
							<Metric label={isKaipanlaOverview ? '领涨股均涨幅' : isTrendOverview ? '活跃股均涨幅' : '板块均涨幅'} value={formatPercent(activeOverview?.change_percent)} tone={toneForValue(activeOverview?.change_percent)} />
							<Metric label="上涨广度" value={activeOverview ? `${activeOverview.rising_nodes}/${activeOverview.matched_nodes}` : '--'} sub={activeEmotion ? formatRatio(activeEmotion.breadth) : undefined} />
							<Metric label={isKaipanlaOverview ? '领涨股 / 强度' : isTrendOverview ? '涨停 / 连板' : '主力净流入'} value={isKaipanlaOverview ? `${activeOverview?.leaders?.length || 0} / ${formatSourceStrength(activeOverview?.source_strength)}` : isTrendOverview ? `${activeOverview?.limit_up_count || 0} / ${activeOverview?.board_count || 0}` : formatMoney(activeOverview?.main_net_inflow)} tone={isTrendOverview ? 'flat' : toneForValue(activeOverview?.main_net_inflow)} />
							<Metric label={isKaipanlaOverview ? '上榜 / 原排名' : isTrendOverview ? '延续 / 高度' : '数据覆盖'} value={isKaipanlaOverview ? `${activeOverview?.active_days || 0}日 / #${activeOverview?.provider_rank || '--'}` : isTrendOverview ? `${activeOverview?.active_days || 0}日 / ${activeOverview?.max_streak || 0}板` : activeOverview ? `${activeOverview.matched_nodes}/${activeOverview.total_nodes}` : '--'} sub={isKaipanlaOverview ? activeOverview?.carry_forward ? `沿用 ${activeOverview.trade_date}` : '开盘啦板块' : isTrendOverview ? `昨日 ${activeOverview?.previous_count || 0} 家` : activeEmotion ? formatRatio(activeEmotion.coverage) : undefined} />
						</div>
					</header>

					<section className="node-filter" aria-label="题材细分">
						<button type="button" className={selectedNode === 'all' ? 'active' : ''} onClick={() => { setSelectedNode('all'); setStockPage(1); }}>
							{constituentsComplete ? '全部关联' : '已加载'} <span>{constituents.data ? stockPagination.total : '--'}</span>
						</button>
						{themeNodes.map((node) => (
							<button type="button" className={selectedNode === node.id ? 'active' : ''} key={node.id} onClick={() => { setSelectedNode(node.id); setStockPage(1); }}>
								{node.name} <span>{node.candidate_count ?? node.stocks.length}只</span>
							</button>
						))}
					</section>

					<section className="stock-board">
						<div className="board-heading">
							<div>
								<h3>主线个股梯队</h3>
								<p>综合多日高度、启动时序、持续性、关注度、主线影响代理和分歧承接。</p>
							</div>
							{historyState === 'ready' && historyErrorSymbols.size === 0 ? null : (
								<div className={`history-status ${historyState}`}>
									<History size={14} aria-hidden="true" />
									<span>{historyStatusLabel(historyState, historyReadyCount, historySymbols.length)}</span>
									{historyErrorSymbols.size > 0 && <button type="button" onClick={history.retry}>重试失败项</button>}
								</div>
							)}
						</div>
						<div className="stock-controls">
							<label><span>涨跌幅制度</span><select value={stockLane} onChange={(event) => { setStockLane(event.target.value as ThemeScreenLane); setStockPage(1); }}><option value="all">全部</option><option value="10cm">10cm</option><option value="20cm">20cm</option><option value="30cm">30cm</option></select></label>
							<label><span>排序</span><select value={stockSort} onChange={(event) => { setStockSort(event.target.value as ThemeScreenSort); setStockPage(1); }}><option value="rank_score">{constituentsComplete ? '全池领导力' : '来源优先顺序'}</option><option value="change_percent">当日涨幅</option><option value="amount">成交额</option><option value="limit_up_streak">连板高度</option></select></label>
							<label className="stock-search">
								<Search size={16} aria-hidden="true" />
								<input value={stockQuery} onChange={(event) => setStockQuery(event.target.value)} placeholder="搜索完整候选池中的代码、名称或细分" />
							</label>
						</div>
						<div className="stock-table-wrap">
							<table className="stock-table">
								<thead>
									<tr>
										<th>身份</th><th>股票</th><th>阶段</th><th>领导力</th><th>可交易</th><th>近5日</th><th>当日</th><th>所属细分</th>
									</tr>
								</thead>
								<tbody>
									{visibleStocks.map((stock) => {
										const metricsReady = Boolean(leadershipHistories[stock.symbol]?.length);
										const metricsFailed = historyErrorSymbols.has(stock.symbol);
										return <tr
											key={stock.symbol}
											className={stock.symbol === selectedStock?.symbol ? 'selected' : ''}
											onClick={() => {
												setSelectedSymbol(stock.symbol);
											}}
										>
											<td>{metricsReady ? <RoleBadge role={stock.role} regime={stock.limit_regime} /> : <span className="role-badge watch">{stock.rank_role || '待计算'}</span>}</td>
											<td><strong>{stock.name}</strong><small>{stock.symbol}{stock.live ? ' · 实时' : ''}</small></td>
											<td>{metricsReady ? <StateBadge state={stock.state} /> : <MetricPending failed={metricsFailed} />}</td>
											<td>{metricsReady ? <ScoreCell value={stock.leader_score} /> : <MetricPending failed={metricsFailed} />}</td>
											<td>{metricsReady ? <ScoreCell value={stock.tradability_score} /> : <MetricPending failed={metricsFailed} />}</td>
											<td className={metricsReady ? toneForValue(stock.metrics.return_5d) : undefined}>{metricsReady ? formatPercent(stock.metrics.return_5d) : <MetricPending failed={metricsFailed} />}</td>
											<td className={toneForValue(stock.change_percent)}>{stock.live || stock.price > 0 ? formatPercent(stock.change_percent) : '--'}</td>
											<td><span className="node-tags">{stock.nodes.slice(0, 2).join(' / ')}</span></td>
										</tr>
									})}
									{themeState === 'loading' && !visibleStocks.length && <TableSkeleton />}
								</tbody>
							</table>
							{themeState === 'error' && <EmptyState icon={<Server size={22} />} title="主线成分加载失败" detail="保留趋势总览，刷新后重试关联个股数据。" />}
							{themeState === 'ready' && constituentsComplete && !visibleStocks.length && <EmptyState icon={<Search size={22} />} title="没有匹配个股" detail="更换细分节点或清空搜索条件。" />}
						</div>
						{constituents.error && <p className="load-notice">{constituents.error} <button type="button" onClick={() => setThemeRefreshKey(key => key + 1)}>重试成分</button></p>}
						<div className="stock-pagination" aria-label="题材个股分页">
							<span>{constituentsComplete ? `共 ${stockPagination.total} 只 · 每页 ${stockPagination.page_size} 只` : `已加载 ${visibleStocks.length} 只 · 完整成分${constituents.fetching ? '更新中' : '暂不可用'}`}</span>
							<div>
								<button type="button" disabled={!constituentsComplete || stockPage <= 1 || constituents.fetching} onClick={() => setStockPage((current) => Math.max(1, current - 1))}>上一页</button>
								<strong>{constituentsComplete ? `${stockPagination.page}/${stockPagination.total_pages || 1}` : '--'}</strong>
								<button type="button" disabled={!constituentsComplete || !stockPagination.has_more || constituents.fetching} onClick={() => setStockPage((current) => current + 1)}>下一页</button>
							</div>
						</div>
					</section>
				</section>

				<aside className="stock-detail">
					<section className="detail-panel chart-panel">
						<div className="detail-heading">
							<div>
								<h3>{selectedStock?.name || '选择个股'}</h3>
								<small>{selectedStock?.symbol || '--'}</small>
							</div>
							{selectedStock && (
								<div className={`quote-block ${toneForValue(selectedStock.change_percent)}`}>
									<strong>{selectedStock.price > 0 ? formatNumber(selectedStock.price) : '--'}</strong>
									<span>{selectedStock.live || selectedStock.price > 0 ? formatPercent(selectedStock.change_percent) : '--'}</span>
								</div>
							)}
						</div>
						{selectedStock && !visibleStocks.some(stock => stock.symbol === selectedStock.symbol) && <p className="load-notice">当前选择不在本页筛选结果中。</p>}
						<CandlestickChart lines={kLines} state={klineState} />
						{selectedHistoryFailed && <p className="load-notice">日 K 更新失败 <button type="button" onClick={history.retry}>重试</button></p>}
						{selectedStock && (selectedHistoryReady
							? <StockSnapshot stock={selectedStock} />
							: <MetricLoadingPanel failed={selectedHistoryFailed} />)}
					</section>

					<ThemeIndexPanel config={config} theme={activeOverview} refreshKey={themeRefreshKey} />

					<section className="detail-panel identity-panel">
						<div className="panel-label"><Target size={16} aria-hidden="true" />龙头身份模型</div>
						{selectedHistoryReady && (!constituentsComplete || historyState !== 'ready') && <p className="load-notice">当前为部分样本结果，其他个股数据到齐后继续更新。</p>}
						{selectedStock && selectedHistoryReady && selectedStock.metrics.history_days < 15 && <p className="load-notice">历史不足 15 个交易日，指标仅供参考。</p>}
						{selectedStock && selectedHistoryReady ? (
							<>
								<div className="identity-row">
									<div><RoleBadge role={selectedStock.role} regime={selectedStock.limit_regime} /><ConfirmationBadge level={selectedStock.confirmation} /></div>
									<StateBadge state={selectedStock.state} />
								</div>
								<div className="leadership-score-grid">
									<LeadershipScore label="领导力" value={selectedStock.leader_score} icon={<Target size={14} />} />
									<LeadershipScore label="可交易性" value={selectedStock.tradability_score} icon={<Gauge size={14} />} />
									<LeadershipScore label="置信度" value={Math.round(selectedStock.confidence * 100)} suffix="%" icon={<ShieldCheck size={14} />} />
								</div>
								<LeadershipBreakdown stock={selectedStock} />
								<div className="evidence-section">
									<strong>支持证据</strong>
									<ul>{selectedStock.evidence.map((item) => <li key={item}>{item}</li>)}</ul>
								</div>
								<div className="identity-tags">{selectedStock.nodes.map((node) => <span key={node}>{node}</span>)}</div>
								<div className="risk-section">
									<strong><ShieldAlert size={14} aria-hidden="true" />确认限制</strong>
									<ul>{selectedStock.risks.map((item) => <li key={item}>{item}</li>)}</ul>
								</div>
							</>
						) : selectedStock ? <MetricLoadingPanel failed={selectedHistoryFailed} /> : <p>从个股梯队中选择股票查看。</p>}
					</section>

				</aside>
			</div>
			</> : workspaceMode === 'limit-up' ? <LimitUpWorkspace config={config} data={limitUpData} state={limitUpState} error={limitUpError} emotionData={marketEmotionData} emotionState={marketEmotionState} emotionError={marketEmotionError} progress={limitUp.ladder.progress} onRefresh={refreshLimitUpWorkspace} onOpenMastery={() => setMasteryOpen(true)} /> : workspaceMode === 'reviews' ? <ReviewDiary onOpenNotificationSettings={() => { setSettingsInitialSection('notifications'); setSettingsOpen(true); }} config={config} refreshKey={reviewRefreshKey} /> : workspaceMode === 'stock-ai' ? <StockAIAnalysisWorkspace config={config} refreshKey={stockAIRefreshKey} settingsVersion={settingsVersion} mode={stockAIWorkspaceMode} onModeChange={setStockAIWorkspaceMode} initialAnalysis={stockAIInitialAnalysis} onInitialAnalysisConsumed={() => setStockAIInitialAnalysis(null)} onAskAI={askStockAnalysisAI} onOpenSettings={() => setSettingsOpen(true)} /> : workspaceMode === 'portfolio-inspection' ? <PortfolioInspectionWorkspace onOpenNotificationSettings={() => { setSettingsInitialSection('notifications'); setSettingsOpen(true); }} config={config} refreshKey={portfolioInspectionRefreshKey} onOpenSettings={() => setSettingsOpen(true)} onOpenStockAnalysis={openPortfolioStockAnalysis} /> : workspaceMode === 'trader-models' ? <TraderModelsWorkspace config={config} refreshKey={traderModelsRefreshKey} /> : workspaceMode === 'monitor' ? <MonitorWorkspace config={config} refreshKey={monitorRefreshKey} onOpenMarketIndexes={() => switchWorkspace('market', 'core-indexes')} onOpenNotificationSettings={() => { setSettingsInitialSection('notifications'); setSettingsOpen(true); }} /> : workspaceMode === 'market' ? <MarketOverviewWorkspace config={config} refreshKey={marketRefreshKey} onAskAI={askMarketAI} /> : null}
			{aiWorkspaceMounted && <AIChatWorkspace config={config} refreshKey={aiRefreshKey} hidden={workspaceMode !== 'ai'} initialPrompt={aiPrefill} initialAnalysisID={aiAnalysisID} onInitialPromptConsumed={() => { setAIPrefill(''); setAIAnalysisID(undefined); }} onOpenSettings={() => setSettingsOpen(true)} />}

			<footer className="data-footer">
				<div><Wifi size={15} aria-hidden="true" /><span>{config?.backendUrl || '连接本地数据服务中'}</span></div>
					<div><Radio size={15} aria-hidden="true" /><span>{workspaceMode === 'cockpit' ? 'AI 总控台各卡片标注数据源与更新时间 · AI 总控简报只读取页面已加载的汇总数据，不构成投资建议' : workspaceMode === 'themes' ? '题材与龙一至龙五：开盘啦 · 实时行情：新浪 · 沪深 K 线与领导力：通达信优先' : workspaceMode === 'limit-up' ? '当日涨停池与逐股题材：开盘啦优先 · 历史梯队、缺失股票与行情字段：东方财富补充 · 默认剔除ST' : workspaceMode === 'reviews' ? '复盘文章：本地 SQLite 归档 · 原文观点不代表系统结论' : workspaceMode === 'stock-ai' ? '沪深股票 K 线：通达信优先 · ETF 行情：东方财富/新浪 · ETF 档案与净值：天天基金 · AI 基于冻结证据研究' : workspaceMode === 'portfolio-inspection' ? '复用成功个股研究 · AI 按统一标准评估组合 · 事实与评分均可追溯' : workspaceMode === 'trader-models' ? '游资模型·学总看市场：沪深14周期K线通达信优先 · 全市场宽度与情绪取本地汇总快照 · 规则引擎0 Token实时计算 · 仅供结构研究参考' : workspaceMode === 'monitor' ? '行情与快照：东方财富/新浪 · 异动口径：交易所异常波动标准 · 通知：飞书/钉钉 · 提示不构成投资建议' : workspaceMode === 'market' ? '沪深指数：通达信优先 · 行业强度：腾讯/东方财富 · 资金与领涨标的：新浪/东方财富 · 龙虎榜、公告与研报：东方财富 · 盘面快讯：财联社 · AI 只读取带时间和来源的证据' : workspaceMode === 'token-usage' ? '真实用量来自模型返回的 usage · 本地估算单独记录，不并入真实总量' : '模型请求由本地后端转发 · API Key 不会暴露给页面 · 对话历史保存在当前设备'}</span></div>
			</footer>
			</div>
			{masteryOpen && <TradingMasteryDialog config={config} onAskAI={askMasteryAI} onClose={closeMastery} />}
			<ConfirmDialogHost />
			<SettingsDrawer config={config} open={settingsOpen} initialSection={settingsInitialSection} onClose={() => { setSettingsOpen(false); setSettingsInitialSection(undefined); }} onSaved={() => { setSettingsSavedNotice((current) => current + 1); setAIRefreshKey((current) => current + 1); setSettingsVersion((current) => current + 1); }} />
			{settingsSavedNotice > 0 && <div className="settings-save-notice" role="status"><CheckCircle2 size={22} aria-hidden="true" /><span>保存成功</span></div>}
			{/* 全局触发提醒：不在任何工作区内部，切到哪个页面都会从顶部滑下来。 */}
			<MonitorAlertToast config={config} onOpenMonitor={() => { setWorkspaceMode('monitor'); setMonitorRefreshKey((current) => current + 1); }} />
		</main>
	);
}

function Metric({ label, value, sub, tone = '' }: { label: string; value: string; sub?: string; tone?: string }) {
	return <div className="theme-metric"><span>{label}</span><strong className={tone}>{value}</strong>{sub && <small>{sub}</small>}</div>;
}

function RoleBadge({ role, regime }: { role: StockRole; regime?: ThemeStock['limit_regime'] }) {
	const roleClass: Record<StockRole, string> = {
		'高度龙头候选': 'leader',
		'先锋候选': 'pioneer',
		'容量核心候选': 'capacity',
		'补涨候选': 'catchup',
		'核心候选': 'core',
		'中位跟随': 'middle',
		'低位观察': 'watch',
		'掉队': 'lagging',
	};
	return <span className={`role-badge ${roleClass[role]}`}>{regime && <em>{regime}</em>}<span className="role-badge-label">{role}</span></span>;
}

function StateBadge({ state }: { state: ThemeStock['state'] }) {
	return <span className={`state-badge state-${state}`}>{state}</span>;
}

function ConfirmationBadge({ level }: { level: ThemeStock['confirmation'] }) {
	return <span className={`confirmation-badge confirmation-${level}`}>{level}</span>;
}

function ScoreCell({ value }: { value: number }) {
	return (
		<div className="score-cell" aria-label={`${value}分`}>
			<strong>{value}</strong>
			<span><i style={{ width: `${value}%` }} /></span>
		</div>
	);
}

function MetricPending({ failed = false }: { failed?: boolean }) {
	return (
		<span className={`metric-pending ${failed ? 'failed' : ''}`} aria-label={failed ? '指标计算失败' : '指标计算中'} title={failed ? '指标计算失败' : '指标计算中'}>
			{failed ? '--' : <LoaderCircle size={15} aria-hidden="true" />}
		</span>
	);
}

function MetricLoadingPanel({ failed = false }: { failed?: boolean }) {
	return (
		<div className={`metric-loading-panel ${failed ? 'failed' : ''}`}>
			{failed ? <Server size={18} aria-hidden="true" /> : <LoaderCircle className="spin" size={18} aria-hidden="true" />}
			<span>{failed ? '多日指标暂不可用' : '正在计算 5 日涨幅与领导力指标'}</span>
		</div>
	);
}

function LeadershipScore({
	label,
	value,
	suffix = '',
	icon,
}: {
	label: string;
	value: number;
	suffix?: string;
	icon: React.ReactNode;
}) {
	return (
		<div className="leadership-score">
			<span>{icon}{label}</span>
			<strong>{value}{suffix}</strong>
			<i><b style={{ width: `${value}%` }} /></i>
		</div>
	);
}

function LeadershipBreakdown({ stock }: { stock: ThemeStock }) {
	const dimensions: Array<[string, number]> = [
		['高度强度', stock.breakdown.height],
		['启动时序', stock.breakdown.timing],
		['持续性', stock.breakdown.persistence],
		['市场关注', stock.breakdown.attention],
		['影响代理', stock.breakdown.influence_proxy],
		['分歧承接', stock.breakdown.resilience],
		['题材纯度', stock.breakdown.purity],
	];
	return (
		<div className="leadership-breakdown" aria-label="龙头评分构成">
			{dimensions.map(([label, value]) => (
				<div key={label}><span>{label}</span><i><b style={{ width: `${value}%` }} /></i><strong>{value}</strong></div>
			))}
		</div>
	);
}

function StockSnapshot({ stock }: { stock: ThemeStock }) {
	return (
		<div className="stock-snapshot">
			<div><span>近5日</span><strong className={toneForValue(stock.metrics.return_5d)}>{formatPercent(stock.metrics.return_5d)}</strong></div>
			<div><span>20日位置</span><strong>{stock.metrics.position_20d.toFixed(0)}%</strong></div>
			<div><span>最高连板</span><strong>{stock.metrics.max_limit_streak_20d || '--'}</strong></div>
		</div>
	);
}

function CandlestickChart({ lines, state }: { lines: KLine[]; state: LoadState }) {
	if (state === 'loading') {
		return <div className="chart-placeholder"><RefreshCw className="spin" size={20} /><span>加载日 K 数据</span></div>;
	}
	if (!lines.length) {
		return <div className="chart-placeholder"><BarChart3 size={22} /><span>{state === 'error' ? '日 K 数据暂不可用' : '选择个股查看日 K'}</span></div>;
	}
	const sorted = [...lines].sort((a, b) => new Date(a.time).getTime() - new Date(b.time).getTime());
	const width = 640;
	const height = 278;
	const chartTop = 18;
	const chartBottom = 200;
	const volumeTop = 220;
	const volumeBottom = 258;
	const labelWidth = 52;
	const plotWidth = width - labelWidth;
	const minPrice = Math.min(...sorted.map((line) => line.low));
	const maxPrice = Math.max(...sorted.map((line) => line.high));
	const priceRange = Math.max(maxPrice - minPrice, 0.01);
	const maxVolume = Math.max(...sorted.map((line) => line.volume), 1);
	const step = plotWidth / sorted.length;
	const bodyWidth = Math.max(2, Math.min(7, step * 0.58));
	const priceY = (value: number) => chartBottom - ((value - minPrice) / priceRange) * (chartBottom - chartTop);
	const volumeY = (value: number) => volumeBottom - (value / maxVolume) * (volumeBottom - volumeTop);
	const priceTicks = Array.from({ length: 5 }, (_, index) => maxPrice - (priceRange * index) / 4);
	const labelIndexes = [0, Math.floor((sorted.length - 1) / 2), sorted.length - 1];

	return (
		<div className="candlestick-wrap">
			<svg className="candlestick" viewBox={`0 0 ${width} ${height}`} role="img" aria-label={`最近 ${sorted.length} 个交易日的日 K 线和成交量`}>
				{priceTicks.map((tick) => {
					const y = priceY(tick);
					return <g key={tick}><line className="chart-grid" x1="0" x2={plotWidth} y1={y} y2={y} /><text className="chart-label" x={width - 4} y={y + 4} textAnchor="end">{tick.toFixed(2)}</text></g>;
				})}
				{sorted.map((line, index) => {
					const x = index * step + step / 2;
					const rising = line.close >= line.open;
					const top = priceY(Math.max(line.open, line.close));
					const bottom = priceY(Math.min(line.open, line.close));
					return (
						<g className={rising ? 'candle-up' : 'candle-down'} key={`${line.time}-${index}`}>
							<line x1={x} x2={x} y1={priceY(line.high)} y2={priceY(line.low)} />
							<rect x={x - bodyWidth / 2} y={top} width={bodyWidth} height={Math.max(bottom - top, 1.5)} />
							<rect className="volume-bar" x={x - bodyWidth / 2} y={volumeY(line.volume)} width={bodyWidth} height={volumeBottom - volumeY(line.volume)} />
						</g>
					);
				})}
				{labelIndexes.map((index) => {
					const line = sorted[index];
					return <text className="chart-label" x={index * step + step / 2} y={height - 4} textAnchor={index === 0 ? 'start' : index === sorted.length - 1 ? 'end' : 'middle'} key={line.time}>{formatDate(line.time)}</text>;
				})}
			</svg>
		</div>
	);
}

function EmptyState({ icon, title, detail }: { icon: React.ReactNode; title: string; detail: string }) {
	return <div className="empty-state">{icon}<strong>{title}</strong><span>{detail}</span></div>;
}

function RailSkeleton() {
	return <>{Array.from({ length: 6 }, (_, index) => <div className="theme-skeleton" key={index}><span /><i /></div>)}</>;
}

function TableSkeleton() {
	return <>{Array.from({ length: 6 }, (_, index) => <tr className="table-skeleton" key={index}><td colSpan={8}><span /></td></tr>)}</>;
}

function mergeQuotes(current: QuoteLookup, quotes: Quote[]): QuoteLookup {
	const next = { ...current };
	for (const quote of quotes) {
		next[quote.symbol] = {
			price: quote.price,
			change: quote.change,
			change_percent: quote.change_percent,
		};
	}
	return next;
}

function toneForValue(value?: number): 'up' | 'down' | 'flat' {
	if (typeof value !== 'number' || value === 0) {
		return 'flat';
	}
	return value > 0 ? 'up' : 'down';
}

function formatNumber(value?: number) {
	return typeof value === 'number' && Number.isFinite(value) ? value.toFixed(2) : '--';
}

function formatPercent(value?: number) {
	return typeof value === 'number' && Number.isFinite(value) ? `${value >= 0 ? '+' : ''}${value.toFixed(2)}%` : '--';
}

function formatRatio(value: number) {
	return `${Math.round(value * 100)}%`;
}

function formatMoney(value?: number) {
	if (typeof value !== 'number' || !Number.isFinite(value)) {
		return '--';
	}
	const absolute = Math.abs(value);
	if (absolute >= 100_000_000) {
		return `${(value / 100_000_000).toFixed(2)}亿`;
	}
	if (absolute >= 10_000) {
		return `${(value / 10_000).toFixed(0)}万`;
	}
	return value.toFixed(0);
}

function formatTime(value?: string) {
	if (!value) {
		return '--:--';
	}
	return new Date(value).toLocaleTimeString('zh-CN', { hour: '2-digit', minute: '2-digit' });
}

function sourceCategoryLabel(category: string) {
	const labels: Record<string, string> = {
		theme: '题材',
		leaders: '龙头榜单',
		'limit-up': '涨停池',
		concept: '概念归因',
		quote: '实时行情',
		kline: 'K 线',
		f10: '公司资料',
		report: '研报',
		'money-flow': '资金流',
		index: '指数',
		hk: '港股',
		news: '资讯',
		calendar: '日历',
		basic: '基础资料',
		daily: '日线',
	};
	return category.split(',').map((item) => labels[item.trim()] || item.trim()).filter(Boolean).join(' · ');
}

function formatSourceStrength(value?: number) {
	if (typeof value !== 'number' || !Number.isFinite(value)) {
		return '--';
	}
	if (Math.abs(value) >= 10_000) {
		return (value / 10_000).toFixed(1) + '万';
	}
	return value.toFixed(0);
}

function formatDate(value: string) {
	return new Date(value).toLocaleDateString('zh-CN', { month: '2-digit', day: '2-digit' });
}

function historyStatusLabel(state: LoadState | 'partial', ready: number, total: number) {
	switch (state) {
		case 'loading': return total > 0 ? `多日指标 ${ready}/${total}` : '准备多日指标';
		case 'ready': return '多日身份已计算';
		case 'error': return '多日数据暂不可用';
		case 'partial': return `多日指标已完成 ${ready}/${total}，部分暂不可用`;
		case 'idle':
		default: return '等待多日数据';
	}
}
