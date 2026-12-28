import {
	Activity,
	AlertTriangle,
	BarChart3,
	Bot,
	BookMarked,
	Building2,
	ChartCandlestick,
	ChartSpline,
	ChevronDown,
	Clock3,
	Database,
	ExternalLink,
	FileSearch,
	Landmark,
	LoaderCircle,
	Megaphone,
	Newspaper,
	Radar,
	RefreshCw,
	SearchCheck,
	Sparkles,
	TrendingUp,
} from 'lucide-react';
import type { ReactNode } from 'react';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { sourceSummaryLabel, sourceHealthSummary } from '../lib/source-health';
import type {
	BackendConfig,
	LimitUpLadderData,
	MarketBillboardDetail,
	MarketBillboardItem,
	MarketFundFlow,
	MarketIndexSeries,
	MarketIndexSnapshot,
	MarketIndustryMomentum,
	MarketMarginPoint,
	MarketFuturesPositionSeries,
	MarketFuturesMembers,
	MarketFuturesConsensus,
	MarketResearchDetail,
	MarketResearchItem,
	NewsItem,
	SourceHealth,
	SourceMeta,
	ThemeOverview,
} from '../lib/backend';
import { formatArticleParagraphs, isIndentedParagraph } from '../lib/article';
import { requestJSON } from '../lib/backend';
import { formatFuturesOpeningHands } from '../lib/futures-position';
import {
	type MarketOverviewView,
	buildMarketBillboardPrompt,
	buildMarketModulePrompt,
	buildMarketPulsePrompt,
	findMarketOverviewModule,
	marketOverviewGroups,
	resolveMarketOverviewView,
} from '../lib/market-overview';
import {
	BillboardView,
	type BillboardDetailEntry,
	type ResearchDetailEntry,
	CoreIndexView,
	FundFlowView,
	IndustryMomentumView,
	MarginBalanceView,
	FuturesPositionView,
	ModuleState,
	ResearchView,
} from './market/MarketDataViews';
import { SectorFlowWorkspace } from './SectorFlowWorkspace';
import { ThemeLibraryWorkspace } from './ThemeLibraryWorkspace';
import { ETFSubscriptionView } from './market/ETFSubscriptionView';
import { IntradayResonanceView } from './market/IntradayResonanceView';

type Props = {
	config: BackendConfig | null;
	refreshKey: number;
	onAskAI: (prompt: string) => void;
};

type LoadState = 'idle' | 'loading' | 'ready' | 'error';
const moduleIcons = {
	pulse: Newspaper,
	'core-indexes': ChartCandlestick,
	'intraday-resonance': Radar,
	'sector-flow': Activity,
	'national-team': Landmark,
	'industry-momentum': TrendingUp,
	'industry-flow': Building2,
	'theme-flow': Sparkles,
	'stock-flow': Activity,
	'margin-balance': ChartSpline,
	'futures-position': ChartSpline,
	billboard: Landmark,
	announcements: Megaphone,
	'institution-reports': FileSearch,
	'industry-research': SearchCheck,
	'theme-library': BookMarked,
} satisfies Record<MarketOverviewView, typeof Newspaper>;

export function MarketOverviewWorkspace({ config, refreshKey, onAskAI }: Props) {
	const [activeView, setActiveView] = useState<MarketOverviewView>(() => resolveMarketOverviewView(window.location.hash));
	const [sectorFlowRefreshKey, setSectorFlowRefreshKey] = useState(0);
	const [themeLibraryRefreshKey, setThemeLibraryRefreshKey] = useState(0);
	const [nationalTeamRefreshKey, setNationalTeamRefreshKey] = useState(0);
	const [resonanceRefreshKey, setResonanceRefreshKey] = useState(0);
	const [news, setNews] = useState<NewsItem[]>([]);
	const [themes, setThemes] = useState<ThemeOverview[]>([]);
	const [themeMeta, setThemeMeta] = useState<SourceMeta | null>(null);
	const [sources, setSources] = useState<SourceHealth[]>([]);
	const [pulseState, setPulseState] = useState<LoadState>('idle');
	const [pulseError, setPulseError] = useState('');
	const [moduleState, setModuleState] = useState<LoadState>('idle');
	const [moduleError, setModuleError] = useState('');
	const [moduleMeta, setModuleMeta] = useState<SourceMeta | null>(null);
	const [lastUpdated, setLastUpdated] = useState('');
	const [indexes, setIndexes] = useState<MarketIndexSnapshot[]>([]);
	const [selectedIndexID, setSelectedIndexID] = useState('sse');
	const [indexSeries, setIndexSeries] = useState<MarketIndexSeries | null>(null);
	const [seriesLoading, setSeriesLoading] = useState(false);
	const [industries, setIndustries] = useState<MarketIndustryMomentum[]>([]);
	const [flows, setFlows] = useState<MarketFundFlow[]>([]);
	const [flowDirections, setFlowDirections] = useState<Record<'industry' | 'theme' | 'stock', 'inflow' | 'outflow'>>({ industry: 'inflow', theme: 'inflow', stock: 'inflow' });
	const flowRequestID = useRef(0);
	const flowDirection = isFlowView(activeView) ? flowDirections[flowDimension(activeView)] : 'inflow';
	const flowSort = isFlowView(activeView) ? flowDirection : 'net';
	const [margins, setMargins] = useState<MarketMarginPoint[]>([]);
	const [marginLimit, setMarginLimit] = useState(120);
	const [futuresPosition, setFuturesPosition] = useState<MarketFuturesPositionSeries | null>(null);
	const [futuresMembers, setFuturesMembers] = useState<MarketFuturesMembers | null>(null);
	const [futuresVariety, setFuturesVariety] = useState('IF');
	const [futuresConsensus, setFuturesConsensus] = useState<MarketFuturesConsensus | null>(null);
	const [billboard, setBillboard] = useState<MarketBillboardItem[]>([]);
	const [billboardDetails, setBillboardDetails] = useState<Record<string, BillboardDetailEntry>>({});
	const [researchDetails, setResearchDetails] = useState<Record<string, ResearchDetailEntry>>({});
	const [tradeDate, setTradeDate] = useState('');
	const [research, setResearch] = useState<MarketResearchItem[]>([]);
	const [searchDraft, setSearchDraft] = useState('');
	const [submittedQuery, setSubmittedQuery] = useState('');
	const [announcementCategory, setAnnouncementCategory] = useState('all');
	const [aiPreparing, setAIPreparing] = useState(false);
	const activeModule = useMemo(() => findMarketOverviewModule(activeView), [activeView]);

	const loadPulse = useCallback(async () => {
		if (!config) {
			setPulseState('error');
			setPulseError('后端尚未连接');
			return;
		}
		setPulseState('loading');
		setPulseError('');
		const [newsResult, themeResult, sourceResult] = await Promise.allSettled([
			requestJSON<{ data: NewsItem[] }>(config, '/api/v1/market/news?source=cls&limit=30'),
			requestJSON<{ data: ThemeOverview[]; meta: SourceMeta }>(config, '/api/v1/themes/overview'),
			requestJSON<{ sources: SourceHealth[] }>(config, '/api/v1/sources'),
		]);

		let successes = 0;
		const errors: string[] = [];
		if (newsResult.status === 'fulfilled') {
			setNews(newsResult.value.data);
			successes += 1;
		} else errors.push(errorMessage(newsResult.reason, '市场快讯加载失败'));
		if (themeResult.status === 'fulfilled') {
			setThemes(themeResult.value.data);
			setThemeMeta(themeResult.value.meta);
			successes += 1;
		} else errors.push(errorMessage(themeResult.reason, '题材快照加载失败'));
		if (sourceResult.status === 'fulfilled') {
			setSources(sourceResult.value.sources);
			successes += 1;
		} else errors.push(errorMessage(sourceResult.reason, '数据源状态加载失败'));
		setLastUpdated(new Date().toISOString());
		setPulseError(errors.join('；'));
		setPulseState(successes > 0 ? 'ready' : 'error');
	}, [config]);

	const loadModule = useCallback(async () => {
		const requestID = ++flowRequestID.current;
		if (!config || activeView === 'pulse' || activeView === 'sector-flow' || activeView === 'theme-library' || activeView === 'national-team' || activeView === 'intraday-resonance') return;
		setModuleState('loading');
		setModuleError('');
		if (isFlowView(activeView)) {
			setFlows([]);
			setModuleMeta(null);
		}
		try {
			if (activeView === 'core-indexes') {
				const payload = await requestJSON<{ data: MarketIndexSnapshot[]; meta: SourceMeta }>(config, '/api/v1/market/indexes?scope=core');
				setIndexes(payload.data);
				setModuleMeta(payload.meta);
				setSelectedIndexID((current) => payload.data.some((item) => item.id === current) ? current : payload.data[0]?.id || '');
			} else if (activeView === 'industry-momentum') {
				const payload = await requestJSON<{ data: MarketIndustryMomentum[]; meta: SourceMeta }>(config, '/api/v1/market/industries?limit=80');
				setIndustries(payload.data);
				setModuleMeta(payload.meta);
			} else if (isFlowView(activeView)) {
				const dimension = flowDimension(activeView);
				const payload = await requestJSON<{ data: MarketFundFlow[]; meta: SourceMeta }>(config, `/api/v1/market/flows?dimension=${dimension}&sort=${flowSort}&limit=100`);
				if (requestID !== flowRequestID.current) return;
				const netField = !payload.meta.available_fields?.length || payload.meta.available_fields.includes('net_inflow') ? 'net_inflow' : 'main_net_inflow';
				setFlows(payload.data.filter((item) => flowSort === 'outflow' ? item[netField] < 0 : item[netField] > 0));
				setModuleMeta(payload.meta);
			} else if (activeView === 'margin-balance') {
				const payload = await requestJSON<{ data: MarketMarginPoint[]; meta: SourceMeta }>(config, `/api/v1/market/margin-balance?limit=${marginLimit}`);
				setMargins(payload.data);
				setModuleMeta(payload.meta);
			} else if (activeView === 'futures-position') {
				setFuturesConsensus(null);
				setFuturesMembers(null);
				const varieties = ['IF', 'IH', 'IC', 'IM'];
				const [consensusPayload, positionResults] = await Promise.all([
					requestJSON<{ data: MarketFuturesConsensus }>(config, '/api/v1/market/futures-consensus').catch(() => null),
					Promise.allSettled(varieties.map((item) => requestJSON<{ data: MarketFuturesPositionSeries; meta: SourceMeta }>(config, `/api/v1/market/futures-position?variety=${item}&limit=60`))),
				]);
				setFuturesConsensus(consensusPayload?.data || null);
				const selectedResult = positionResults[varieties.indexOf(futuresVariety)];
				if (!selectedResult || selectedResult.status !== 'fulfilled') throw selectedResult?.reason || new Error(`${futuresVariety}期指持仓加载失败`);
				const payload = selectedResult.value;
				setFuturesPosition({ ...payload.data, meta: payload.meta });
				setModuleMeta(payload.meta);
				const seriesEntries = positionResults.flatMap((result) => result.status === 'fulfilled' && result.value.data.rows.length ? [result.value.data] : []);
				const memberResults = await Promise.allSettled(seriesEntries.map(async (series) => {
					const latest = series.rows.at(-1);
					if (!latest || !series.contract_code) throw new Error(`${series.variety}会员明细不可用`);
					const memberPayload = await requestJSON<{ data: MarketFuturesMembers }>(config, `/api/v1/market/futures-members?contract=${encodeURIComponent(series.contract_code)}&trade_date=${encodeURIComponent(latest.trade_date)}`);
					return { series, members: memberPayload.data };
				}));
				const successfulMembers = memberResults.flatMap((result) => result.status === 'fulfilled' ? [result.value] : []);
				setFuturesMembers(successfulMembers.find((entry) => entry.series.variety === futuresVariety)?.members || null);
			} else if (activeView === 'billboard') {
				const query = tradeDate ? `&trade_date=${encodeURIComponent(tradeDate)}` : '';
				const payload = await requestJSON<{ data: MarketBillboardItem[]; meta: SourceMeta }>(config, `/api/v1/market/billboard?limit=100${query}`);
				setBillboard(payload.data);
				setBillboardDetails({});
				setModuleMeta(payload.meta);
			} else {
				const params = new URLSearchParams({ limit: '80' });
				if (submittedQuery) params.set('q', submittedQuery);
				let endpoint = '/api/v1/research/announcements';
				if (activeView === 'announcements') params.set('category', announcementCategory);
				if (activeView === 'institution-reports') endpoint = '/api/v1/research/institution-reports';
				if (activeView === 'industry-research') endpoint = '/api/v1/research/industries';
				const payload = await requestJSON<{ data: MarketResearchItem[]; meta: SourceMeta }>(config, `${endpoint}?${params.toString()}`);
				setResearch(payload.data);
				setModuleMeta(payload.meta);
			}
			setLastUpdated(new Date().toISOString());
			setModuleState('ready');
		} catch (error) {
			if (isFlowView(activeView) && requestID !== flowRequestID.current) return;
			setModuleError(errorMessage(error, `${activeModule.name}加载失败`));
			setModuleState('error');
		}
	}, [activeModule.name, activeView, announcementCategory, config, flowSort, futuresVariety, marginLimit, submittedQuery, tradeDate]);

	const changeFlowDirection = (direction: 'inflow' | 'outflow') => {
		if (!isFlowView(activeView) || direction === flowDirection) return;
		const dimension = flowDimension(activeView);
		flowRequestID.current++;
		setFlows([]);
		setModuleMeta(null);
		setModuleState('loading');
		setFlowDirections((current) => ({ ...current, [dimension]: direction }));
	};

	const requestBillboardDetail = useCallback(async (item: MarketBillboardItem) => {
		if (!config) throw new Error('后端尚未连接');
		const params = new URLSearchParams({ symbol: item.symbol, trade_date: item.trade_date, reason: item.reason });
		const payload = await requestJSON<{ data: MarketBillboardDetail; meta: SourceMeta }>(config, `/api/v1/market/billboard/detail?${params.toString()}`);
		return payload.data;
	}, [config]);

	const loadBillboardDetail = useCallback(async (item: MarketBillboardItem) => {
		if (!config) return;
		const key = billboardDetailKey(item);
		setBillboardDetails((current) => ({ ...current, [key]: { state: 'loading' } }));
		try {
			const detail = await requestBillboardDetail(item);
			setBillboardDetails((current) => ({ ...current, [key]: { state: 'ready', detail } }));
		} catch (error) {
			setBillboardDetails((current) => ({ ...current, [key]: { state: 'error', error: errorMessage(error, '买卖五席加载失败') } }));
		}
	}, [config, requestBillboardDetail]);

	const loadResearchDetail = useCallback(async (item: MarketResearchItem) => {
		if (!config) return;
		const key = `${item.kind}-${item.id}`;
		setResearchDetails((current) => ({ ...current, [key]: { state: 'loading' } }));
		const isAnnouncement = item.kind === 'announcement';
		try {
			const path = isAnnouncement
				? `/api/v1/research/announcement-content?id=${encodeURIComponent(item.id)}`
				: `/api/v1/research/report-content?kind=${item.kind === 'industry' ? 'industry' : 'stock'}&id=${encodeURIComponent(item.id)}`;
			const payload = await requestJSON<{ data: MarketResearchDetail; meta: SourceMeta }>(config, path);
			setResearchDetails((current) => ({ ...current, [key]: { state: 'ready', detail: payload.data } }));
		} catch (error) {
			console.warn('research detail failed', error);
			setResearchDetails((current) => ({ ...current, [key]: { state: 'error', error: isAnnouncement ? '公告正文暂不可用，请稍后重试' : '研报正文暂不可用，请稍后重试' } }));
		}
	}, [config]);

	useEffect(() => {
		if (activeView === 'pulse') void loadPulse();
		else void loadModule();
		return () => { flowRequestID.current++; };
	}, [activeView, loadModule, loadPulse, refreshKey]);

	useEffect(() => {
		if (!config || activeView !== 'core-indexes' || !selectedIndexID) return;
		let cancelled = false;
		setSeriesLoading(true);
		requestJSON<{ data: MarketIndexSeries }>(config, `/api/v1/market/index-series?id=${encodeURIComponent(selectedIndexID)}&period=day&limit=120`)
			.then((payload) => { if (!cancelled) setIndexSeries(payload.data); })
			.catch((error) => { if (!cancelled) { setIndexSeries(null); setModuleError(errorMessage(error, '指数走势加载失败')); } })
			.finally(() => { if (!cancelled) setSeriesLoading(false); });
		return () => { cancelled = true; };
	}, [activeView, config, refreshKey, selectedIndexID]);

	useEffect(() => {
		const onHashChange = () => {
			if (/^#sector-flow(?:[?&]|$)/.test(window.location.hash)) {
				window.history.replaceState(null, '', '#market/sector-flow');
			}
			if (window.location.hash.startsWith('#market')) setActiveView(resolveMarketOverviewView(window.location.hash));
		};
		onHashChange();
		window.addEventListener('hashchange', onHashChange);
		return () => window.removeEventListener('hashchange', onHashChange);
	}, []);

	const selectView = (view: MarketOverviewView) => {
		if (view !== activeView && isResearchView(view)) {
			setSearchDraft('');
			setSubmittedQuery('');
			setAnnouncementCategory('all');
		}
		setActiveView(view);
		setModuleError('');
		window.history.replaceState(null, '', `#market/${view}`);
	};

	const activeEvidence = useMemo(() => ({
		indexes: activeView === 'core-indexes' ? indexes : undefined,
		industries: activeView === 'industry-momentum' ? industries : undefined,
		flows: isFlowView(activeView) ? flows : undefined,
		margins: activeView === 'margin-balance' ? margins : undefined,
		futures: activeView === 'futures-position' && futuresPosition?.variety === futuresVariety ? futuresPosition : undefined,
		futuresConsensus: activeView === 'futures-position' ? futuresConsensus : undefined,
		billboard: activeView === 'billboard' ? billboard : undefined,
		research: isResearchView(activeView) ? research : undefined,
		meta: moduleMeta,
	}), [activeView, billboard, flows, futuresConsensus, futuresPosition, futuresMembers, futuresVariety, indexes, industries, margins, moduleMeta, research]);

	const hasEvidence = activeView === 'pulse'
		? Boolean(news.length || themes.length)
		: Boolean(activeEvidence.indexes?.length || activeEvidence.industries?.length || activeEvidence.flows?.length || activeEvidence.margins?.length || activeEvidence.futures?.rows?.length || activeEvidence.billboard?.length || activeEvidence.research?.length);

	const askAI = async () => {
		const asOf = formatDateTime(lastUpdated || new Date().toISOString());
		if (activeView !== 'billboard') {
			onAskAI(activeView === 'pulse' ? buildMarketPulsePrompt(news, themes, asOf) : buildMarketModulePrompt(activeView, activeEvidence, asOf));
			return;
		}
		if (!config || !billboard.length || aiPreparing) return;
		setAIPreparing(true);
		const evidenceItems = uniqueBillboardItems(billboard, 20);
		try {
			const [detailResults, limitUpResult] = await Promise.all([
				mapWithConcurrency(evidenceItems, 4, async (item) => {
					const key = billboardDetailKey(item);
					const existing = billboardDetails[key];
					if (existing?.state === 'ready' && existing.detail) return { key, detail: existing.detail };
					try {
						return { key, detail: await requestBillboardDetail(item) };
					} catch (error) {
						return { key, error: errorMessage(error, '买卖五席加载失败') };
					}
				}),
				requestJSON<{ data: LimitUpLadderData }>(config, '/api/v1/short-term/limit-up-ladder').then((payload) => payload.data).catch(() => null),
			]);
			const details: Record<string, MarketBillboardDetail | undefined> = Object.fromEntries(Object.entries(billboardDetails).filter(([, entry]) => entry.state === 'ready' && entry.detail).map(([key, entry]) => [key, entry.detail]));
			for (const result of detailResults) {
				if (result.detail) details[result.key] = result.detail;
			}
			setBillboardDetails((current) => {
				const next = { ...current };
				for (const result of detailResults) {
					if (result.detail) {
						next[result.key] = { state: 'ready', detail: result.detail };
					} else next[result.key] = { state: 'error', error: result.error };
				}
				return next;
			});
			onAskAI(buildMarketBillboardPrompt({ items: billboard, details, limitUp: limitUpResult, meta: moduleMeta }, asOf));
		} finally {
			setAIPreparing(false);
		}
	};

	const refreshing = activeView === 'pulse'
		? pulseState === 'loading'
		: activeView === 'theme-library' || activeView === 'national-team' || activeView === 'intraday-resonance'
			? false
			: activeView !== 'sector-flow' && moduleState === 'loading';
	const refresh = () => {
		if (activeView === 'sector-flow') setSectorFlowRefreshKey((current) => current + 1);
		else if (activeView === 'theme-library') setThemeLibraryRefreshKey((current) => current + 1);
		else if (activeView === 'national-team') setNationalTeamRefreshKey((current) => current + 1);
		else if (activeView === 'intraday-resonance') setResonanceRefreshKey((current) => current + 1);
		else if (activeView === 'pulse') void loadPulse();
		else void loadModule();
	};
	const submitResearch = () => {
		const next = searchDraft.trim();
		if (next === submittedQuery) void loadModule();
		else setSubmittedQuery(next);
	};

	return <section className="market-overview-workspace">
		<aside className="market-overview-nav" aria-label="行情总览功能">
			<header><BarChart3 size={18} /><div><span>MARKET OVERVIEW</span><strong>行情总览</strong></div></header>
			{marketOverviewGroups.map((group) => <section key={group.id}><h2>{group.name}</h2><div>{group.modules.map((module) => {
				const Icon = moduleIcons[module.id];
				return <button type="button" className={activeView === module.id ? 'active' : ''} onClick={() => selectView(module.id)} key={module.id}><Icon size={16} /><span><strong>{module.name}</strong><small>{module.description}</small></span></button>;
			})}</div></section>)}
		</aside>

		<div className={`market-overview-main${activeView === 'sector-flow' ? ' market-overview-sector-flow' : ''}`}>
			<header className="market-overview-hero">
				<div><span>{marketOverviewGroups.find((group) => group.modules.some((module) => module.id === activeView))?.name}</span><h2>{activeModule.name}</h2><p>{activeModule.description}</p></div>
				{activeView === 'futures-position' && <div className="market-futures-headline-stat" role="status"><span>当日四大期指多空单变化</span><strong>{moduleState === 'loading' ? '计算中…' : <FuturesHandsValue text={formatFuturesOpeningHands(futuresConsensus?.top20_net_long_change ?? null, true)} />}</strong><small>+ 多单 · − 空单 · 全部合约 · 前20会员{futuresConsensus?.trade_date ? ` · ${futuresConsensus.trade_date}` : ''}{!futuresConsensus && moduleState !== 'loading' ? ' · 共识数据不可用' : ''}</small></div>}
				{activeView === 'futures-position' && <div className="market-futures-headline-stat market-futures-citic-stat" role="status"><span>中信当日四大期指多空单变化</span><strong>{moduleState === 'loading' ? '计算中…' : <FuturesHandsValue text={formatFuturesOpeningHands(futuresConsensus?.citic_net_long_change ?? null, true)} />}</strong><small>+ 多单 · − 空单 · 中信期货(代客) · 全部合约{futuresConsensus?.trade_date ? ` · ${futuresConsensus.trade_date}` : ''}{!futuresConsensus ? ' · 共识数据不可用' : ''}</small></div>}
				<div>{activeView !== 'sector-flow' && activeView !== 'theme-library' && activeView !== 'national-team' && activeView !== 'intraday-resonance' && <button type="button" className="market-ai-button" onClick={() => void askAI()} disabled={!hasEvidence || aiPreparing}>{aiPreparing ? <LoaderCircle className="spin" size={16} /> : <Bot size={16} />}{aiPreparing ? '正在聚合席位与连板证据' : '交给 AI 解读'}</button>}<button type="button" className="market-refresh-button" onClick={refresh} disabled={refreshing}>{refreshing ? <LoaderCircle className="spin" size={16} /> : <RefreshCw size={16} />}刷新</button></div>
			</header>

			{activeView === 'intraday-resonance' ? <IntradayResonanceView config={config} refreshKey={refreshKey + resonanceRefreshKey} onAskAI={onAskAI} /> : activeView === 'national-team' ? <ETFSubscriptionView config={config} refreshKey={refreshKey + nationalTeamRefreshKey} onAskAI={onAskAI} /> : activeView === 'sector-flow' ? <SectorFlowWorkspace config={config} refreshKey={refreshKey + sectorFlowRefreshKey} onAskAI={onAskAI} /> : activeView === 'theme-library' ? <ThemeLibraryWorkspace config={config} refreshKey={refreshKey + themeLibraryRefreshKey} /> : activeView === 'pulse' ? <PulseView news={news} themes={themes} themeMeta={themeMeta} sources={sources} state={pulseState} error={pulseError} lastUpdated={lastUpdated} /> : <ModuleState state={isFlowView(activeView) ? 'ready' : moduleState} error={moduleError}>
				{activeView === 'core-indexes' && <CoreIndexView indexes={indexes} selectedID={selectedIndexID} onSelect={setSelectedIndexID} series={indexSeries} seriesLoading={seriesLoading} meta={moduleMeta} />}
				{activeView === 'industry-momentum' && <IndustryMomentumView items={industries} meta={moduleMeta} />}
				{isFlowView(activeView) && <FundFlowView key={activeView} config={config} items={flows} dimension={flowDimension(activeView)} meta={moduleMeta} direction={flowDirection} onDirectionChange={changeFlowDirection} state={moduleState} error={moduleError} />}
				{activeView === 'margin-balance' && <MarginBalanceView items={margins} limit={marginLimit} onLimit={setMarginLimit} meta={moduleMeta} />}
				{activeView === 'futures-position' && <FuturesPositionView series={futuresPosition} members={futuresMembers} consensus={futuresConsensus} variety={futuresVariety} onVariety={setFuturesVariety} meta={moduleMeta} />}
				{activeView === 'billboard' && <BillboardView items={billboard} tradeDate={tradeDate} onTradeDate={setTradeDate} meta={moduleMeta} details={billboardDetails} onLoadDetail={loadBillboardDetail} />}
				{isResearchView(activeView) && <ResearchView kind={researchKind(activeView)} items={research} queryDraft={searchDraft} onQueryDraft={setSearchDraft} onSearch={submitResearch} category={announcementCategory} onCategory={setAnnouncementCategory} meta={moduleMeta} details={researchDetails} onLoadDetail={loadResearchDetail} />}
			</ModuleState>}
		</div>
	</section>;
}

function billboardDetailKey(item: MarketBillboardItem) {
	return `${item.trade_date}|${item.symbol}|${item.reason}`;
}

function uniqueBillboardItems(items: MarketBillboardItem[], limit: number) {
	const seen = new Set<string>();
	return items.filter((item) => {
		if (seen.has(item.symbol)) return false;
		seen.add(item.symbol);
		return true;
	}).slice(0, limit);
}

function newsSourceName(source?: string) {
	const normalized = (source || '').toLowerCase();
	if (normalized === 'cls') return '财联社';
	if (normalized === 'eastmoney') return '东方财富';
	return source || '未知来源';
}

function PulseView({ news, themes, themeMeta, sources, state, error, lastUpdated }: { news: NewsItem[]; themes: ThemeOverview[]; themeMeta: SourceMeta | null; sources: SourceHealth[]; state: LoadState; error: string; lastUpdated: string }) {
	const sourceSummary = sourceHealthSummary(sources);
	const [expandedNews, setExpandedNews] = useState('');
	return <div className="market-pulse-view">
		<section className="market-pulse-metrics">
			<Metric icon={<Newspaper size={17} />} label="快讯样本" value={state === 'loading' ? '--' : String(news.length)} detail="财联社最新快讯" />
			<Metric icon={<TrendingUp size={17} />} label="题材快照" value={state === 'loading' ? '--' : String(themes.length)} detail={themeMeta?.trade_date || '等待交易日'} />
			<Metric icon={<Database size={17} />} label="数据源" value={sourceSummary.total ? `${sourceSummary.healthy}/${sourceSummary.total}` : '--'} detail={sourceSummaryLabel(sourceSummary)} />
			<Metric icon={<Clock3 size={17} />} label="最近刷新" value={lastUpdated ? formatTime(lastUpdated) : '--'} detail={themeMeta?.stale ? '题材数据已标记陈旧' : '本机聚合时间'} />
		</section>
		{error && <div className="market-partial-warning"><AlertTriangle size={15} /><span>{error}。已展示其余可用数据。</span></div>}
		<div className={`market-pulse-grid ${expandedNews ? 'has-expanded-news' : ''}`}>
			<section className="market-pulse-panel market-news-panel"><header><div><span>LIVE FEED</span><h3>盘面快讯</h3></div><em>{news[0]?.meta?.source || 'CLS'}</em></header><div className={`market-news-feed ${expandedNews ? 'expanded' : ''}`}>{news.map((item, index) => {
				const key = item.id || `${item.title}-${index}`;
				const open = expandedNews === key;
				const detail = item.content && item.content !== item.title ? item.content : item.title;
				return <article className={open ? 'expanded' : ''} key={key}>
					<button type="button" className="market-news-head" aria-expanded={open} onClick={() => setExpandedNews(open ? '' : key)}>
						<time>{formatTime(item.published_at)}</time>
						<span><strong>{item.title}</strong>{!open && item.content && item.content !== item.title && <small>{item.content}</small>}</span>
						<ChevronDown size={14} aria-hidden="true" />
					</button>
					{open && <div className="market-news-detail">
						<div className="market-news-body">{formatArticleParagraphs(detail).map((paragraph, index) => <p className={isIndentedParagraph(paragraph, index) ? 'indent' : undefined} key={index}>{paragraph}</p>)}</div>
						{item.tags?.length ? <div className="market-news-tags">{item.tags.map((tag) => <span key={tag}>{tag}</span>)}</div> : null}
						<div className="market-news-detail-foot"><span>{newsSourceName(item.meta?.source)} · {formatTime(item.published_at)}</span>{item.url && <a href={item.url} target="_blank" rel="noreferrer"><ExternalLink size={12} aria-hidden="true" />查看原文</a>}</div>
					</div>}
				</article>;
			})}{state === 'loading' && <LoadingRows />}{state !== 'loading' && !news.length && <EmptyPanel title="暂无市场快讯" detail="刷新后重试，或检查财联社数据源状态。" />}</div></section>
			<section className="market-pulse-panel market-theme-panel"><header><div><span>THEME SIGNALS</span><h3>题材强度</h3></div><em>{themeMeta?.source || '等待来源'}</em></header><div className="market-theme-ranking">{themes.slice(0, 12).map((theme, index) => <article key={theme.theme}><span>{String(index + 1).padStart(2, '0')}</span><div><strong>{theme.name}</strong><small>{theme.leaders?.slice(0, 2).join(' · ') || theme.top_node || '等待核心标的'}</small></div><em className={toneClass(theme.change_percent)}>{formatPercent(theme.change_percent)}</em></article>)}{state === 'loading' && <LoadingRows compact />}{state !== 'loading' && !themes.length && <EmptyPanel title="暂无题材快照" detail="当前仍可查看市场快讯，题材数据恢复后会自动补齐。" />}</div></section>
		</div>
	</div>;
}

function Metric({ icon, label, value, detail }: { icon: ReactNode; label: string; value: string; detail: string }) {
	return <article><i>{icon}</i><span><small>{label}</small><strong>{value}</strong><em>{detail}</em></span></article>;
}

function LoadingRows({ compact = false }: { compact?: boolean }) {
	return <div className={`market-loading-rows ${compact ? 'compact' : ''}`} aria-label="加载中">{Array.from({ length: compact ? 6 : 8 }, (_, index) => <i key={index} />)}</div>;
}

function EmptyPanel({ title, detail }: { title: string; detail: string }) {
	return <div className="market-empty-panel"><AlertTriangle size={20} /><strong>{title}</strong><span>{detail}</span></div>;
}

function isFlowView(view: MarketOverviewView): view is 'industry-flow' | 'theme-flow' | 'stock-flow' {
	return view === 'industry-flow' || view === 'theme-flow' || view === 'stock-flow';
}

function flowDimension(view: 'industry-flow' | 'theme-flow' | 'stock-flow') {
	return view === 'industry-flow' ? 'industry' : view === 'theme-flow' ? 'theme' : 'stock';
}

function isResearchView(view: MarketOverviewView): view is 'announcements' | 'institution-reports' | 'industry-research' {
	return view === 'announcements' || view === 'institution-reports' || view === 'industry-research';
}

function researchKind(view: 'announcements' | 'institution-reports' | 'industry-research') {
	return view === 'announcements' ? 'announcement' : view === 'institution-reports' ? 'stock' : 'industry';
}

function errorMessage(error: unknown, fallback: string) {
	return error instanceof Error ? error.message : fallback;
}

function formatTime(value?: string) {
	if (!value) return '--:--';
	const date = new Date(value);
	if (Number.isNaN(date.getTime())) return '--:--';
	return date.toLocaleTimeString('zh-CN', { hour: '2-digit', minute: '2-digit' });
}

function formatDateTime(value: string) {
	const date = new Date(value);
	if (Number.isNaN(date.getTime())) return value;
	return date.toLocaleString('zh-CN', { hour12: false });
}

async function mapWithConcurrency<T, R>(items: T[], concurrency: number, mapper: (item: T, index: number) => Promise<R>): Promise<R[]> {
	const results = new Array<R>(items.length);
	let nextIndex = 0;
	const workers = Array.from({ length: Math.min(Math.max(1, concurrency), items.length) }, async () => {
		while (nextIndex < items.length) {
			const index = nextIndex;
			nextIndex += 1;
			results[index] = await mapper(items[index], index);
		}
	});
	await Promise.all(workers);
	return results;
}

function formatPercent(value: number) {
	if (!Number.isFinite(value)) return '--';
	return `${value > 0 ? '+' : ''}${value.toFixed(2)}%`;
}

function toneClass(value: number) {
	return value > 0 ? 'up' : value < 0 ? 'down' : 'flat';
}

/** 期指多空单数值：单位「手」单独降档，避免和数字同尺寸。 */
function FuturesHandsValue({ text }: { text: string }) {
	const parts = text.match(/^([-+]?[\d.,]+)(\s*手)$/);
	return parts ? <>{parts[1]}<span className="metric-unit">手</span></> : <>{text}</>;
}
