import { useCallback, useEffect, useRef, useState } from 'react';
import { BackendRequestError, requestJSON, type BackendConfig } from './backend';
import { isResearchRunning, type ResearchJob, type ResearchJobSummary, type ResearchRequest, type ResearchVerification } from './stock-research';

const POLL_INTERVAL_MS = 1500;
const BASE_RETRY_DELAY_MS = 3000;
const MAX_RETRY_DELAY_MS = 15000;

function isPermanentPollError(reason: unknown): boolean {
	return reason instanceof BackendRequestError
		&& reason.status >= 400
		&& reason.status < 500
		&& reason.status !== 408
		&& reason.status !== 429;
}

export function researchPollRetryDelayMs(failures: number): number {
	const exponent = Math.max(0, Math.min(failures - 1, 3));
	return Math.min(BASE_RETRY_DELAY_MS * (2 ** exponent), MAX_RETRY_DELAY_MS);
}

const selectionKey = 'easy-stock.stock-research.selected.v1';
function readSelection() { try { return window.localStorage.getItem(selectionKey) || ''; } catch { return ''; } }
function rememberSelection(id: string) { try { if (id) window.localStorage.setItem(selectionKey, id); else window.localStorage.removeItem(selectionKey); } catch { /* Backend history remains authoritative. */ } }

export function useStockResearch(config: BackendConfig | null) {
	const [selectedID, setSelectedID] = useState(readSelection);
	const [job, setJob] = useState<ResearchJob | null>(null);
	const [history, setHistory] = useState<ResearchJobSummary[]>([]);
	const [error, setError] = useState('');
	const [starting, setStarting] = useState(false);
	const [verifying, setVerifying] = useState(false);
	const [selectionVersion, setSelectionVersion] = useState(0);
	const sequence = useRef(0);
	const latestJob = useRef<ResearchJob | null>(null);
	const refreshHistory = useCallback(async () => {
		if (!config) return;
		try { const response = await requestJSON<{ data: ResearchJobSummary[] }>(config, '/api/v1/instruments/research'); setHistory(response.data); }
		catch (reason) { setError(reason instanceof Error ? reason.message : '研究历史读取失败'); }
	}, [config]);

	useEffect(() => { void refreshHistory(); }, [refreshHistory]);
	useEffect(() => {
		if (!config || !selectedID) return;
		const controller = new AbortController();
		const currentSequence = sequence.current;
		let timer: ReturnType<typeof setTimeout> | undefined;
		let failures = 0;
		const poll = async () => {
			try {
				const response = await requestJSON<{ data: ResearchJob }>(config, `/api/v1/instruments/research/${selectedID}`, { signal: controller.signal });
				if (controller.signal.aborted || currentSequence !== sequence.current) return;
				if (!sameResearchJob(latestJob.current, response.data)) {
					latestJob.current = response.data;
					setJob(response.data);
				}
				setError(''); failures = 0;
				if (isResearchRunning(response.data)) timer = setTimeout(poll, POLL_INTERVAL_MS);
				else void refreshHistory();
			} catch (reason) {
				if (controller.signal.aborted || currentSequence !== sequence.current) return;
				setError(reason instanceof Error ? reason.message : '研究任务读取失败');
				if (isPermanentPollError(reason)) return;
				failures += 1;
				timer = setTimeout(poll, researchPollRetryDelayMs(failures));
			}
		};
		void poll();
		return () => { controller.abort(); if (timer) clearTimeout(timer); };
	}, [config, selectedID, selectionVersion, refreshHistory]);

	const retryPoll = useCallback(() => {
		if (!selectedID) return;
		setError('');
		setSelectionVersion((value) => value + 1);
	}, [selectedID]);

	const open = useCallback((id: string) => { sequence.current++; latestJob.current = null; setJob(null); setError(''); setSelectedID(id); setSelectionVersion((value) => value + 1); rememberSelection(id); }, []);
	const clear = useCallback(() => open(''), [open]);
	const start = useCallback(async (request: ResearchRequest) => {
		if (!config) throw new Error('后端尚未连接');
		const current = ++sequence.current;
		setStarting(true); setError(''); latestJob.current = null; setJob(null); setSelectedID('');
		try {
			const response = await requestJSON<{ data: ResearchJob }>(config, '/api/v1/instruments/research', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(request) });
			if (sequence.current !== current) return;
			latestJob.current = response.data;
			setJob(response.data); setSelectedID(response.data.id); rememberSelection(response.data.id); void refreshHistory();
		} catch (reason) { if (sequence.current === current) setError(reason instanceof Error ? reason.message : '研究提交失败'); throw reason; }
		finally { setStarting(false); }
	}, [config, refreshHistory]);
	const resume = useCallback(async () => {
		if (!config || !job || starting) return;
		const current = ++sequence.current;
		setStarting(true); setError('');
		try {
			const response = await requestJSON<{ data: ResearchJob }>(config, `/api/v1/instruments/research/${job.id}/resume`, { method: 'POST' });
			if (sequence.current !== current) return;
			latestJob.current = response.data;
			setJob(response.data); setSelectedID(response.data.id); setSelectionVersion((value) => value + 1);
			rememberSelection(response.data.id); void refreshHistory();
		} catch (reason) { if (sequence.current === current) setError(reason instanceof Error ? reason.message : '继续研究失败'); }
		finally { setStarting(false); }
	}, [config, job, starting, refreshHistory]);
	const cancel = useCallback(async () => {
		if (!config || !job) return;
		try { await requestJSON(config, `/api/v1/instruments/research/${job.id}/cancel`, { method: 'POST' }); }
		catch (reason) { setError(reason instanceof Error ? reason.message : '停止失败'); }
	}, [config, job]);
	const remove = useCallback(async (id: string) => {
		if (!config) return false;
		try {
			await requestJSON(config, `/api/v1/instruments/research/${id}`, { method: 'DELETE' });
			if (id === selectedID) clear();
			await refreshHistory();
			return true;
		} catch (reason) { setError(reason instanceof Error ? reason.message : '删除失败'); return false; }
	}, [config, selectedID, clear, refreshHistory]);
	const verify = useCallback(async () => {
		if (!config || !job) return;
		setVerifying(true); const id = job.id;
		try {
			const response = await requestJSON<{ data: ResearchVerification }>(config, `/api/v1/instruments/research/${id}/verify`, { method: 'POST' });
			setJob((current) => current?.id === id ? { ...current, verification: response.data } : current);
		} catch (reason) { setError(reason instanceof Error ? reason.message : '核验失败'); }
		finally { setVerifying(false); }
	}, [config, job]);
	return { job, history, error, starting, verifying, selectedID, start, open, clear, cancel, resume, remove, verify, refreshHistory, retryPoll };
}

function sameResearchJob(previous: ResearchJob | null, next: ResearchJob) {
	if (!previous || previous.id !== next.id) return false;
	if (previous.status !== next.status || previous.stage !== next.stage || previous.message !== next.message || previous.updated_at !== next.updated_at || previous.completed_at !== next.completed_at || previous.error !== next.error) return false;
	const previousAnalysis = previous.analysis;
	const nextAnalysis = next.analysis;
	if (Boolean(previousAnalysis) !== Boolean(nextAnalysis)) return false;
	if (!previousAnalysis || !nextAnalysis) return true;
	return previousAnalysis.analysis_id === nextAnalysis.analysis_id && previousAnalysis.generated_at === nextAnalysis.generated_at && previousAnalysis.instrument_type === nextAnalysis.instrument_type;
}
