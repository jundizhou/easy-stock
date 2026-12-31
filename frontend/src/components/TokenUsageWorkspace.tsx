import { BarChart3, CalendarDays, Database, LoaderCircle, RefreshCw, Sigma } from 'lucide-react';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { BackendConfig, TokenUsageSummary, requestJSON } from '../lib/backend';

type UsagePeriod = 'day' | 'month';

export const moduleLabels: Record<string, string> = {
	'ai-chat': 'AI 对话',
	'cockpit-patrol': 'AI总控台巡检',
	'stock-analysis': '个股分析',
	'stock-analysis-web-supplement': '个股联网补证',
	'portfolio-inspection': '持仓 AI 巡检',
	'portfolio-optimization': '持仓优化',
	'ladder-theme-ai': 'AI上涨题材识别',
	'review-diary': '大V复盘日记',
	'review-collection': '复盘文章采集',
	'review-normalization': '复盘文章整理',
	'review-analysis': '复盘文章分析',
	'review-summary': '复盘每日总结',
	'review-validation': '复盘次日验证',
	'review-legacy': '复盘后台（历史推定）',
	'portfolio-expectation': '持仓明日预期',
	'settings-model-test': '模型连接测试',
	'other': '未归类',
	'market-overview': '行情总览',
	'mastery': '游资心法',
	'trader-model-xuezong': '游资模型·学总看市场',
};

const defaultModules = Object.keys(moduleLabels);

function localDateValue(date: Date) {
	const year = date.getFullYear();
	const month = String(date.getMonth() + 1).padStart(2, '0');
	const day = String(date.getDate()).padStart(2, '0');
	return `${year}-${month}-${day}`;
}

function firstDayOfMonth(date: Date) {
	return localDateValue(new Date(date.getFullYear(), date.getMonth(), 1));
}

function formatNumber(value: number) {
	return value.toLocaleString('zh-CN');
}

export function TokenUsageWorkspace({ config, refreshKey }: { config: BackendConfig | null; refreshKey: number }) {
	const today = useMemo(() => new Date(), []);
	const [period, setPeriod] = useState<UsagePeriod>('day');
	const [from, setFrom] = useState(() => firstDayOfMonth(today));
	const [to, setTo] = useState(() => localDateValue(today));
	const [module, setModule] = useState('');
	const [model, setModel] = useState('');
	const [usage, setUsage] = useState<TokenUsageSummary | null>(null);
	const [state, setState] = useState<'idle' | 'loading' | 'error'>('idle');
	const requestSeq = useRef(0);

	const loadUsage = useCallback(async (signal?: AbortSignal) => {
		if (!config) return;
		const id = ++requestSeq.current;
		setState('loading');
		const params = new URLSearchParams({ period, from, to });
		if (module) params.set('module', module);
		if (model) params.set('model', model);
		try {
			const payload = await requestJSON<{ data: TokenUsageSummary }>(config, `/api/v1/settings/token-usage?${params.toString()}`, { signal });
			if (requestSeq.current !== id || signal?.aborted) return;
			setUsage(payload.data);
			setState('idle');
		} catch {
			if (requestSeq.current !== id || signal?.aborted) return;
			setState('error');
		}
	}, [config, period, from, to, module, model]);

	useEffect(() => {
		const abort = new AbortController();
		void loadUsage(abort.signal);
		return () => abort.abort();
	}, [loadUsage, refreshKey]);

	const modules = useMemo(() => [...new Set([...defaultModules, ...(usage?.modules || [])])], [usage?.modules]);
	const models = useMemo(() => (usage?.models || []).filter((item) => item !== '').sort((a, b) => a.localeCompare(b)), [usage?.models]);
	const rows = usage?.rows || [];
	const trendRows = useMemo(() => aggregateByDate(rows).slice(-14), [rows]);
	const maxTrendTotal = Math.max(...trendRows.map((row) => row.total_tokens), 1);
	const modelCoverage = useMemo(() => aggregateModels(rows), [rows]);

	return (
		<section className="token-usage-workspace" aria-label="Token统计">
			<header className="token-usage-hero">
				<div>
					<span className="workspace-kicker">USAGE ANALYTICS</span>
					<h2>Token 统计</h2>
					<p>真实用量来自模型返回的 usage；本地估算单独展示，不并入真实总量。</p>
					{rows.some(row => row.module === 'review-legacy') && <p>历史复盘用量按旧版调用路径推定归类，保留原始金额，无法进一步拆分采集、整理和分析。</p>}
				</div>
				<button type="button" className="token-usage-refresh" onClick={() => void loadUsage()} disabled={state === 'loading'}>
					{state === 'loading' ? <LoaderCircle className="spin" size={16} /> : <RefreshCw size={16} />}刷新数据
				</button>
			</header>

			<section className="token-usage-control-panel">
				<div className="token-usage-period-tabs" role="tablist" aria-label="统计周期">
					<button type="button" role="tab" aria-selected={period === 'day'} className={period === 'day' ? 'active' : ''} onClick={() => setPeriod('day')}>按日</button>
					<button type="button" role="tab" aria-selected={period === 'month'} className={period === 'month' ? 'active' : ''} onClick={() => setPeriod('month')}>按月</button>
				</div>
				<label><span>开始日期</span><span className="token-usage-input"><CalendarDays size={14} /><input type="date" value={from} onChange={(event) => setFrom(event.target.value)} /></span></label>
				<label><span>结束日期</span><span className="token-usage-input"><CalendarDays size={14} /><input type="date" value={to} onChange={(event) => setTo(event.target.value)} /></span></label>
				<label><span>功能模块</span><span className="token-usage-input"><Database size={14} /><select value={module} onChange={(event) => setModule(event.target.value)}><option value="">全部功能模块</option>{modules.map((item) => <option value={item} key={item}>{moduleLabels[item] || item}</option>)}</select></span></label>
				<label><span>模型</span><span className="token-usage-input"><Database size={14} /><select value={model} onChange={(event) => setModel(event.target.value)}><option value="">全部模型</option>{models.map((item) => <option value={item} key={item}>{item}</option>)}</select></span></label>
				<button type="button" className="token-usage-query" onClick={() => void loadUsage()} disabled={state === 'loading'}><BarChart3 size={15} />查询</button>
			</section>

			{state === 'error' && (
				<div className="token-usage-error" role="alert">
					<span>Token 统计暂时无法读取，请稍后重试。</span>
					<button type="button" onClick={() => void loadUsage()}>重试</button>
				</div>
			)}
			<section className="token-usage-stat-grid">
				<TokenStat label="真实消耗" value={state === 'loading' && !usage ? '…' : formatNumber(usage?.total.total_tokens || 0)} detail="模型返回的 usage" tone="primary" />
				<TokenStat label="估算消耗" value={state === 'loading' && !usage ? '…' : formatNumber(usage?.total.estimated_total_tokens || 0)} detail="模型未返回时的本地估算" tone="estimated" />
				<TokenStat label="输入 Token" value={state === 'loading' && !usage ? '…' : formatNumber(usage?.total.prompt_tokens || 0)} detail="Prompt tokens" />
				<TokenStat label="输出 Token" value={state === 'loading' && !usage ? '…' : formatNumber(usage?.total.completion_tokens || 0)} detail="Completion tokens" />
			</section>

			<section className="token-usage-detail-grid">
				<div className="token-usage-panel">
					<header><div><span>消耗趋势 · 真实用量</span><strong>{period === 'day' ? '按日汇总趋势' : '按月汇总趋势'}</strong></div><Sigma size={18} /></header>
					{trendRows.length ? (
						<div className="token-usage-bars">
							{trendRows.map((row) => (
								<div
									className="token-usage-bar-row"
									key={row.date}
									title={`${row.date} · 输入 ${formatNumber(row.prompt_tokens)} / 输出 ${formatNumber(row.completion_tokens)}${row.estimated_total_tokens > 0 ? ` / 估算 ${formatNumber(row.estimated_total_tokens)}` : ''}`}
								>
									<span>{row.date}</span>
									<div><i style={{ width: row.total_tokens > 0 ? `${Math.max((row.total_tokens / maxTrendTotal) * 100, 2)}%` : '0%' }} /></div>
									<strong>{formatNumber(row.total_tokens)}</strong>
								</div>
							))}
						</div>
					) : <EmptyUsage loading={state === 'loading' && !usage} />}
				</div>
				<div className="token-usage-panel token-usage-module-panel">
					<header><div><span>模块分布</span><strong>功能模块消耗</strong></div><Database size={18} /></header>
					{rows.length ? <div className="token-usage-module-list">{aggregateModules(rows).map((row) => <div className="token-usage-module-row" key={row.module}><div><span>{moduleLabels[row.module] || row.module}</span><small>{row.module}{row.estimated_total_tokens > 0 ? ` · 估算 ${formatNumber(row.estimated_total_tokens)}` : ''}</small></div><strong>{formatNumber(row.total_tokens)}</strong></div>)}</div> : <EmptyUsage loading={state === 'loading' && !usage} />}
				</div>
			</section>

			<section className="token-usage-panel token-usage-model-panel">
				<header><div><span>真实 Usage 覆盖</span><strong>按模型识别缺口（缺口优先）</strong></div><Database size={18} /></header>
				{rows.length ? <div className="token-usage-model-list">{modelCoverage.map((row) => <div className="token-usage-model-row" key={row.model}><div><span>{row.model || '未知模型'}</span><small>真实 {formatNumber(row.total_tokens)} · 估算 {formatNumber(row.estimated_total_tokens)}</small></div><em className={row.total_tokens > 0 ? 'ok' : 'missing'}>{row.total_tokens > 0 ? '已返回' : '缺口'}</em></div>)}</div> : <EmptyUsage loading={state === 'loading' && !usage} />}
			</section>

			<section className="token-usage-panel token-usage-table-panel">
				<header><div><span>明细记录</span><strong>{period === 'day' ? '每日 Token 消耗' : '每月 Token 消耗'}</strong></div><small>{from} 至 {to} · 估算值不并入总量</small></header>
				{rows.length ? <div className="token-usage-data-table" data-tt-grid="token-usage"><div className="token-usage-data-row token-usage-data-head"><span>日期</span><span>功能模块</span><span>模型</span><span>输入</span><span>输出</span><span>真实总量</span><span>估算</span></div>{rows.slice().reverse().map((row) => <div className="token-usage-data-row" data-tt-row key={`${row.date}-${row.module}-${row.model}-${row.runtime || "legacy"}`}><span>{row.date}</span><span>{moduleLabels[row.module] || row.module}</span><span>{row.model || '未知'}{row.runtime ? ` · ${row.runtime === 'codex' ? 'Codex' : 'Hermes'}` : ''}</span><span data-tt-value={row.prompt_tokens}>{formatNumber(row.prompt_tokens)}</span><span data-tt-value={row.completion_tokens}>{formatNumber(row.completion_tokens)}</span><strong data-tt-value={row.total_tokens}>{formatNumber(row.total_tokens)}</strong><span data-tt-value={row.estimated_total_tokens > 0 ? row.estimated_total_tokens : ''} className="token-usage-estimated">{row.estimated_total_tokens > 0 ? formatNumber(row.estimated_total_tokens) : '—'}</span></div>)}</div> : <EmptyUsage loading={state === 'loading' && !usage} />}
			</section>
		</section>
	);
}

function TokenStat({ label, value, detail, tone = '' }: { label: string; value: string; detail: string; tone?: string }) {
	return <div className={`token-usage-stat ${tone}`}><span>{label}</span><strong>{value}</strong><small>{detail}</small></div>;
}

function EmptyUsage({ loading = false }: { loading?: boolean }) {
	return <div className="token-usage-empty-page">{loading ? <LoaderCircle className="spin" size={20} /> : <Database size={20} />}<span>{loading ? '正在加载 Token 统计…' : '当前范围暂无 Token usage 数据'}</span>{!loading && <small>模型返回真实 usage 后会自动出现在这里；本地估算单独记录。</small>}</div>;
}

function aggregateByDate(rows: TokenUsageSummary['rows']) {
	const totals = new Map<string, { prompt_tokens: number; completion_tokens: number; total_tokens: number; estimated_total_tokens: number }>();
	rows.forEach((row) => {
		const current = totals.get(row.date) || { prompt_tokens: 0, completion_tokens: 0, total_tokens: 0, estimated_total_tokens: 0 };
		totals.set(row.date, {
			prompt_tokens: current.prompt_tokens + row.prompt_tokens,
			completion_tokens: current.completion_tokens + row.completion_tokens,
			total_tokens: current.total_tokens + row.total_tokens,
			estimated_total_tokens: current.estimated_total_tokens + row.estimated_total_tokens,
		});
	});
	return [...totals.entries()]
		.map(([date, counts]) => ({ date, ...counts }))
		.sort((a, b) => a.date.localeCompare(b.date));
}

function aggregateModules(rows: TokenUsageSummary['rows']) {
	const totals = new Map<string, { total_tokens: number; estimated_total_tokens: number }>();
	rows.forEach((row) => {
		const current = totals.get(row.module) || { total_tokens: 0, estimated_total_tokens: 0 };
		totals.set(row.module, {
			total_tokens: current.total_tokens + row.total_tokens,
			estimated_total_tokens: current.estimated_total_tokens + row.estimated_total_tokens,
		});
	});
	return [...totals.entries()].map(([module, counts]) => ({ module, ...counts })).sort((a, b) => (b.total_tokens + b.estimated_total_tokens) - (a.total_tokens + a.estimated_total_tokens));
}

function aggregateModels(rows: TokenUsageSummary['rows']) {
	const totals = new Map<string, { total_tokens: number; estimated_total_tokens: number }>();
	rows.forEach((row) => {
		const model = row.model || '';
		const current = totals.get(model) || { total_tokens: 0, estimated_total_tokens: 0 };
		totals.set(model, {
			total_tokens: current.total_tokens + row.total_tokens,
			estimated_total_tokens: current.estimated_total_tokens + row.estimated_total_tokens,
		});
	});
	return [...totals.entries()]
		.map(([model, counts]) => ({ model, ...counts }))
		.sort((a, b) => {
			const aMissing = a.total_tokens === 0 ? 1 : 0;
			const bMissing = b.total_tokens === 0 ? 1 : 0;
			if (aMissing !== bMissing) return bMissing - aMissing;
			return (b.estimated_total_tokens + b.total_tokens) - (a.estimated_total_tokens + a.total_tokens);
		});
}
