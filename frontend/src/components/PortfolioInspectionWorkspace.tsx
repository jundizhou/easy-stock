import { portfolioScoringVersion } from '../lib/portfolio-optimization';
import { PortfolioValidationIssues } from './PortfolioValidationIssues';
import {
	Activity,
	CheckCircle2,
	ChevronLeft,
	ChevronRight,
	CircleAlert,
	Clock3,
	ExternalLink,
	History,
	HeartPulse,
	GitBranch,
	ListChecks,
	LoaderCircle,
	PieChart,
	Plus,
	RefreshCw,
	Scale,
	ShieldCheck,
	WalletCards,
	type LucideIcon,
} from 'lucide-react';
import { useEffect, useRef, useState, type ReactNode } from 'react';
import {
	BackendConfig,
	BackendRequestError,
	PortfolioHolding,
	PortfolioInspectionJob,
	PortfolioInspectionReport,
 PortfolioResearchRequest,
	PortfolioTraderProfile,
	InstrumentAnalysis,
	StockDirectoryData,
	StockDirectoryEntry,
	requestJSON,
} from '../lib/backend';
import { activePortfolioPlan, addPortfolioPlan, portfolioDraftChangedEvent, portfolioDraftStorageKey, portfolioDraftToHoldingsWithAssets, portfolioPlansStorageKey, portfolioProfiles, readPortfolioPlans, removePortfolioPlan, renamePortfolioPlan, selectPortfolioPlan, writePortfolioDraft, type PortfolioPlans } from '../lib/portfolio-draft';
import { applyPortfolioOptimization } from '../lib/apply-portfolio-optimization';
import { syncMonitorInspectionHoldings } from '../lib/monitor';
import { PortfolioSchedulePanel } from './PortfolioSchedulePanel';
import { PortfolioPlanPicker } from './PortfolioPlanPicker';
import { PortfolioInspectionHistoryItem } from './PortfolioInspectionHistoryItem';
import { PortfolioSetupForm } from './PortfolioSetupForm';
import { ResearchPanel } from './StockResearchReport';
import { PortfolioAIReportView, originLabel } from './PortfolioAIReport';
import './portfolio-inspection.css';
import { PortfolioOptimizationWorkspace } from './PortfolioOptimizationReport';

type Props = {
	config: BackendConfig | null;
	refreshKey: number;
	onOpenSettings: () => void;
 onOpenNotificationSettings: () => void;
	onOpenStockAnalysis: (analysis: InstrumentAnalysis) => void;
};

const directoryStorageKey = 'easy-stock.portfolio-instrument-directory.v1';

export function PortfolioInspectionWorkspace({ config, refreshKey, onOpenSettings, onOpenNotificationSettings, onOpenStockAnalysis }: Props) {
	const [plans, setPlans] = useState(readPortfolioPlans);
	const activePlan = activePortfolioPlan(plans);
	const draft = activePlan.draft;
	const [directory, setDirectory] = useState<StockDirectoryEntry[]>(loadCachedDirectory);
	const [history, setHistory] = useState<PortfolioInspectionJob[]>([]);
	const [job, setJob] = useState<PortfolioInspectionJob | null>(null);
	const jobRef = useRef(job);
	jobRef.current = job;
	const [confirmDeleteID, setConfirmDeleteID] = useState('');
	const [deletingID, setDeletingID] = useState('');
	const deletingRef = useRef('');
	// Ignore responses from list/poll requests that started before a deletion.
	const deletedIDs = useRef(new Set<string>());
	const [historyScope, setHistoryScope] = useState<'current' | 'all' | 'unbound'>('current');
	const [applying, setApplying] = useState(false);
	const applyingRef = useRef(false);
	const [appliedPlanId, setAppliedPlanId] = useState('');
	const viewKey = `${activePlan.id}:${historyScope}`;
	const viewRef = useRef(viewKey);
	viewRef.current = viewKey;
	const [loading, setLoading] = useState(true);
	const [starting, setStarting] = useState(false);
 const [removing, setRemoving] = useState(false);
 const [savingSchedule, setSavingSchedule] = useState(false);
	const [error, setError] = useState('');
	const [notice, setNotice] = useState('');
	const [pollInterrupted, setPollInterrupted] = useState(false);
	const [optimizationSignal, setOptimizationSignal] = useState(0);
	const [reportTab, setReportTab] = useState<'inspection' | 'optimization'>('inspection');
	const [historyCollapsed, setHistoryCollapsed] = useState(() => typeof window !== 'undefined' && window.innerWidth < 1366);

	const running = job?.status === 'running';
	const mutationBusy = starting || applying || Boolean(deletingID);

	// 监控中心的「巡检持仓」作用域读的是后端存的清单，而巡检组合只存在
	// 浏览器本地：草稿一变就推一份过去，否则监控会按上次的清单跑，
	// 用户在监控里看到的持仓和这里对不上。失败不打扰巡检本身。
	const syncedHoldingsRef = useRef('');
	useEffect(() => {
		if (!config) return;
		const holdings = draft.holdings
			.filter((item) => item.symbol.trim())
			.map((item) => ({ symbol: item.symbol.trim(), name: item.name.trim() }));
		const signature = JSON.stringify(holdings);
		if (signature === syncedHoldingsRef.current) return;
		const timer = window.setTimeout(() => {
			syncedHoldingsRef.current = signature;
			void syncMonitorInspectionHoldings(config, holdings).catch(() => { /* 监控侧不可用不挡巡检 */ });
		}, 600);
		return () => window.clearTimeout(timer);
	}, [config, draft.holdings]);

	useEffect(() => {
		const controller = new AbortController();
		setJob(null);
		setHistory([]);
		setNotice('');
		setAppliedPlanId('');
		setOptimizationSignal(0);
		setReportTab('inspection');
		setConfirmDeleteID('');
		setError('');
		if (!config) { setLoading(false); return; }
		setLoading(true);
		const filter = historyScope === 'all' ? '' : `&portfolio_plan_id=${encodeURIComponent(historyScope === 'current' ? activePlan.id : '')}`;
		const loadHistory = () => requestJSON<{ data: PortfolioInspectionJob[] }>(config, `/api/v1/portfolio-inspections?limit=12${filter}`, { signal: controller.signal })
			.then(({ data }) => {
				if (controller.signal.aborted) return;
				const visible = (data || []).filter((item) => !deletedIDs.current.has(item.id));
				setHistory(visible);
				const active = visible.find((item) => item.status === 'running');
				setJob((current) => current && !deletedIDs.current.has(current.id) ? visible.find((item) => item.id === current.id) || current : active || null);
			})
			.catch((cause) => { if (!controller.signal.aborted) setError(cause instanceof Error ? cause.message : '持仓巡检数据加载失败'); })
			.finally(() => { if (!controller.signal.aborted) setLoading(false); });
  void loadHistory();
  const timer = window.setInterval(() => void loadHistory(), 30000);
		return () => { controller.abort(); window.clearInterval(timer); };
	}, [config, refreshKey, activePlan.id, historyScope]);

	useEffect(() => {
		if (!config) return;
		const controller = new AbortController();
		requestJSON<{ data: StockDirectoryData }>(config, '/api/v1/instruments', { signal: controller.signal }).then(({ data }) => {
			if (controller.signal.aborted) return;
			setDirectory(data.stocks || []);
			cacheDirectory(data.stocks || []);
		}).catch((cause) => { if (!controller.signal.aborted) setError(cause instanceof Error ? cause.message : '股票 / ETF 目录加载失败'); });
		return () => controller.abort();
	}, [config, refreshKey]);

	const rememberJob = (next: PortfolioInspectionJob) => {
		if (viewRef.current !== viewKey || deletedIDs.current.has(next.id)) return;
		setJob(next);
		setHistory((current) => {
			const rest = current.filter((item) => item.id !== next.id);
			const matches = historyScope === 'all' || (historyScope === 'unbound' ? !next.request.portfolio_plan_id : next.request.portfolio_plan_id === activePlan.id);
			return (matches ? [next, ...rest] : rest).slice(0, 12);
		});
	};

	useEffect(() => {
		const sync = () => setPlans(readPortfolioPlans());
		const onStorage = (event: StorageEvent) => {
			if (!event.key || event.key === portfolioPlansStorageKey || event.key === portfolioDraftStorageKey) sync();
		};
		window.addEventListener(portfolioDraftChangedEvent, sync);
		window.addEventListener('storage', onStorage);
		return () => {
			window.removeEventListener(portfolioDraftChangedEvent, sync);
			window.removeEventListener('storage', onStorage);
		};
	}, []);

	const changePlan = (update: () => PortfolioPlans, showSetup = false) => {
		if (starting || running || applyingRef.current || deletingRef.current) return false;
		try {
			setPlans(update());
			setError('');
			if (showSetup) { setJob(null); setNotice(''); setAppliedPlanId(''); setOptimizationSignal(0); }
			return true;
		} catch (cause) {
			setError(`持仓方案保存失败：${cause instanceof Error ? cause.message : '请检查本机存储后重试'}`);
			return false;
		}
	};

	useEffect(() => {
		setPollInterrupted(false);
		if (!config || !job || job.status !== 'running') return;
		let active = true;
		let pending = false;
		let failures = 0;
		const controller = new AbortController();
		const poll = async () => {
			if (pending) return;
			pending = true;
			try {
				const payload = await requestJSON<{ data: PortfolioInspectionJob }>(config, `/api/v1/portfolio-inspections/${encodeURIComponent(job.id)}`, { signal: controller.signal });
				if (!active || controller.signal.aborted || viewRef.current !== viewKey) return;
				failures = 0;
				setPollInterrupted(false);
				rememberJob(payload.data);
				if (payload.data.status === 'succeeded') setNotice('持仓 AI 分析已完成，组合评分与报告已保存');
				if (payload.data.status === 'partial') setNotice(payload.data.results.every((r) => r.status === 'succeeded') ? '标的报告已保存，组合评估尚未完成，可重试组合评估' : '部分标的研究未完成，已有报告已保存，可补齐失败标的');
			} catch {
				if (!active || controller.signal.aborted) return;
				failures += 1;
				if (failures >= 3) setPollInterrupted(true);
			} finally {
				pending = false;
			}
		};
		void poll();
		const timer = window.setInterval(() => void poll(), 3000);
		return () => { active = false; controller.abort(); window.clearInterval(timer); };
	}, [config, job?.id, job?.status, viewKey]);

	const deletePlan = async () => {
  if (!config || starting || running || applyingRef.current || removing || deletingRef.current) return false;
  setRemoving(true); setError('');
  try {
   await requestJSON(config, `/api/v1/portfolio-schedules/${encodeURIComponent(activePlan.id)}`, { method: 'DELETE' });
   return changePlan(() => removePortfolioPlan(activePlan.id), true);
  } catch (cause) { setError(cause instanceof Error ? cause.message : '停止定时巡检失败，方案未删除'); return false; }
  finally { setRemoving(false); }
 };

	const deleteInspection = async (item: PortfolioInspectionJob) => {
		if (!config || item.status === 'running' || starting || applyingRef.current || deletingRef.current) return;
		deletingRef.current = item.id;
		setDeletingID(item.id); setError(''); setNotice('');
		try {
			try {
				await requestJSON(config, `/api/v1/portfolio-inspections/${encodeURIComponent(item.id)}`, { method: 'DELETE' });
			} catch (cause) {
				// Another window or a previously lost response may have already removed it.
				if (!(cause instanceof BackendRequestError && cause.status === 404)) throw cause;
			}
			deletedIDs.current.add(item.id);
			setHistory((current) => current.filter((entry) => entry.id !== item.id));
			setJob((current) => current?.id === item.id ? null : current);
			if (jobRef.current?.id === item.id) { setAppliedPlanId(''); setOptimizationSignal(0); }
			if (viewRef.current === viewKey) { setConfirmDeleteID(''); setNotice('巡检记录已删除'); }
		} catch (cause) {
			if (viewRef.current === viewKey) setError(cause instanceof Error ? cause.message : '删除巡检记录失败，请重试');
		} finally {
			deletingRef.current = '';
			setDeletingID('');
		}
	};

 const startInspection = async (forceSymbols: string[] = [], existing?: PortfolioResearchRequest, calculatedHoldings?: PortfolioHolding[]) => {
		if (!config || starting || applyingRef.current || deletingRef.current) return;
		const holdings = calculatedHoldings || portfolioDraftToHoldingsWithAssets(draft.holdings, draft.totalAssets);
		if (!existing && (holdings.length === 0 || holdings.some((item) => item.weight_percent <= 0) || holdings.reduce((sum, item) => sum + item.weight_percent, 0) > 100)) { setError('请检查持仓数量与总资产后再开始巡检'); return; }
		if (existing && !existing.portfolio_plan_id) { setError('请先将这份历史记录绑定到持仓方案'); return; }
		setStarting(true);
		setError('');
		setNotice('');
		try {
			const payload = await requestJSON<{ data: PortfolioInspectionJob }>(config, '/api/v1/portfolio-inspections', {
				method: 'POST',
				headers: { 'Content-Type': 'application/json' },
				body: JSON.stringify({
     ...(existing || { portfolio_plan_id: activePlan.id, portfolio_plan_name: activePlan.name, trader_profile: draft.profile, holdings, horizon: draft.horizon || 'swing', research_level: draft.researchLevel || 'standard' }),
     force_symbols: forceSymbols,
    }),
			});
			if (viewRef.current !== viewKey) return;
			rememberJob(payload.data);
			setNotice('巡检已在后台开始，离开当前页面不会中断，可以先使用其他功能');
		} catch (cause) {
			setError(cause instanceof Error ? cause.message : '持仓巡检启动失败');
		} finally {
			setStarting(false);
		}
	};

 const resumeInspection = async () => {
  if (!config || !job || applyingRef.current || deletingRef.current) return;
  if (!job.request.portfolio_plan_id) { setError('请先将这份历史记录绑定到持仓方案'); return; }
  setStarting(true); setError('');
  try { const payload = await requestJSON<{ data: PortfolioInspectionJob }>(config, `/api/v1/portfolio-inspections/${job.id}/resume`, { method: 'POST' }); if (viewRef.current !== viewKey) return; rememberJob(payload.data); setNotice('正在恢复任务，已成功标的报告继续复用'); }
  catch (cause) { setError(cause instanceof Error ? cause.message : '恢复失败'); } finally { setStarting(false); }
 };
	const cancelInspection = async () => {
  if (!config || !job) return; setStarting(true);
  try { await requestJSON(config, `/api/v1/portfolio-inspections/${job.id}/cancel`, { method: 'POST' }); setNotice('已停止组合任务，共享标的研究可继续完成'); }
  catch (cause) { setError(cause instanceof Error ? cause.message : '停止失败'); } finally { setStarting(false); }
 };

	const bindLegacy = async () => {
		if (!config || !job || starting || running || deletingRef.current) return;
		setStarting(true); setError('');
		try {
			const { data } = await requestJSON<{ data: PortfolioInspectionJob }>(config, `/api/v1/portfolio-inspections/${encodeURIComponent(job.id)}/bind-plan`, {
				method: 'POST', headers: { 'Content-Type': 'application/json' },
				body: JSON.stringify({ portfolio_plan_id: activePlan.id, portfolio_plan_name: activePlan.name }),
			});
			if (viewRef.current !== viewKey) return;
			rememberJob(data);
			setNotice(`已绑定到「${activePlan.name}」`);
		} catch (cause) { setError(cause instanceof Error ? cause.message : '绑定失败'); }
		finally { setStarting(false); }
	};

	const originalPlan = plans.plans.find((plan) => plan.id === job?.request.portfolio_plan_id);
	const applyToOriginal = async (holdings: PortfolioHolding[]) => {
		if (!config || !job || applyingRef.current || starting || deletingRef.current) return;
		const planId = job.request.portfolio_plan_id || '';
		applyingRef.current = true; setApplying(true); setError(''); setNotice(''); setAppliedPlanId('');
		const controller = new AbortController();
		const timeout = window.setTimeout(() => controller.abort(), 10000);
		try {
			const next = await applyPortfolioOptimization(config, planId, holdings, controller.signal);
			setPlans(next);
			setNotice(`已应用到「${next.plans.find((plan) => plan.id === planId)!.name}」，全部持仓成本已更新为现价`);
			setAppliedPlanId(planId);
		} catch (cause) { setError(controller.signal.aborted ? '获取现价超时，原方案未修改，请重试' : cause instanceof Error ? cause.message : '应用失败，请重试'); }
		finally { window.clearTimeout(timeout); applyingRef.current = false; setApplying(false); }
	};

	const openOptimization = () => {
		setReportTab('optimization');
		setOptimizationSignal((n) => n + 1);
	};

	const sourceRequest = job ? { ...(job.report?.request || job.request), portfolio_plan_id: job.request.portfolio_plan_id, portfolio_plan_name: originalPlan?.name || job.request.portfolio_plan_name } : undefined;
	const optimization = job?.report && job.status !== 'running' ? <PortfolioOptimizationWorkspace key={job.id} config={config} sourceId={job.id} canStart={job.status === 'succeeded' && job.report.algorithm_version === portfolioScoringVersion && Boolean(job.report.conclusion.score_available)} startSignal={optimizationSignal} onOpenStockAnalysis={onOpenStockAnalysis}
		onApply={(request) => void startInspection([], { ...request, portfolio_plan_id: sourceRequest?.portfolio_plan_id, portfolio_plan_name: sourceRequest?.portfolio_plan_name })}
		onApplyToPlan={originalPlan ? (holdings) => void applyToOriginal(holdings) : undefined} originalPlanName={originalPlan?.name} applyingToPlan={applying}
		onRefreshSource={() => void startInspection([], sourceRequest)} applyBusy={mutationBusy || Boolean(running)} /> : null;

	return <div className={`portfolio-inspection-workspace${historyCollapsed ? ' is-history-collapsed' : ''}`}>
		{historyCollapsed ? (
			<aside className="portfolio-history portfolio-history-collapsed stock-ai-panel" aria-label="巡检历史">
				<span title="巡检记录"><History size={16} /></span>
				<button type="button" onClick={() => setHistoryCollapsed(false)} title="展开巡检记录" aria-label="展开巡检记录" aria-expanded="false"><ChevronRight size={16} /></button>
			</aside>
		) : (
		<aside className="portfolio-history stock-ai-panel" aria-label="巡检历史">
			<header><History size={16} /><div><strong>巡检记录</strong><small>{historyScope === 'current' ? activePlan.name : historyScope === 'all' ? '全部方案' : '历史未绑定'}</small></div><button type="button" className="portfolio-history-toggle" onClick={() => setHistoryCollapsed(true)} title="收起巡检记录" aria-label="收起巡检记录" aria-expanded="true"><ChevronLeft size={15} /></button></header>
			<select className="portfolio-history-scope" aria-label="巡检记录范围" value={historyScope} disabled={mutationBusy || Boolean(running)} onChange={(event) => setHistoryScope(event.target.value as typeof historyScope)}><option value="current">当前方案</option><option value="all">全部记录</option><option value="unbound">未绑定记录</option></select>
			<div className="portfolio-history-list">
				{loading && <span className="portfolio-history-empty"><LoaderCircle className="spin" size={17} />正在读取</span>}
				{!loading && history.length === 0 && <span className="portfolio-history-empty">暂无报告</span>}
				{history.map((item) => <PortfolioInspectionHistoryItem key={item.id} item={item} selected={job?.id === item.id} disabled={mutationBusy} deleting={deletingID === item.id} confirming={confirmDeleteID === item.id}
					title={`${item.schedule_id ? '定时 · ' : ''}${item.request.holdings.length} 只持仓 · ${profileLabel(item.request.trader_profile)}`}
					detail={`${historyScope !== 'current' ? `${plans.plans.find((plan) => plan.id === item.request.portfolio_plan_id)?.name || item.request.portfolio_plan_name || '未绑定方案'} · ` : ''}${formatDate(item.updated_at || item.started_at)}`}
					onSelect={() => { setJob(item); setReportTab('inspection'); setConfirmDeleteID(''); }} onRequestDelete={() => setConfirmDeleteID(item.id)} onCancelDelete={() => setConfirmDeleteID('')} onConfirmDelete={() => void deleteInspection(item)} />)}
			</div>
		</aside>
		)}

		<section className="portfolio-inspection-main">
			<PortfolioPlanPicker key={activePlan.id} state={plans} disabled={mutationBusy || removing || savingSchedule || Boolean(running)} onSelect={(id) => changePlan(() => selectPortfolioPlan(id), true)} onAdd={() => changePlan(addPortfolioPlan, true)} onRename={(name) => changePlan(() => renamePortfolioPlan(activePlan.id, name))} onRemove={deletePlan} />
   <PortfolioSchedulePanel key={`schedule:${activePlan.id}`} config={config} plan={activePlan} disabled={mutationBusy || removing} onBusyChange={setSavingSchedule} onOpenSettings={onOpenNotificationSettings} />
			{notice && <div className="portfolio-notice" role="status"><CheckCircle2 size={16} /><span>{notice}</span>{appliedPlanId && <button type="button" onClick={() => changePlan(() => selectPortfolioPlan(appliedPlanId), true)}>查看持仓方案</button>}</div>}
			{error && <div className="portfolio-error" role="alert"><CircleAlert size={16} /><span>{error}</span>{error.includes('模型') && <button type="button" onClick={onOpenSettings}>配置模型</button>}</div>}

			{job && <div className="portfolio-record-binding"><span>所属方案：{originalPlan?.name || (job.request.portfolio_plan_id ? `${job.request.portfolio_plan_name || '原方案'}（已删除）` : '未绑定')}</span>{!job.request.portfolio_plan_id && <button type="button" disabled={mutationBusy || Boolean(running)} onClick={() => void bindLegacy()}>绑定到「{activePlan.name}」</button>}</div>}

			{pollInterrupted && running && <div className="portfolio-report-warning" role="status"><CircleAlert size={16} /><span>状态同步暂时中断，正在后台自动重试；已有结果仍会保留。</span></div>}
			{job?.status === 'running' && (
				<>
					<InspectionProgress job={job} onCancel={() => void cancelInspection()} canceling={starting} />
					<details className="portfolio-setup-collapsed stock-ai-panel">
						<summary>查看当前巡检持仓配置（进行中已锁定）</summary>
						<PortfolioSetupForm config={config} key={activePlan.id} showResearchOptions draft={draft} directory={directory} disabled busy actionLabel="开始 AI 巡检" busyLabel="巡检进行中" onChange={(next) => changePlan(() => writePortfolioDraft(next, activePlan.id))} onSubmit={(holdings) => void startInspection([], undefined, holdings)} />
					</details>
				</>
			)}
			{!job?.report && job?.status !== 'running' && <>
				<header className="stock-ai-search-hero portfolio-setup-hero"><div><span>持仓 AI 巡检</span><h2>配置持仓，检查组合风险</h2><p>选择交易风格，填写持仓占比与成本后开始巡检。</p></div><WalletCards size={32} aria-hidden="true" /></header>
				<PortfolioSetupForm config={config} key={activePlan.id} showResearchOptions draft={draft} directory={directory} disabled={mutationBusy || Boolean(running)} busy={mutationBusy || Boolean(running)} actionLabel="开始 AI 巡检" busyLabel={running ? '巡检进行中' : '正在启动'} onChange={(next) => changePlan(() => writePortfolioDraft(next, activePlan.id))} onSubmit={(holdings) => void startInspection([], undefined, holdings)} />
			</>}

			{job?.resume_available && !running && <div className="portfolio-report-warning portfolio-recovery"><CircleAlert size={16} /><span>{job.error || '上次任务未完成，已有报告已保存'}</span><button type="button" disabled={mutationBusy} onClick={() => void resumeInspection()}>{job.results.every((r) => r.status === 'succeeded') ? '重试组合评估' : '补齐失败标的'}</button></div>}
			{job && !job.resume_available && !running && (job.status === 'failed' || job.status === 'interrupted' || (job.status !== 'succeeded' && Boolean(job.error))) && <div className="portfolio-error" role="alert"><CircleAlert size={16} /><span>{job.error || job.message || '持仓巡检任务未完成'}</span></div>}
			{job && !running && <PortfolioValidationIssues issues={job.validation_issues} />}
			{job?.report && job.status !== 'running' && (
				<>
					<div className="portfolio-report-tabs" role="tablist" aria-label="持仓报告视图">
						<button type="button" role="tab" aria-selected={reportTab === 'inspection'} className={reportTab === 'inspection' ? 'active' : ''} onClick={() => setReportTab('inspection')}>巡检结论与诊断</button>
						<button type="button" role="tab" aria-selected={reportTab === 'optimization'} className={reportTab === 'optimization' ? 'active' : ''} onClick={() => setReportTab('optimization')}>AI 持仓优化</button>
					</div>
					<div hidden={reportTab !== 'inspection'}>
						{['portfolio-ai-score-v3', portfolioScoringVersion].includes(job.report.algorithm_version || '')
							? <PortfolioAIReportView report={job.report} busy={mutationBusy} onOptimize={job.status === 'succeeded' && job.report.algorithm_version === portfolioScoringVersion && job.report.conclusion.score_available ? openOptimization : undefined} onNew={() => { setJob(null); setReportTab('inspection'); }} onOpenStockAnalysis={onOpenStockAnalysis} onRefresh={(symbol) => void startInspection([symbol], sourceRequest)} />
							: <PortfolioReportView report={job.report} status={job.status} onNew={() => { setJob(null); setReportTab('inspection'); }} onOpenStockAnalysis={onOpenStockAnalysis} />}
					</div>
					<div hidden={reportTab !== 'optimization'}>{optimization}</div>
				</>
			)}

		</section>
	</div>;
}

function InspectionProgress({ job, onCancel, canceling }: { job: PortfolioInspectionJob; onCancel?: () => void; canceling?: boolean }) {
	const progress = job.total_stocks > 0 ? Math.round(job.completed_stocks / job.total_stocks * (job.stage === 'aggregating' ? 85 : 75)) : 3;
	const displayProgress = job.stage === 'aggregating' ? Math.max(86, progress) : Math.max(5, progress);
	return <section className="portfolio-progress stock-ai-panel" role="status" aria-live="polite">
		<div className="portfolio-progress-icon"><RefreshCw className="spin" size={24} /></div>
		<div><span>后台任务 · {stageLabel(job.stage)}</span><strong>巡检耗时较长，可以先使用其他功能</strong><p>{job.message}</p><div className="portfolio-progress-bar"><i style={{ width: `${displayProgress}%` }} /><small>{job.completed_stocks}/{job.total_stocks} 只 · {displayProgress}%</small></div>{job.current_symbols?.length > 0 && <em>正在处理 {job.current_symbols.join('、')}</em>}</div>
		{onCancel && <button type="button" className="portfolio-task-action portfolio-progress-cancel" disabled={canceling} onClick={onCancel}>停止持仓分析</button>}
		<ul className="portfolio-progress-stocks">{job.results.map((r) => <li key={r.holding.symbol}><b>{r.holding.name || r.holding.symbol}</b><span>{r.status === 'succeeded' ? '完成' : r.status === 'failed' ? '失败' : r.status === 'queued' ? '排队' : r.status === 'resolving' ? '查找报告' : '研究中'} · {originLabel(r.research_origin)}</span>{r.error && <small>{r.error}</small>}</li>)}</ul>
  <small><Clock3 size={14} />离开页面不会中断 · 已耗时 {elapsedLabel(job.started_at)}{job.aggregation_started_at && ` · 组合评估 ${elapsedLabel(job.aggregation_started_at)}`}</small>
	</section>;
}

function PortfolioReportView({ report, status, onNew, onOpenStockAnalysis, afterSummary }: { report: PortfolioInspectionReport; afterSummary?: ReactNode; status: string; onNew: () => void; onOpenStockAnalysis: (analysis: InstrumentAnalysis) => void }) {
	const { conclusion, metrics } = report;
	const isV2 = report.algorithm_version === 'portfolio-health-v2';
	const names = new Map(report.holdings.map((item) => [item.holding.symbol, item.analysis?.name || item.holding.name || item.holding.symbol]));
	const analyses = new Map<string, InstrumentAnalysis>();
	report.holdings.forEach((item) => {
		if (!item.analysis || item.status !== 'succeeded') return;
		analyses.set(item.holding.symbol, item.analysis);
		analyses.set(item.analysis.symbol, item.analysis);
		analyses.set(item.holding.symbol.split('.')[0], item.analysis);
		analyses.set(item.analysis.symbol.split('.')[0], item.analysis);
	});
	return <div className="portfolio-report stock-research-report">
		<header className={`stock-ai-verdict portfolio-report-verdict ${conclusion.risk_level.includes('高') || conclusion.risk_level.includes('中') ? 'risk' : 'strong'}`}>
			<div className="stock-ai-identity"><span>持仓 AI 巡检报告</span><h2>{report.profile.label}型组合</h2><small>{formatDate(report.generated_at)}</small></div>
			<div className="stock-ai-conclusion"><div className="stock-ai-tags"><span>{conclusion.risk_level}风险</span><span>覆盖 {metrics.coverage_percent}%</span><span>{conclusion.source === 'hermes-ai' ? 'AI 综合研判' : '本地规则研判'}</span></div><h3>巡检结论</h3><p>{conclusion.executive_summary}</p></div>
			<div className="stock-ai-verdict-actions"><button type="button" className="primary" onClick={onNew}><Plus size={15} />新建巡检</button></div>
		</header>
		{afterSummary}
		{status === 'partial' && <div className="portfolio-report-warning"><CircleAlert size={15} />报告已生成，但部分个股或组合分析使用降级结果。</div>}
		{metrics.stop_loss_coverage_percent !== undefined && metrics.stop_loss_coverage_percent < 100 && <div className="portfolio-report-warning"><CircleAlert size={15} />有效静态止损仅覆盖 {metrics.stop_loss_coverage_percent}% 的持仓；其余风险未估算，不能视为零风险。</div>}
		{isV2 ? <section className="stock-ai-kpis portfolio-report-overview" aria-label="组合量化指标">
			<PortfolioMetric icon={HeartPulse} label="组合健康度" value={metrics.health_score_available ? conclusion.health_score : '—'} detail={metrics.health_score_available ? '量化基线评分' : '覆盖不足，暂不评分'} tone="blue" />
			<PortfolioMetric icon={Scale} label="个股质量" value={metrics.weighted_stock_score.toFixed(1)} detail="健康度权重 45%" tone="purple" />
			<PortfolioMetric icon={ShieldCheck} label="风险韧性" value={(metrics.stop_loss_coverage_percent ?? 100) < 70 ? '待补证' : metrics.risk_resilience_score} detail={`权重 25% · ${(metrics.stop_loss_coverage_percent ?? 100) < 100 ? `止损覆盖 ${metrics.stop_loss_coverage_percent}%` : `止损风险 ${metrics.stop_loss_risk_percent.toFixed(2)}%`}`} tone="amber" />
			<PortfolioMetric icon={PieChart} label="分散 / 风格" value={`${metrics.diversification_score} / ${metrics.style_match_score}`} detail={`${conclusion.style_match} · 持仓 ${metrics.total_position_percent}% / 现金 ${metrics.cash_percent}%`} tone="green" />
		</section> : <section className="stock-ai-kpis portfolio-report-overview" aria-label="组合量化指标">
			<PortfolioMetric icon={HeartPulse} label="组合健康度" value={conclusion.health_score} detail="历史评分" tone="blue" />
			<PortfolioMetric icon={Scale} label="风格匹配" value={conclusion.style_match} detail={`${metrics.style_match_score} 分`} tone="purple" />
			<PortfolioMetric icon={PieChart} label="持仓 / 现金" value={`${metrics.total_position_percent}% / ${metrics.cash_percent}%`} detail="当前配置" tone="green" />
			<PortfolioMetric icon={ShieldCheck} label="预估止损风险" value={(metrics.stop_loss_coverage_percent ?? 100) < 100 ? '覆盖不完整' : `${metrics.stop_loss_risk_percent.toFixed(2)}%`} detail="占组合资产" tone="amber" />
		</section>}

		<div className="portfolio-report-grid">
			<ResearchPanel label="风险识别" title="主要风险" icon={CircleAlert} className="stock-research-counter"><ListItems items={conclusion.primary_risks} empty="没有识别到突出风险" /></ResearchPanel>
			<ResearchPanel label="组合结构" title="集中与联动" icon={Activity}><ListItems items={conclusion.concentration_findings} empty="没有识别到明显集中风险" /></ResearchPanel>
		</div>

		<section className="portfolio-holding-report" aria-label="逐股巡检"><header><div><span>个股观察</span><h3>逐股巡检</h3></div><small>按组合风险贡献排序</small></header><div className="portfolio-holding-cards">
			{conclusion.holdings.map((item) => {
				const stockAnalysis = analyses.get(item.symbol) || analyses.get(item.symbol.split('.')[0]);
				return <ResearchPanel key={item.symbol} label={item.symbol} title={names.get(item.symbol) || item.symbol} icon={WalletCards} className="portfolio-holding-card" action={stockAnalysis && <button type="button" onClick={() => onOpenStockAnalysis(stockAnalysis)} aria-label={`查看${stockAnalysis.name}个股分析报告`} title="查看已生成的个股分析报告"><ExternalLink size={14} />查看标的报告</button>}>
					<div className="portfolio-holding-meta"><span className={`portfolio-priority ${priorityTone(item.action_priority)}`}>{item.action_priority}</span><span>{item.portfolio_role}</span><span>风险贡献 {item.risk_contribution.toFixed(1)}%</span></div>
					<p>{item.conclusion}</p>
					<div className="portfolio-holding-conditions"><div><strong>动作</strong><p>{item.action}</p></div><div><strong>确认条件</strong><p>{item.confirmation}</p></div><div className="invalidation"><strong>失效条件</strong><p>{item.invalidation}</p></div></div>
				</ResearchPanel>;
			})}
		</div></section>

		<div className="portfolio-report-grid">
			<ResearchPanel label="执行顺序" title="处理顺序" icon={ListChecks}><ListItems items={conclusion.adjustment_order} empty="暂无调整事项" ordered /></ResearchPanel>
			<ResearchPanel label="后续核验" title="下次检查" icon={ShieldCheck}><ListItems items={conclusion.next_checklist} empty="暂无检查事项" /></ResearchPanel>
		</div>
		<ResearchPanel label="条件推演" title="组合情景" icon={GitBranch}><div className="stock-research-scenarios">{conclusion.scenarios.map((scenario) => <article key={scenario.name}><strong>{scenario.name}</strong><p>{scenario.condition}</p><p>{scenario.portfolio_action}</p></article>)}</div></ResearchPanel>
		{conclusion.data_limitations.length > 0 && <ResearchPanel label="研究边界" title="数据限制" icon={CircleAlert}><ListItems items={conclusion.data_limitations} empty="" /></ResearchPanel>}
		<footer className="stock-research-footer">仅用于信息整理、研究与复盘，不构成投资建议或交易指令。</footer>
	</div>;
}

function PortfolioMetric({ icon: Icon, label, value, detail, tone }: { icon: LucideIcon; label: string; value: string | number; detail: string; tone: string }) {
	return <article className={`stock-ai-kpi ${tone}`}><div><Icon size={17} aria-hidden="true" />{label}</div><strong>{value}</strong><small>{detail}</small></article>;
}

function ListItems({ items, empty, ordered = false }: { items: string[]; empty: string; ordered?: boolean }) {
	const Tag = ordered ? 'ol' : 'ul';
	return items.length ? <Tag>{items.map((item, index) => <li key={`${index}-${item}`}>{item}</li>)}</Tag> : <p className="portfolio-list-empty">{empty}</p>;
}

function loadCachedDirectory(): StockDirectoryEntry[] {
	try {
		const parsed = JSON.parse(window.localStorage.getItem(directoryStorageKey) || '{}');
		return Array.isArray(parsed.stocks) ? parsed.stocks : [];
	} catch {
		return [];
	}
}

function cacheDirectory(stocks: StockDirectoryEntry[]) {
	try { window.localStorage.setItem(directoryStorageKey, JSON.stringify({ cachedAt: Date.now(), stocks })); } catch { /* in-memory directory remains available */ }
}

function stageLabel(stage: string) {
	if (stage === 'queued') return '排队准备';
 if (stage === 'resolving_reports') return '查找可复用报告';
	if (stage === 'analyzing_stocks') return '逐股分析';
	if (stage === 'aggregating') return '组合研判';
	return '处理中';
}

function profileLabel(profile: PortfolioTraderProfile) {
	return portfolioProfiles.find((item) => item.id === profile)?.label || '均衡';
}

function formatDate(value?: string) {
	if (!value) return '刚刚';
	const date = new Date(value);
	return Number.isNaN(date.getTime()) ? value : date.toLocaleString('zh-CN', { month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' });
}

function priorityTone(value: string) {
	if (value === '优先处理') return 'danger';
	if (value === '保持') return 'positive';
	return 'neutral';
}

function elapsedLabel(value?: string) { if (!value) return '0 分钟'; const seconds = Math.max(0, Math.floor((Date.now() - new Date(value).getTime()) / 1000)); return `${Math.floor(seconds / 60)} 分 ${seconds % 60} 秒`; }
