import {
	BookOpen,
	BrainCircuit,
	CalendarDays,
	ChevronDown,
	ChevronLeft,
	ChevronRight,
	Download,
	ExternalLink,
	FileInput,
	Globe2,
	GitCompareArrows,
	Github,
	ListChecks,
	MessageCircleMore,
	Plus,
	RefreshCw,
	Search,
	ShieldAlert,
	Sparkles,
	Target,
	Trash2,
	TrendingUp,
	RadioTower,
	Users,
	X,
	Zap,
} from 'lucide-react';
import { FormEvent, ReactNode, useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { AppSettings, BackendConfig, ReviewAuthor, ReviewAuthorDeleteResult, ReviewAutomationProfile, ReviewDailyAuthorView, ReviewDailyStockView, ReviewDailySummary, ReviewDailySummaryJob, ReviewDailySummaryWindow, ReviewDailyValidation, ReviewDailyValidationJob, ReviewPost, ReviewSource, ReviewSubscription, ReviewSyncResult, ReviewZsxqGroup, requestJSON } from '../lib/backend';
import { ReviewSchedulePanel } from './ReviewSchedulePanel';
import { ReviewSummaryHistory } from './ReviewSummaryHistory';
import { useReviewSummaryHistory } from '../lib/use-review-summary-history';
import { PortfolioTomorrowExpectation } from './PortfolioTomorrowExpectation';
import { applyTheme } from '../lib/theme';
import { validationResultMessage } from '../lib/review-validation';
import { confirmDialog } from './ConfirmDialog';
import { PersonalReviewJournal } from './PersonalReviewJournal';

type Props = {
	config: BackendConfig | null;
	refreshKey: number;
 onOpenNotificationSettings: () => void;
};

type LoadState = 'idle' | 'loading' | 'ready' | 'error';
type ReviewView = 'summary' | 'validation' | 'authors' | 'library';
type SummaryWindowDraft = { start: string; end: string };

const sourceTabs: Array<{ id: string; name: string }> = [
	{ id: 'all', name: '全部' },
	{ id: 'personal', name: '我的复盘日记' },
	{ id: 'xueqiu', name: '雪球' },
	{ id: 'taoguba', name: '淘股吧' },
	{ id: 'x', name: 'X' },
	{ id: 'zsxq', name: '知识星球' },
	{ id: 'wechat', name: '微信公众号' },
];

export function ReviewDiary({ config, refreshKey, onOpenNotificationSettings }: Props) {
	const [sources, setSources] = useState<ReviewSource[]>([]);
	const [authors, setAuthors] = useState<ReviewAuthor[]>([]);
	const [posts, setPosts] = useState<ReviewPost[]>([]);
	const [subscriptions, setSubscriptions] = useState<ReviewSubscription[]>([]);
	const [subscriptionsExpanded, setSubscriptionsExpanded] = useState(false);
	const [authorRailCollapsed, setAuthorRailCollapsed] = useState(() => typeof window !== 'undefined' && window.innerWidth < 1366);
	const [summaryWindowError, setSummaryWindowError] = useState('');
	const [reviewProfiles, setReviewProfiles] = useState<ReviewAutomationProfile[]>([]);
	const [total, setTotal] = useState(0);
	const [activeSource, setActiveSource] = useState('all');
	const [activeAuthor, setActiveAuthor] = useState('all');
	const [selection, setSelection] = useState<{ id: string; imported?: ReviewPost }>({ id: '' });
	const diaryLoadSequence = useRef(0);
	const [query, setQuery] = useState('');
	const [appliedQuery, setAppliedQuery] = useState('');
	const [importURL, setImportURL] = useState('');
	const [state, setState] = useState<LoadState>('idle');
	const [importing, setImporting] = useState(false);
	const [subscriptionSource, setSubscriptionSource] = useState('xueqiu');
	const [subscriptionConfigID, setSubscriptionConfigID] = useState('');
	const [subscriptionName, setSubscriptionName] = useState('');
	const [homepageURL, setHomepageURL] = useState('');
	const [savingSubscription, setSavingSubscription] = useState(false);
	const [zsxqGroups, setZsxqGroups] = useState<ReviewZsxqGroup[]>([]);
	const [zsxqGroupsLoading, setZsxqGroupsLoading] = useState(false);
	const [zsxqGroupsError, setZsxqGroupsError] = useState('');
	const [syncing, setSyncing] = useState('');
	const [analyzing, setAnalyzing] = useState('');
	const [deletingPost, setDeletingPost] = useState('');
	const [deletingAuthor, setDeletingAuthor] = useState('');
	const [dailySummary, setDailySummary] = useState<ReviewDailySummary | null>(null);
	const [dailySummaryJob, setDailySummaryJob] = useState<ReviewDailySummaryJob | null>(null);
	const [storedDailyValidation, setDailyValidation] = useState<ReviewDailyValidation | null>(null);
	const [storedDailyValidationJob, setDailyValidationJob] = useState<ReviewDailyValidationJob | null>(null);
	const [reviewView, setReviewView] = useState<ReviewView>('library');
	const personalActive = reviewView === 'library' && activeSource === 'personal';
	const [summarizingDaily, setSummarizingDaily] = useState(false);
	const [validatingDaily, setValidatingDaily] = useState(false);
	const [loadingSummaryWindow, setLoadingSummaryWindow] = useState(false);
	const [notice, setNotice] = useState('');
	const [error, setError] = useState('');
	const [summaryWindow, setSummaryWindow] = useState<SummaryWindowDraft | null>(null);
	const summaryHistory = useReviewSummaryHistory(config, dailySummary, refreshKey);
	const visibleDailySummary = summaryHistory.summary;
	const validationSummaryDate = summaryHistory.displayDate;
	const dailyValidation = storedDailyValidation?.summary_date === validationSummaryDate ? storedDailyValidation : null;
	const dailyValidationJob = storedDailyValidationJob?.summary_date === validationSummaryDate ? storedDailyValidationJob : null;
	const validationDateRef = useRef(validationSummaryDate);
	validationDateRef.current = validationSummaryDate;

	const loadDiary = useCallback(async () => {
		const loadID = ++diaryLoadSequence.current;
		if (!config || activeSource === 'personal') return;
		setState('loading');
		setError('');
		const params = new URLSearchParams({ limit: '80' });
		if (activeSource !== 'all') params.set('source', activeSource);
		if (activeAuthor !== 'all') params.set('author_id', activeAuthor);
		if (appliedQuery) params.set('q', appliedQuery);
		try {
			const [sourcePayload, authorPayload, postPayload, subscriptionPayload, settingsPayload, dailySummaryPayload, dailySummaryJobPayload] = await Promise.all([
				requestJSON<{ data: ReviewSource[] }>(config, '/api/v1/reviews/sources'),
				requestJSON<{ data: ReviewAuthor[] }>(config, `/api/v1/reviews/authors?source=${encodeURIComponent(activeSource)}`),
				requestJSON<{ data: ReviewPost[]; total: number }>(config, `/api/v1/reviews/posts?${params.toString()}`),
				requestJSON<{ data: ReviewSubscription[] }>(config, '/api/v1/reviews/subscriptions'),
				requestJSON<{ data: AppSettings }>(config, '/api/v1/settings'),
				requestJSON<{ data: ReviewDailySummary | null }>(config, '/api/v1/reviews/daily-summary'),
				requestJSON<{ data: ReviewDailySummaryJob }>(config, '/api/v1/reviews/daily-summary/status'),
			]);
			if (loadID !== diaryLoadSequence.current) return;
			setSources(sourcePayload.data || []);
			setAuthors(authorPayload.data || []);
			setPosts(postPayload.data || []);
			setTotal(postPayload.total || 0);
			setSubscriptions(subscriptionPayload.data || []);
			setReviewProfiles((settingsPayload.data.review_automation?.profiles || []).filter((profile) => profile.enabled));
			setDailySummary(dailySummaryPayload.data || null);
			setDailySummaryJob(dailySummaryJobPayload.data || null);
			setSelection((current) => current.imported || postPayload.data.some((post) => post.id === current.id) ? current : { id: postPayload.data[0]?.id || '' });
			setState('ready');
		} catch (loadError) {
			if (loadID !== diaryLoadSequence.current) return;
			setState('error');
			setError(loadError instanceof Error ? loadError.message : '复盘日记加载失败');
		}
	}, [activeAuthor, activeSource, appliedQuery, config]);

	useEffect(() => {
		void loadDiary();
	}, [loadDiary, refreshKey]);

	useEffect(() => {
		const available = reviewProfiles.filter((profile) => profile.source === subscriptionSource);
		if (!available.some((profile) => profile.id === subscriptionConfigID)) setSubscriptionConfigID(available[0]?.id || '');
	}, [reviewProfiles, subscriptionConfigID, subscriptionSource]);

	const dailySummaryRunning = dailySummaryJob?.status === 'running';
	const dailyValidationRunning = dailyValidationJob?.status === 'running';

	const viewSavedSummary = (date: string) => {
		summaryHistory.selectDate(date);
		setReviewView('summary');
	};

	const loadDailyValidationResult = useCallback(async (summaryDate = '') => {
		if (!config || !summaryDate) return null;
		const query = `?summary_date=${encodeURIComponent(summaryDate)}`;
		const payload = await requestJSON<{ data: ReviewDailyValidation | null; job: ReviewDailyValidationJob }>(config, `/api/v1/reviews/daily-validation${query}`);
		if (validationDateRef.current !== summaryDate) return null;
		setDailyValidation(payload.data || null);
		setDailyValidationJob(payload.job || null);
		return payload;
	}, [config]);

	useEffect(() => {
		setDailyValidation(null);
		setDailyValidationJob(null);
		if (!config || !validationSummaryDate) return;
		const controller = new AbortController();
		requestJSON<{ data: ReviewDailyValidation | null; job: ReviewDailyValidationJob }>(config, `/api/v1/reviews/daily-validation?summary_date=${encodeURIComponent(validationSummaryDate)}`, { signal: controller.signal })
			.then((payload) => {
				if (controller.signal.aborted) return;
				setDailyValidation(payload.data || null);
				setDailyValidationJob(payload.job || null);
			})
			.catch((cause) => { if (!controller.signal.aborted) setError(cause instanceof Error ? cause.message : '读取观点验证失败'); });
		return () => controller.abort();
	}, [config, validationSummaryDate, refreshKey]);

	useEffect(() => {
		if (!config || !dailySummaryRunning) return;
		let active = true;
		const poll = async () => {
			try {
				const statusPath = summaryWindowQuery(dailySummaryJob?.window_start, dailySummaryJob?.window_end, '/api/v1/reviews/daily-summary/status');
				const payload = await requestJSON<{ data: ReviewDailySummaryJob }>(config, statusPath);
				if (!active) return;
				if ((payload.data.status === 'succeeded' || payload.data.status === 'partial') && payload.data.summary_available) {
					const summaryPath = summaryWindowQuery(payload.data.window_start, payload.data.window_end, '/api/v1/reviews/daily-summary');
					const summaryPayload = await requestJSON<{ data: ReviewDailySummary | null }>(config, summaryPath);
					if (!active) return;
					setDailySummary(summaryPayload.data || null);
					summaryHistory.refresh();
					setNotice(payload.data.status === 'partial' ? '总结已部分完成，成功内容已保存在本机，可在历史复盘中查看' : '综合复盘已完成，结果已保存在本机，可在历史复盘中查看');
				} else if (payload.data.status === 'failed') {
					setNotice('');
				}
				setDailySummaryJob(payload.data);
			} catch {
				// A later poll or returning to this page will recover persisted status.
			}
		};
		void poll();
		const timer = window.setInterval(() => void poll(), 3000);
		return () => { active = false; window.clearInterval(timer); };
	}, [config, dailySummaryJob?.window_end, dailySummaryJob?.window_start, dailySummaryRunning, summaryHistory.refresh]);

	useEffect(() => {
		if (!config || !dailyValidationRunning) return;
		let active = true;
		const poll = async () => {
			try {
				const query = dailyValidationJob?.summary_date ? `?summary_date=${encodeURIComponent(dailyValidationJob.summary_date)}` : '';
				const payload = await requestJSON<{ data: ReviewDailyValidationJob }>(config, `/api/v1/reviews/daily-validation/status${query}`);
				if (!active) return;
				setDailyValidationJob(payload.data);
				if (payload.data.status === 'succeeded' && payload.data.result_available) {
					const result = await loadDailyValidationResult(payload.data.summary_date || '');
					if (!active) return;
					if (result?.data) setNotice('昨日观点验证已完成并保存，可随时回来复核');
				}
				if (payload.data.status === 'failed') setError(payload.data.error || payload.data.message || '昨日观点验证失败');
			} catch {
				// Persisted jobs are reloaded when the page is reopened; transient polling failures are safe to ignore.
			}
		};
		void poll();
		const timer = window.setInterval(() => void poll(), 3000);
		return () => { active = false; window.clearInterval(timer); };
	}, [config, dailyValidationJob?.summary_date, dailyValidationRunning, loadDailyValidationResult]);

	const openDailyValidation = useCallback(async () => {
		setReviewView('validation');
		if (dailyValidation || !config) return;
		setValidatingDaily(true);
		setError('');
		try {
			const payload = await loadDailyValidationResult(validationSummaryDate);
			if (payload && !payload.data) {
				const message = validationResultMessage(payload.job);
				if (payload.job.status === 'failed' || payload.job.status === 'succeeded') setError(message);
				else setNotice(message);
			}
		} catch (cause) {
			setError(cause instanceof Error ? readableAPIError(cause.message) : '读取昨日观点验证失败');
		} finally {
			setValidatingDaily(false);
		}
	}, [config, dailyValidation, validationSummaryDate, loadDailyValidationResult]);

	const selectedPost = posts.find((post) => post.id === selection.id) || selection.imported || posts[0];
	const clearImportedSelection = () => setSelection((current) => current.imported ? { id: current.id } : current);

	const sourceMap = useMemo(() => new Map(sources.map((source) => [source.id, source])), [sources]);

	const submitSearch = (event: FormEvent) => {
		event.preventDefault();
		clearImportedSelection();
		setAppliedQuery(query.trim());
	};

	const addSubscription = async (event: FormEvent) => {
		event.preventDefault();
		if (!config || !homepageURL.trim()) return;
		setSavingSubscription(true); setError(''); setNotice('');
		try {
			await requestJSON(config, '/api/v1/reviews/subscriptions', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ source: subscriptionSource, homepage_url: homepageURL.trim(), name: subscriptionName.trim(), config_id: subscriptionConfigID }) });
			setHomepageURL(''); setSubscriptionName(''); setNotice('订阅已添加，点击“立即同步”可马上抓取'); await loadDiary();
		} catch (cause) { setError(cause instanceof Error ? readableAPIError(cause.message) : '添加订阅失败'); } finally { setSavingSubscription(false); }
	};

	const loadZsxqGroups = async () => {
		if (!config) return;
		setZsxqGroupsLoading(true); setZsxqGroupsError('');
		try {
			const payload = await requestJSON<{ data: ReviewZsxqGroup[] }>(config, '/api/v1/reviews/zsxq/groups');
			setZsxqGroups(payload.data || []);
		} catch (cause) {
			setZsxqGroupsError(cause instanceof Error ? readableAPIError(cause.message) : '读取知识星球列表失败');
		} finally { setZsxqGroupsLoading(false); }
	};

	const syncSubscriptions = async (id = '') => {
		if (!config) return; setSyncing(id || 'all'); setError(''); setNotice('');
		try {
			const path = id ? `/api/v1/reviews/subscriptions/${id}/sync` : '/api/v1/reviews/sync';
			const payload = await requestJSON<{ data: ReviewSyncResult | ReviewSyncResult[] }>(config, path, { method: 'POST' });
			const results = Array.isArray(payload.data) ? payload.data : [payload.data];
			const imported = results.reduce((sum, item) => sum + (item.imported || 0), 0); const analyzed = results.reduce((sum, item) => sum + (item.analyzed || 0), 0);
			const syncErrors = results.map((item) => item.error).filter(Boolean);
			await loadDiary();
			if (syncErrors.length) setError(`同步未完成：${syncErrors.join('；')}${imported ? `；已新增 ${imported} 篇` : ''}`);
			else setNotice(`同步完成：新增 ${imported} 篇，AI 提炼 ${analyzed} 篇`);
		} catch (cause) {
			await loadDiary();
			setError(cause instanceof Error ? readableAPIError(cause.message) : '同步失败');
		} finally { setSyncing(''); }
	};

	const deleteSubscription = async (id: string) => {
		if (!config) return; setError('');
		try { await requestJSON(config, `/api/v1/reviews/subscriptions/${id}`, { method: 'DELETE' }); await loadDiary(); } catch (cause) { setError(cause instanceof Error ? readableAPIError(cause.message) : '删除订阅失败'); }
	};

	const analyzePost = async (id: string) => {
		if (!config) return; setAnalyzing(id); setError('');
		try {
			const payload = await requestJSON<{ data: ReviewPost }>(config, `/api/v1/reviews/posts/${id}/analyze`, { method: 'POST' });
			setSelection((current) => current.imported?.id === id ? { id, imported: payload.data } : current);
			setPosts((current) => current.map((post) => post.id === id ? payload.data : post));
		} catch (cause) { setError(cause instanceof Error ? readableAPIError(cause.message) : 'AI 提炼失败'); } finally { setAnalyzing(''); }
	};

	const deletePost = async (post: ReviewPost) => {
		if (!config || deletingPost || deletingAuthor) return;
		const ok = await confirmDialog({
			title: `删除《${post.title}》`,
			message: '本机保存的文章正文和这篇文章自身的 AI 提炼缓存都会一并删除。此操作不可撤销。',
			confirmText: '删除',
			tone: 'danger',
		});
		if (!ok) return;
		setDeletingPost(post.id); setError(''); setNotice('');
		try {
			await requestJSON(config, `/api/v1/reviews/posts/${post.id}`, { method: 'DELETE' });
			setSelection((current) => current.id === post.id ? { id: '' } : current);
			await loadDiary();
			setNotice('文章内容和本地缓存已删除');
		} catch (cause) {
			setError(cause instanceof Error ? readableAPIError(cause.message) : '删除文章失败');
		} finally {
			setDeletingPost('');
		}
	};

	const deleteAuthor = async (author: ReviewAuthor) => {
		if (!config || deletingAuthor || deletingPost) return;
		const ok = await confirmDialog({
			title: `删除作者「${author.name}」`,
			message: `将永久删除本机保存的 ${author.post_count} 篇文章及其 AI 分析缓存，匹配的自动订阅也会一并删除，系统不会在后台自动恢复该作者。此操作不可撤销。`,
			confirmText: '删除',
			tone: 'danger',
		});
		if (!ok) return;
		const authorKey = `${author.source}:${author.id}`;
		setDeletingAuthor(authorKey); setError(''); setNotice('');
		try {
			const payload = await requestJSON<{ data: ReviewAuthorDeleteResult }>(config, `/api/v1/reviews/authors/${encodeURIComponent(author.id)}?source=${encodeURIComponent(author.source)}`, { method: 'DELETE' });
			setSelection((current) => current.imported?.author_id === author.id && current.imported.source === author.source ? { id: '' } : current);
			setDailySummary(null);
			setDailySummaryJob(null);
			summaryHistory.reset();
			setDailyValidation(null);
			setDailyValidationJob(null);
			if (activeAuthor === author.id) {
				setActiveAuthor('all');
			} else {
				await loadDiary();
			}
			const subscriptionNotice = payload.data.subscriptions_deleted ? `，并移除 ${payload.data.subscriptions_deleted} 个自动订阅` : '';
			setNotice(`已删除作者“${payload.data.author_name}”及 ${payload.data.posts_deleted} 篇文章${subscriptionNotice}`);
		} catch (cause) {
			setError(cause instanceof Error ? readableAPIError(cause.message) : '删除作者失败');
		} finally {
			setDeletingAuthor('');
		}
	};

	const fallbackSummaryWindow = (): SummaryWindowDraft => {
		const now = new Date();
		const shanghai = shanghaiDateTimeParts(now);
		const today = new Date(Date.UTC(shanghai.year, shanghai.month - 1, shanghai.day));
		const afterClose = shanghai.hour >= 15;
		const isWeekday = today.getUTCDay() !== 0 && today.getUTCDay() !== 6;
		let sessionDate = isWeekday && afterClose ? today : previousWeekday(today);
		let nextDate = isWeekday && !afterClose ? today : nextWeekday(sessionDate);
		if (!isWeekday) {
			sessionDate = previousWeekday(today);
			nextDate = nextWeekday(today);
		}
		return {
			start: formatCalendarDateTime(sessionDate, 15, 0),
			end: formatCalendarDateTime(nextDate, 9, 30),
		};
	};

	const openSummaryWindow = async () => {
		if (dailySummaryRunning) {
			window.setTimeout(() => document.getElementById('daily-summary-job')?.scrollIntoView({ behavior: 'smooth', block: 'center' }), 30);
			return;
		}
		if (!config) return;
		setLoadingSummaryWindow(true);
		setError('');
		setSummaryWindowError('');
		try {
			const payload = await requestJSON<{ data: ReviewDailySummaryWindow }>(config, '/api/v1/reviews/daily-summary/window');
			setSummaryWindow({
				start: toDateTimeLocal(new Date(payload.data.window_start)),
				end: toDateTimeLocal(new Date(payload.data.window_end)),
			});
		} catch (cause) {
			setSummaryWindow(fallbackSummaryWindow());
			setError(cause instanceof Error ? readableAPIError(cause.message) : '默认复盘时间加载失败，请检查后手动调整');
		} finally {
			setLoadingSummaryWindow(false);
		}
	};

	const summarizeToday = async (regenerate = false, selectedWindow?: SummaryWindowDraft) => {
		if (!config) return;
		if (dailySummaryRunning) {
			window.setTimeout(() => document.getElementById('daily-summary-job')?.scrollIntoView({ behavior: 'smooth', block: 'center' }), 30);
			return;
		}
		if (dailySummary && !dailySummary.partial && !selectedWindow && !regenerate) {
			setReviewView('summary');
			window.setTimeout(() => document.getElementById('daily-viewpoint-summary')?.scrollIntoView({ behavior: 'smooth', block: 'start' }), 30);
			return;
		}
		const chosenWindow = selectedWindow || fallbackSummaryWindow();
		setSummarizingDaily(true); setError(''); setNotice('');
		try {
			const payload = await requestJSON<{ data: ReviewDailySummaryJob }>(config, '/api/v1/reviews/daily-summary', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ force: regenerate, window_start: toRFC3339(chosenWindow.start), window_end: toRFC3339(chosenWindow.end) }) });
			setDailySummaryJob(payload.data);
			if (payload.data.status === 'succeeded' && payload.data.summary_available) {
				viewSavedSummary(payload.data.trade_date);
				setNotice('今日观点总结已从本机缓存加载');
				window.setTimeout(() => document.getElementById('daily-viewpoint-summary')?.scrollIntoView({ behavior: 'smooth', block: 'start' }), 30);
			} else {
				setNotice('AI总结任务已提交，预计需要几分钟；你可以先浏览其他页面，稍后回来查看结果');
				window.setTimeout(() => document.getElementById('daily-summary-job')?.scrollIntoView({ behavior: 'smooth', block: 'center' }), 30);
			}
		} catch (cause) {
			setError(cause instanceof Error ? readableAPIError(cause.message) : '今日大V观点总结失败');
		} finally {
			setSummarizingDaily(false);
		}
	};

	const confirmSummaryWindow = () => {
		if (!summaryWindow) return;
		if (!summaryWindow.start || !summaryWindow.end) {
			setSummaryWindowError('请选择完整的开始和结束时间');
			return;
		}
		if (new Date(`${summaryWindow.start}:00+08:00`) >= new Date(`${summaryWindow.end}:00+08:00`)) {
			setSummaryWindowError('开始时间必须早于结束时间');
			return;
		}
		setSummaryWindowError('');
		const chosenWindow = summaryWindow;
		setSummaryWindow(null);
		void summarizeToday(true, chosenWindow);
	};

	const startDailyValidation = async (force = false) => {
		if (!config || !validationSummaryDate || validatingDaily || dailyValidationRunning || dailyValidationJob?.can_start === false) return;
		const summaryDate = validationSummaryDate;
		setValidatingDaily(true);
		setReviewView('validation');
		setError('');
		setNotice('');
		try {
			const payload = await requestJSON<{ data: ReviewDailyValidationJob }>(config, '/api/v1/reviews/daily-validation', {
				method: 'POST',
				headers: { 'Content-Type': 'application/json' },
				body: JSON.stringify({ force, summary_date: summaryDate }),
			});
			if (validationDateRef.current !== summaryDate) return;
			setDailyValidationJob(payload.data);
			if (payload.data.status === 'succeeded' && payload.data.result_available) {
				const result = await loadDailyValidationResult(payload.data.summary_date || '');
				if (result?.data) setNotice('已加载本机保存的昨日观点验证');
			} else {
				setNotice('验证任务已在后台开始，将依次采集盘面、规则核验并生成偏差解释');
			}
		} catch (cause) {
			setError(cause instanceof Error ? readableAPIError(cause.message) : '昨日观点验证启动失败');
		} finally {
			setValidatingDaily(false);
		}
	};

	const submitImport = async (event: FormEvent) => {
		event.preventDefault();
		if (!config || !importURL.trim()) return;
		setImporting(true);
		setError('');
		try {
			const payload = await requestJSON<{ data: ReviewPost }>(config, '/api/v1/reviews/import', {
				method: 'POST',
				headers: { 'Content-Type': 'application/json' },
				body: JSON.stringify({ url: importURL.trim() }),
			});
			setImportURL('');
			setActiveSource('all');
			setActiveAuthor('all');
			setAppliedQuery('');
			setQuery('');
			setSelection({ id: payload.data.id, imported: payload.data });
			setReviewView('library');
			await loadDiary();
		} catch (importError) {
			setError(importError instanceof Error ? readableAPIError(importError.message) : '文章导入失败');
		} finally {
			setImporting(false);
		}
	};

	return (
		<section className="review-diary">
			{summaryWindow && <SummaryWindowDialog value={summaryWindow} error={summaryWindowError} onChange={(next) => { setSummaryWindowError(''); setSummaryWindow(next); }} onClose={() => { setSummaryWindowError(''); setSummaryWindow(null); }} onConfirm={confirmSummaryWindow} submitting={summarizingDaily} />}
			{!personalActive && <>
			<header className="review-hero">
				<div>
					<div className="eyebrow">TRADER REVIEW JOURNAL</div>
					<p>先看跨作者结论，再下钻到单个作者与原文证据。</p>
				</div>
				<div className="review-hero-actions">
					<form className="review-import" onSubmit={submitImport}>
						<FileInput size={16} aria-hidden="true" />
						<input value={importURL} onChange={(event) => setImportURL(event.target.value)} placeholder="粘贴微信、雪球、淘股吧文章或 X 帖子链接" aria-label="文章链接" />
						<button type="submit" disabled={importing || !importURL.trim()}>{importing ? <RefreshCw className="spin" size={15} /> : <span>导入文章</span>}</button>
					</form>
					<button type="button" className="daily-summary-cta" disabled={summarizingDaily || loadingSummaryWindow} onClick={() => void openSummaryWindow()}>
						<span className="daily-summary-cta-icon">{summarizingDaily || loadingSummaryWindow || dailySummaryRunning ? <RefreshCw className="spin" size={17} /> : <BrainCircuit size={17} />}</span>
						<span><strong>{summarizingDaily ? '正在提交后台任务…' : loadingSummaryWindow ? '正在计算默认交易时段…' : dailySummaryRunning ? `AI复盘生成中 ${dailySummaryJob?.completed_authors || 0}/${dailySummaryJob?.total_authors || '—'}` : dailySummary ? '重新生成综合复盘' : '生成今日综合复盘'}</strong><small>{dailySummaryRunning ? dailySummaryJob?.message || '预计需要几分钟，可稍后回来查看' : '先选择文章时间窗口，再开始 AI 总结'}</small></span>
					</button>
				</div>
			</header>

			<ReviewSchedulePanel config={config} onOpenSettings={onOpenNotificationSettings} onView={(start) => viewSavedSummary(toDateTimeLocal(new Date(start)).slice(0, 10))} />
			</>}

			<nav className="review-view-tabs" aria-label="复盘日记视图">
				<button type="button" className={reviewView === 'library' ? 'active' : ''} onClick={() => setReviewView('library')}><BookOpen size={16} /><span><strong>原文资料</strong><small>{total} 篇本地文章</small></span></button>
				<button type="button" className={reviewView === 'summary' ? 'active' : ''} onClick={() => setReviewView('summary')}><BrainCircuit size={16} /><span><strong>AI总结</strong><small>结论、情景与验证</small></span></button>
				<button type="button" className={reviewView === 'validation' ? 'active' : ''} onClick={() => void openDailyValidation()}><ListChecks size={16} /><span><strong>昨日验证</strong><small>{dailyValidationRunning ? '正在核验盘面' : dailyValidation ? `${Number.isFinite(Number(dailyValidation.score)) ? Number(dailyValidation.score).toFixed(1) : '—'} 分 · ${dailyValidation.verification_date || '—'}` : '用今日盘面核对观点'}</small></span></button>
				<button type="button" className={reviewView === 'authors' ? 'active' : ''} onClick={() => setReviewView('authors')}><Users size={16} /><span><strong>作者观点</strong><small>{visibleDailySummary?.author_views?.length || 0} 位作者观点卡</small></span></button>
			</nav>

			{!personalActive && <>
			{reviewView !== 'library' && <ReviewSummaryHistory {...summaryHistory} onSelect={viewSavedSummary} onPage={summaryHistory.setOffset} onRetry={summaryHistory.refresh} />}

			{dailySummaryJob && dailySummaryJob.status !== 'idle' && <DailySummaryJobPanel job={dailySummaryJob} onView={() => { viewSavedSummary(dailySummaryJob.trade_date); window.setTimeout(() => document.getElementById('daily-viewpoint-summary')?.scrollIntoView({ behavior: 'smooth', block: 'start' }), 30); }} onResume={() => { const fallback = fallbackSummaryWindow(); void summarizeToday(false, { start: dailySummaryJob.window_start ? toDateTimeLocal(new Date(dailySummaryJob.window_start)) : fallback.start, end: dailySummaryJob.window_end ? toDateTimeLocal(new Date(dailySummaryJob.window_end)) : fallback.end }); }} onRetry={() => { const fallback = fallbackSummaryWindow(); setSummaryWindow({ start: dailySummaryJob.window_start ? toDateTimeLocal(new Date(dailySummaryJob.window_start)) : fallback.start, end: dailySummaryJob.window_end ? toDateTimeLocal(new Date(dailySummaryJob.window_end)) : fallback.end }); }} />}
			{dailyValidationJob && ['running', 'succeeded', 'failed'].includes(dailyValidationJob.status) && <DailyValidationJobPanel job={dailyValidationJob} onView={() => void openDailyValidation()} onRetry={() => void startDailyValidation(true)} />}

			{error && <div className="review-error"><ShieldAlert size={16} /><span>{error}</span>{!isWechatListUnavailableMessage(error) && <button type="button" onClick={() => void loadDiary()}>刷新页面</button>}</div>}
			{notice && <div className="review-notice"><Sparkles size={15} /><span>{notice}</span></div>}
			</>}

			{(reviewView === 'summary' || reviewView === 'authors') && summaryHistory.loadingSummary && <div className="review-empty" role="status"><RefreshCw className="spin" size={20} /><strong>正在读取已保存的复盘…</strong></div>}
			{reviewView === 'summary' && !summaryHistory.loadingSummary && (visibleDailySummary
				? <DailyViewpointSummary key={visibleDailySummary.trade_date} config={config} summary={visibleDailySummary} regenerating={summarizingDaily || dailySummaryRunning} onContinueFailed={visibleDailySummary.partial ? () => void summarizeToday(false, { start: toDateTimeLocal(new Date(visibleDailySummary.window_start)), end: toDateTimeLocal(new Date(visibleDailySummary.window_end)) }) : undefined} onRegenerate={() => setSummaryWindow({ start: toDateTimeLocal(new Date(visibleDailySummary.window_start)), end: toDateTimeLocal(new Date(visibleDailySummary.window_end)) })} onShowAuthors={() => setReviewView('authors')} />
				: <ReviewSummaryEmpty running={!!dailySummaryRunning} onGenerate={openSummaryWindow} onOpenLibrary={() => setReviewView('library')} />)}

			{reviewView === 'validation' && (dailyValidation
				? <DailyValidationView validation={dailyValidation} refreshing={validatingDaily || dailyValidationRunning} onRefresh={() => void startDailyValidation(true)} />
				: <DailyValidationEmpty running={validatingDaily || dailyValidationRunning} hasSummary={!!visibleDailySummary} job={dailyValidationJob} onValidate={() => void startDailyValidation(false)} onOpenSummary={() => setReviewView('summary')} />)}

			{reviewView === 'authors' && !summaryHistory.loadingSummary && (visibleDailySummary?.author_views?.length
				? <AuthorViewpointLibrary views={visibleDailySummary.author_views} tradeDate={visibleDailySummary.trade_date} />
				: <ReviewSummaryEmpty running={!!dailySummaryRunning} onGenerate={openSummaryWindow} onOpenLibrary={() => setReviewView('library')} authors />)}

			{reviewView === 'library' && <>
				<div className="review-source-row">
					<nav className="review-source-tabs" aria-label="复盘内容平台">
						{sourceTabs.map((tab) => {
							const status = sourceMap.get(tab.id);
							return <button type="button" className={activeSource === tab.id ? 'active' : ''} onClick={() => { clearImportedSelection(); setActiveSource(tab.id); setActiveAuthor('all'); if (tab.id === 'x') setSubscriptionSource('x'); }} key={tab.id}><span>{tab.name}</span>{status && <i className={`source-dot ${status.status}`} title={status.message} />}</button>;
						})}
					</nav>
				</div>

				{activeSource === 'personal' ? <PersonalReviewJournal config={config} refreshKey={refreshKey} /> : <>
				<details className="review-automation" open={subscriptionsExpanded} onToggle={(event) => setSubscriptionsExpanded(event.currentTarget.open)}>
					<summary><span><RadioTower size={16} /><strong>自动订阅与每日同步</strong><small>{subscriptions.filter((sub) => sub.source !== 'wechat').length ? `${subscriptions.filter((sub) => sub.source !== 'wechat').length} 个主页 · 后台定时检查` : '添加大V主页后，系统会每天自动获取新文章'}</small></span><button type="button" disabled={!subscriptions.some((sub) => sub.source !== 'wechat') || !!syncing} onClick={(event) => { event.preventDefault(); void syncSubscriptions(); }}>{syncing === 'all' ? <RefreshCw className="spin" size={14} /> : <RefreshCw size={14} />}立即同步</button></summary>
					<div className="review-automation-body">
						<div className="review-wechat-import-hint"><FileInput size={16} /><span><strong>微信公众号仅支持链接导入</strong><small>将具体文章链接粘贴到上方“导入文章”；不提供公众号自动订阅。</small></span></div>
						<form className="review-subscription-form" onSubmit={addSubscription}>
							<select aria-label="订阅平台" value={subscriptionSource} onChange={(event) => { const next = event.target.value; setSubscriptionSource(next); setSubscriptionConfigID(reviewProfiles.find((profile) => profile.source === next)?.id || ''); }}><option value="xueqiu">雪球</option><option value="taoguba">淘股吧</option><option value="zsxq">知识星球</option><option value="x">X</option></select>
							<select value={subscriptionConfigID} onChange={(event) => setSubscriptionConfigID(event.target.value)} aria-label="采集配置">{reviewProfiles.filter((profile) => profile.source === subscriptionSource).map((profile) => <option value={profile.id} key={profile.id}>{profile.name}</option>)}</select>
							<input value={subscriptionName} onChange={(event) => setSubscriptionName(event.target.value)} placeholder={subscriptionSource === 'zsxq' ? '星球名称（可选）' : '作者名称（可选）'} />
							<input value={homepageURL} onChange={(event) => setHomepageURL(event.target.value)} placeholder={subscriptionSource === 'x' ? '输入 @账号或 X 主页链接' : subscriptionSource === 'zsxq' ? '粘贴知识星球链接或 group_id' : '粘贴大V主页地址'} />
							<button type="submit" disabled={!homepageURL.trim() || !subscriptionConfigID || savingSubscription}>{savingSubscription ? <RefreshCw className="spin" size={14} /> : <Plus size={14} />}添加订阅</button>
						</form>
						{subscriptionSource === 'x' && !sourceMap.get('x')?.sync_ready && <small>在桌面设置的「大V复盘自动化」中添加 X 配置、登录并保存，即可同步关注账号。</small>}
						{subscriptionSource === 'zsxq' && <div className="review-zsxq-groups">
							<div className="review-zsxq-groups-head"><span><strong>知识星球需要星主开通 Skill 权限</strong><small>已加入不等于可同步。添加前先探测一下，避免同步后才看到失败。</small></span><button type="button" onClick={() => void loadZsxqGroups()} disabled={zsxqGroupsLoading}>{zsxqGroupsLoading ? <RefreshCw className="spin" size={14} /> : <RadioTower size={14} />}{zsxqGroupsLoading ? '探测中' : '检测我的星球'}</button></div>
							{zsxqGroups.length > 0 && <div className="review-zsxq-group-list">{zsxqGroups.map((group) => <button type="button" key={group.id} className={`review-zsxq-group ${group.readable ? 'ready' : 'limited'}`} title={group.message} onClick={() => { setHomepageURL(`https://wx.zsxq.com/group/${group.id}`); setSubscriptionName(group.name); }}><span>{group.name}</span><i>{group.readable ? '可同步' : '需星主开通'}</i></button>)}</div>}
							{zsxqGroupsError && <small className="review-zsxq-error" role="alert">{zsxqGroupsError}</small>}
						</div>}
						<div className="review-subscription-list">{subscriptions.map((sub) => {
							const lastSyncAt = new Date(sub.last_sync_at || '');
							const syncLabel = sub.last_sync_at && lastSyncAt.getUTCFullYear() > 1 ? `上次 ${formatDateTime(sub.last_sync_at)}`
								: sub.last_status === 'error' ? '尚未成功同步' : '等待首次同步';
							const status = sub.source === 'wechat' || sub.last_status === 'error' ? 'limited' : sub.last_status === 'ok' ? 'ready' : 'experimental';
							return <div key={sub.id}>
								<span className={`author-avatar ${sub.source}`}>{sub.name.slice(0, 1)}</span>
								<span>
									<strong>{sub.name}</strong>
									<small>{sourceLabel(sub.source)} · {sub.source === 'wechat' ? '旧订阅已停用，请通过链接导入文章' : `${reviewProfiles.find((profile) => profile.id === sub.config_id)?.name || '默认配置'} · ${syncLabel}`}</small>
									{sub.last_error && <small className="review-subscription-error">{sub.last_error}</small>}
								</span>
								<i className={`source-dot ${status}`} />
								<button type="button" title="立即同步该主页" disabled={!!syncing || sub.source === 'wechat'} onClick={() => void syncSubscriptions(sub.id)}>{syncing === sub.id ? <RefreshCw className="spin" size={14} /> : <RefreshCw size={14} />}</button>
								<button type="button" title="删除订阅" onClick={() => void deleteSubscription(sub.id)}><Trash2 size={14} /></button>
							</div>;
						})}</div>
					</div>
				</details>

				<div className={`review-layout${authorRailCollapsed ? ' is-authors-collapsed' : ''}`}>
				{authorRailCollapsed ? (
					<aside className="review-author-rail is-collapsed" aria-label="复盘作者">
						<button type="button" className="review-author-rail-toggle" onClick={() => setAuthorRailCollapsed(false)} title="展开复盘作者列表" aria-label="展开复盘作者列表" aria-expanded="false">
							<Users size={16} />
							<ChevronRight size={14} />
						</button>
					</aside>
				) : (
				<aside className="review-author-rail">
					<div className="review-section-heading"><div><span>关注列表</span><h3>复盘作者</h3></div><button type="button" className="review-author-rail-toggle" onClick={() => setAuthorRailCollapsed(true)} title="收起作者栏" aria-label="收起作者栏" aria-expanded="true"><ChevronLeft size={15} /></button></div>
					<div className="review-author-list">
						<div className="review-author-item all"><button type="button" className={`review-author-select ${activeAuthor === 'all' ? 'active' : ''}`} onClick={() => { clearImportedSelection(); setActiveAuthor('all'); }}><span className="author-avatar all"><Users size={15} /></span><span><strong>全部作者</strong><small>{total} 篇复盘</small></span></button></div>
						{authors.map((author) => {
							const authorKey = `${author.source}:${author.id}`;
							return <div className="review-author-item" key={`${author.source}-${author.id}`}><button type="button" className={`review-author-select ${activeAuthor === author.id ? 'active' : ''}`} onClick={() => { clearImportedSelection(); setActiveAuthor(author.id); }}><span className={`author-avatar ${author.source}`}>{author.name.slice(0, 1)}</span><span><strong>{author.name}</strong><small>{sourceLabel(author.source)} · {author.post_count}篇</small></span></button><button type="button" className="review-author-delete" title={`删除${author.name}及其全部文章`} aria-label={`删除作者${author.name}及其全部文章`} disabled={!!deletingAuthor || !!deletingPost} onClick={() => void deleteAuthor(author)}>{deletingAuthor === authorKey ? <RefreshCw className="spin" size={14} /> : <Trash2 size={14} />}</button></div>;
						})}
					</div>
					<div className="review-source-health">
						<strong>数据源状态</strong>
						{sources.map((source) => <div key={source.id}><i className={`source-dot ${source.status}`} /><span>{source.name}</span><em>{sourceStatusLabel(source.status)}</em></div>)}
					</div>
				</aside>
				)}

				<section className="review-feed-panel">
					<div className="review-feed-toolbar">
						<div><span>复盘时间流</span><strong>{total} 篇内容</strong></div>
						<form onSubmit={submitSearch}><Search size={15} /><input value={query} onChange={(event) => setQuery(event.target.value)} placeholder="搜索关键词、股票代码或题材" /><button type="submit">搜索</button></form>
					</div>
					<div className="review-feed-list">
						{posts.map((post, index) => {
							const day = formatDay(post.published_at);
							const previousDay = index > 0 ? formatDay(posts[index - 1].published_at) : '';
							const hasDateDivider = day !== previousDay;
							return <div className={`review-feed-entry ${hasDateDivider ? 'has-date-divider' : ''}`} key={post.id}>{hasDateDivider && <div className="review-date-divider"><CalendarDays size={14} /><span>{day}</span></div>}<button type="button" className={`review-post-card ${selectedPost?.id === post.id ? 'active' : ''}`} onClick={() => setSelection({ id: post.id })}><div className="review-post-meta"><span className={`source-badge ${post.source}`}>{sourceLabel(post.source)}</span><strong>{post.author_name}</strong><time>{formatClock(post.published_at)}</time></div><h3>{post.title}</h3><p>{post.digest || '暂无摘要'}</p><div className="review-post-tags">{post.related_themes.slice(0, 2).map((tag) => <span key={tag}>{tag}</span>)}{post.related_stocks.slice(0, 2).map((tag) => <span key={tag}>{tag}</span>)}</div></button><button type="button" className="review-post-delete" title="删除本地文章和缓存" aria-label={`删除《${post.title}》`} disabled={!!deletingPost || !!deletingAuthor} onClick={() => void deletePost(post)}>{deletingPost === post.id ? <RefreshCw className="spin" size={14} /> : <Trash2 size={14} />}</button></div>;
						})}
						{state === 'loading' && <div className="review-empty"><RefreshCw className="spin" size={22} /><strong>正在整理复盘内容</strong></div>}
						{state === 'ready' && !posts.length && <div className="review-empty"><MessageCircleMore size={24} /><strong>还没有复盘文章</strong><span>从上方粘贴文章链接开始建立自己的复盘资料库。</span></div>}
					</div>
				</section>

				<article className="review-reader">
					{selectedPost ? <>
						<div className="review-reader-heading"><div><span className={`source-badge ${selectedPost.source}`}>{sourceLabel(selectedPost.source)}</span><small>{selectedPost.author_name} · {formatDateTime(selectedPost.published_at)}</small></div><div className="review-reader-actions"><a href={selectedPost.original_url} target="_blank" rel="noreferrer">查看原文 <ExternalLink size={14} /></a><button type="button" title="删除本地文章和缓存" disabled={!!deletingPost || !!deletingAuthor} onClick={() => void deletePost(selectedPost)}>{deletingPost === selectedPost.id ? <RefreshCw className="spin" size={14} /> : <Trash2 size={14} />}删除</button></div></div>
						<div className="review-reader-scroll">
							<h2>{selectedPost.title}</h2>
							<div className={`review-ai-placeholder ${selectedPost.ai_summary ? 'ready' : ''}`}><Sparkles size={15} /><div><strong>Agent AI 复盘提炼</strong>{selectedPost.ai_summary ? <><p>{selectedPost.ai_summary}</p>{selectedPost.ai_key_points?.length > 0 && <ul>{selectedPost.ai_key_points.map((point) => <li key={point}>{point}</li>)}</ul>}{selectedPost.ai_outlook && <span><b>后市预期：</b>{selectedPost.ai_outlook}</span>}</> : <span>{selectedPost.ai_error || '在系统设置中配置 Agent 模型后，可自动提炼核心观点和后市预期。'}</span>}</div><button type="button" disabled={analyzing === selectedPost.id} onClick={() => void analyzePost(selectedPost.id)}>{analyzing === selectedPost.id ? <RefreshCw className="spin" size={14} /> : <Sparkles size={14} />}{selectedPost.ai_summary ? '重新提炼' : '立即提炼'}</button></div>
							<div className="review-article-text">{selectedPost.content_text || selectedPost.digest || '正文暂未获取，请查看原文。'}</div>
						</div>
						<footer><span>抓取时间 {formatDateTime(selectedPost.fetched_at)}</span><span>观点来源于原作者，不代表系统结论</span></footer>
					</> : <div className="review-reader-empty"><BookOpen size={28} /><strong>选择一篇复盘开始阅读</strong><span>文章正文只展示经过清洗的纯文本，原始页面可通过“查看原文”打开。</span></div>}
				</article>
				</div>
				</>}
			</>}
		</section>
	);
}

export function DailySummaryJobPanel({ job, onView, onResume, onRetry }: { job: ReviewDailySummaryJob; onView: () => void; onResume?: () => void; onRetry: () => void }) {
	const running = job.status === 'running';
	const succeeded = job.status === 'succeeded';
	const partial = job.status === 'partial';
	const progress = succeeded || partial ? 100 : job.stage === 'finalizing' ? 92 : job.stage === 'authors' && job.total_authors > 0 ? Math.min(85, 10 + Math.round((job.completed_authors / job.total_authors) * 75)) : job.stage === 'preparing' ? 6 : 0;
	const stageLabel = job.stage === 'preparing' ? '筛选有效文章' : job.stage === 'authors' ? '归纳作者观点' : job.stage === 'finalizing' ? '生成跨作者共识' : partial ? '总结部分完成' : succeeded ? '总结已完成' : '任务未完成';
	return <section className={`daily-summary-job ${job.status}`} id="daily-summary-job">
		<div className="daily-summary-job-icon">{running ? <RefreshCw className="spin" size={22} /> : succeeded ? <Sparkles size={22} /> : <ShieldAlert size={22} />}</div>
		<div className="daily-summary-job-copy"><span>AI 总结任务 · {stageLabel}</span><strong>{running ? '总结耗时较长，可以先去浏览其他内容' : partial ? '成功内容已保存在本机，可在历史复盘中查看' : succeeded ? '结果已保存在本机，可在历史复盘中查看' : '本次总结已停止'}</strong><p>{job.error || job.message}</p>{running && <div className="daily-summary-job-progress"><i style={{ width: `${progress}%` }} /><small>{job.total_authors > 0 ? `${job.completed_authors}/${job.total_authors} 位作者` : '正在准备文章'} · {progress}%</small></div>}</div>
		<div className="daily-summary-job-actions">{job.summary_available && <button type="button" onClick={onView}>查看结果</button>}{!running && !succeeded && onResume && <button type="button" onClick={onResume}>继续失败阶段</button>}{!running && !succeeded && <button type="button" onClick={onRetry}>全部重新生成</button>}{running && <small>离开此页面不会中断</small>}</div>
	</section>;
}

function DailyValidationJobPanel({ job, onView, onRetry }: { job: ReviewDailyValidationJob; onView: () => void; onRetry: () => void }) {
	const running = job.status === 'running';
	const succeeded = job.status === 'succeeded';
	const progress = succeeded ? 100 : job.stage === 'explaining' ? 82 : job.stage === 'evaluating' ? 58 : job.stage === 'collecting' ? 25 : 0;
	const stageLabel = job.stage === 'collecting' ? '采集今日盘面' : job.stage === 'evaluating' ? '规则核对观点' : job.stage === 'explaining' ? '生成偏差解释' : succeeded ? '验证已完成' : '任务未完成';
	return <section className={`daily-validation-job ${job.status}`} id="daily-validation-job">
		<div className="daily-validation-job-icon">{running ? <RefreshCw className="spin" size={20} /> : succeeded ? <Sparkles size={20} /> : <ShieldAlert size={20} />}</div>
		<div className="daily-validation-job-copy"><span>昨日复盘验证 · {stageLabel}</span><strong>{running ? '正在用今日收盘数据核验昨日判断' : succeeded ? '验证结果已保存到本机' : '本次验证已停止'}</strong><p>{job.error || job.message}</p>{running && <div className="daily-validation-job-progress"><i style={{ width: `${progress}%` }} /><small>{progress}% · 不会修改原始 AI 总结</small></div>}</div>
		<div className="daily-validation-job-actions">{job.result_available && <button type="button" onClick={onView}>查看验证结果</button>}{!running && <button type="button" onClick={onRetry} disabled={job.can_start === false}>{succeeded ? '重新验证' : '重试验证'}</button>}{running && <small>可离开页面，后台任务会继续</small>}</div>
	</section>;
}

export function DailyValidationEmpty({ running, hasSummary, job, onValidate, onOpenSummary }: { running: boolean; hasSummary: boolean; job: ReviewDailyValidationJob | null; onValidate: () => void; onOpenSummary: () => void }) {
	const waiting = job?.status === 'waiting';
	return <section className="daily-validation-empty"><div><ListChecks size={35} /><span>REVIEW VIEWPOINT VALIDATION</span><strong>{running ? '正在等待盘面验证结果' : waiting ? '已有复盘总结，等待核验日收盘' : hasSummary ? `${job?.summary_date || ''} 复盘观点尚未验证` : '请选择一份已保存的 AI 总结'}</strong><p>{job ? validationResultMessage(job) : '请选择复盘摘要中的日期；验证将使用其下一交易日的收盘数据，不会改写原始总结。'}</p><div>{!running && hasSummary && <button type="button" onClick={onValidate} disabled={!job || job.can_start === false}><ListChecks size={15} />{waiting ? '等待核验日收盘' : '开始观点验证'}</button>}<button type="button" className="secondary" onClick={onOpenSummary}><BrainCircuit size={15} />查看 AI 总结</button></div></div></section>;
}

function DailyValidationView({ validation, refreshing, onRefresh }: { validation: ReviewDailyValidation; refreshing: boolean; onRefresh: () => void }) {
	const verdictClass = (verdict: string) => `validation-verdict ${verdict}`;
	const scoreText = Number.isFinite(validation.score) ? validation.score.toFixed(1) : '—';
	// Older cached results may contain null for optional JSON arrays/objects.
	// Normalize them at the view boundary so one incomplete field cannot blank
	// the entire validation page.
	const market = validation.market || { expected_regime: '', actual_phase: '', verdict: 'unverified', summary: '', evidence: [] };
	const scenario = validation.scenario || { expected_key: '', expected_name: '', actual_key: '', actual_name: '', verdict: 'unverified', summary: '' };
	const directions = validation.directions || [];
	const stocks = validation.stocks || [];
	const checklist = validation.checklist || [];
	const dataQuality = validation.data_quality || [];
	return <section className="daily-validation-view">
		<header className="daily-validation-heading">
			<div><span><ListChecks size={15} />YESTERDAY VIEWPOINT VALIDATION</span><h2>{validation.summary_date} 复盘观点验证</h2><p>{validation.headline || '用今日收盘数据回看昨日观点。'}</p><small>验证日 {validation.verification_date || '—'} · {formatDateTime(validation.generated_at)} 生成 · {validation.ai_status === 'ready' ? 'Agent 已解释' : '规则核验保留'}</small></div>
			<button type="button" onClick={onRefresh} disabled={refreshing}>{refreshing ? <RefreshCw className="spin" size={14} /> : <RefreshCw size={14} />}重新验证</button>
		</header>
		<div className="daily-validation-metrics">
			<div className="score"><span>验证分</span><strong>{scoreText}</strong><small>只对已覆盖观点计分</small></div>
			<div><span>覆盖率</span><strong>{formatPercent(validation.coverage)}</strong><small>无法验证不计入分母</small></div>
			<div><span>正确 / 部分</span><strong>{validation.correct_count} / {validation.partial_count}</strong><small>部分正确按 50% 计</small></div>
			<div><span>错误 / 未验证</span><strong>{validation.wrong_count} / {validation.unverified_count}</strong><small>数据不足会明确标记</small></div>
		</div>
		<div className="daily-validation-two-column">
			<section className="daily-validation-card"><header><TrendingUp size={16} /><div><strong>市场判断</strong><small>昨日预期 vs 今日情绪</small></div><em className={verdictClass(market.verdict)}>{verdictLabel(market.verdict)}</em></header><div className="validation-compare"><span>昨日：{market.expected_regime || '未明确'}</span><b>→</b><span>今日：{market.actual_phase || '未知'}</span></div><p>{market.summary}</p><EvidenceList items={market.evidence} /></section>
			<section className="daily-validation-card"><header><Target size={16} /><div><strong>三情景路径</strong><small>昨日剧本 vs 今日实际归类</small></div><em className={verdictClass(scenario.verdict)}>{verdictLabel(scenario.verdict)}</em></header><div className="validation-compare"><span>昨日：{scenario.expected_name || '未明确'}</span><b>→</b><span>今日：{scenario.actual_name || validation.actual_scenario || '未知'}</span></div><p>{scenario.summary}</p></section>
		</div>
		<section className="daily-validation-card validation-list-card"><header><GitCompareArrows size={16} /><div><strong>题材与方向验证</strong><small>按今日强度、涨跌幅和资金证据核对昨日优先级</small></div></header>{directions.length ? <div className="daily-validation-list">{directions.map((item) => <article key={item.name}><div><strong>{item.name}</strong>{item.rank ? <small>今日强度 #{item.rank}</small> : null}<em className={verdictClass(item.verdict)}>{verdictLabel(item.verdict)}</em></div><p>{item.actual_change !== undefined ? `今日方向涨跌 ${formatPercent(item.actual_change)}` : '今日方向缺少可比涨跌数据'}</p><EvidenceList items={item.evidence} /></article>)}</div> : <SummaryEmpty text="昨日总结没有提取出可验证的题材方向。" />}</section>
		<section className="daily-validation-card validation-list-card"><header><Target size={16} /><div><strong>个股验证</strong><small>收盘涨跌、开盘表现、日内高低点和触发条件</small></div></header>{stocks.length ? <div className="daily-validation-stock-list">{stocks.map((item) => <article key={`${item.symbol}-${item.name}`}><div><strong>{item.name}</strong>{item.symbol && <small>{item.symbol}</small>}<em className={verdictClass(item.verdict)}>{verdictLabel(item.verdict)}</em></div><p>{item.summary}</p>{(item.trigger_hit || item.invalidation_hit) && <div className="validation-hit-list">{item.trigger_hit && <span>触发：{item.trigger_hit}</span>}{item.invalidation_hit && <span>失效：{item.invalidation_hit}</span>}</div>}<EvidenceList items={item.evidence} /></article>)}</div> : <SummaryEmpty text="昨日总结没有明确股票代码，无法进行个股映射。" />}</section>
		<div className="daily-validation-two-column">
			<section className="daily-validation-card"><header><ListChecks size={16} /><div><strong>验证清单</strong><small>逐条核对昨日写下的可观察条件</small></div></header>{checklist.length ? <ol className="daily-validation-checklist">{checklist.map((item) => <li key={item.text}><div><span>{item.text}</span><em className={verdictClass(item.verdict)}>{verdictLabel(item.verdict)}</em></div><EvidenceList items={item.evidence} /></li>)}</ol> : <SummaryEmpty text="昨日总结没有留下结构化验证清单。" />}</section>
			<section className="daily-validation-card"><header><ShieldAlert size={16} /><div><strong>风险与经验</strong><small>把偏差沉淀为下一次复盘的规则</small></div></header><ValidationBullets title="今日兑现的风险" items={validation.realized_risks} /><ValidationBullets title="下次复盘经验" items={validation.lessons} /></section>
		</div>
		{dataQuality.length > 0 && <section className="daily-validation-quality"><ShieldAlert size={15} /><div><strong>数据质量说明</strong><span>{dataQuality.join('；')}</span></div></section>}
	</section>;
}

function EvidenceList({ items }: { items?: string[] }) {
	if (!items?.length) return null;
	return <ul className="validation-evidence">{items.slice(0, 4).map((item) => <li key={item}>{item}</li>)}</ul>;
}

function ValidationBullets({ title, items }: { title: string; items?: string[] }) {
	return <div className="validation-bullets"><strong>{title}</strong>{items?.length ? <ul>{items.map((item) => <li key={item}>{item}</li>)}</ul> : <span>暂无记录</span>}</div>;
}

type ExportAnonymizationReplacement = { from: string; to: string };

export function DailySummaryPartialNotice({ summary, regenerating, onContinueFailed }: { summary: Pick<ReviewDailySummary, 'partial' | 'generation_errors' | 'author_count' | 'article_count'>; regenerating?: boolean; onContinueFailed?: () => void }) {
	const errors = summary.generation_errors || [];
	if (!summary.partial && errors.length === 0) return null;
	return <section className="daily-summary-partial-banner" role="alert">
		<ShieldAlert size={16} />
		<div>
			<strong>部分完成 · 已保留 {summary.author_count} 位作者 / {summary.article_count} 篇有效文章的已校验内容</strong>
			{errors.length > 0 && <ul>{errors.map((err) => <li key={err}>{err}</li>)}</ul>}
		</div>
		{onContinueFailed && <button type="button" onClick={onContinueFailed} disabled={regenerating}>继续失败阶段</button>}
	</section>;
}

function DailyViewpointSummary({ config, summary, regenerating, onContinueFailed, onRegenerate, onShowAuthors }: { config: BackendConfig | null; summary: ReviewDailySummary; regenerating: boolean; onContinueFailed?: () => void; onRegenerate: () => void; onShowAuthors: () => void }) {
	const playbook = summary.tomorrow_playbook || { pre_open: [], opening: [], intraday: [], close: [] };
	const framework = summary.market_framework || { cycle: '', capital_pricing: '', direction_competition: '', trading_method: '' };
	const authorViews = summary.author_views || [];
	const exportRef = useRef<HTMLElement>(null);
	const [exporting, setExporting] = useState(false);
	const [exportOptionsOpen, setExportOptionsOpen] = useState(false);
	const [exportNotice, setExportNotice] = useState('');
	useEffect(() => {
		if (!exportOptionsOpen) return;
		const onKeyDown = (event: KeyboardEvent) => {
			if (event.key === 'Escape') setExportOptionsOpen(false);
		};
		document.addEventListener('keydown', onKeyDown);
		return () => document.removeEventListener('keydown', onKeyDown);
	}, [exportOptionsOpen]);
	const exportSummaryImage = async (anonymizeAuthors: boolean) => {
		if (!exportRef.current || exporting) return;
		setExporting(true);
		setExportOptionsOpen(false);
		setExportNotice('');
		try {
			await document.fonts?.ready;
			const { default: html2canvas } = await import('html2canvas');
			const authorMask = anonymizeAuthors ? buildRoundtableAuthorMask(summary) : null;
			let modelReplacements: ExportAnonymizationReplacement[] = [];
			let usedFallbackAnonymization = false;
			if (anonymizeAuthors && config) {
				try {
					const payload = await requestJSON<{ data: { replacements?: ExportAnonymizationReplacement[] } }>(config, '/api/v1/reviews/daily-summary/anonymize', {
						method: 'POST',
						headers: { 'Content-Type': 'application/json' },
						body: JSON.stringify({ summary }),
					});
					modelReplacements = payload.data?.replacements || [];
				} catch (cause) {
					console.warn('AI anonymization failed; using structured author masking fallback', cause);
					usedFallbackAnonymization = true;
				}
			}
			const scale = Math.max(1, Math.min(1.5, 28000 / Math.max(exportRef.current.scrollHeight, 1)));
			const canvas = await html2canvas(exportRef.current, {
				backgroundColor: '#f4f5fb',
				logging: false,
				scale,
				useCORS: true,
				windowWidth: 1600,
				onclone: (_document, element) => {
					applyTheme('light', _document);
					element.classList.add('is-exporting');
					if (modelReplacements.length > 0) replaceExportText(_document, element, modelReplacements);
					if (authorMask) {
						element.classList.add('is-anonymized');
						element.querySelectorAll<HTMLElement>('[data-review-author]').forEach((node) => {
							const originalName = node.dataset.reviewAuthor || '';
							const maskedName = authorMask.get(originalName);
							if (maskedName) node.textContent = maskedName;
						});
					}
					element.querySelectorAll('details').forEach((detail) => { detail.open = true; });
				},
			});
			const blob = await reviewCanvasToPNGBlob(canvas);
			const href = URL.createObjectURL(blob);
			const link = document.createElement('a');
			link.href = href;
			link.download = buildReviewSummaryFilename(summary, anonymizeAuthors);
			document.body.appendChild(link);
			link.click();
			link.remove();
			window.setTimeout(() => URL.revokeObjectURL(href), 1000);
			setExportNotice(usedFallbackAnonymization ? '模型脱敏暂不可用，已使用作者字段脱敏导出' : '复盘长图已生成并保存');
		} catch (exportError) {
			console.error('Failed to export daily review summary image', exportError);
			setExportNotice('长图生成失败，请稍后重试');
		} finally {
			setExporting(false);
			window.setTimeout(() => setExportNotice(''), 2600);
		}
	};
	return <>
	<section className="daily-viewpoint-summary" id="daily-viewpoint-summary" ref={exportRef}>
		<ReviewSummaryExportBrand summary={summary} />
		<header className="daily-summary-heading">
			<div><span><BrainCircuit size={15} />AI DAILY REVIEW</span><h2>{summary.trade_date} 市场复盘与次日剧本</h2><small>{summary.author_count} 位作者 / {summary.article_count} 篇有效文章 · {formatDateTime(summary.generated_at)} 生成</small>{summary.window_start && <small className="daily-summary-window">有效窗口 {formatSummaryWindow(summary.window_start, summary.window_end)} · {summary.freshness_rule}</small>}</div>
			<div className="daily-summary-heading-actions"><PortfolioTomorrowExpectation config={config} summaryDate={summary.trade_date} /><div className="daily-summary-export-control"><button type="button" className="daily-summary-export-button" onClick={() => setExportOptionsOpen(true)} disabled={exporting} aria-haspopup="dialog" aria-expanded={exportOptionsOpen}>{exporting ? <RefreshCw className="spin" size={14} /> : <Download size={14} />}{exporting ? '正在生成…' : '导出长图'}</button></div><button type="button" onClick={onShowAuthors}><Users size={14} />查看作者观点</button>{onContinueFailed && <button type="button" onClick={onContinueFailed} disabled={regenerating}>继续失败阶段</button>}<button type="button" onClick={onRegenerate} disabled={regenerating}>{regenerating ? <RefreshCw className="spin" size={14} /> : <RefreshCw size={14} />}{summary.partial ? '全部重新生成' : '重新生成'}</button></div>
		</header>
		<DailySummaryPartialNotice summary={summary} regenerating={regenerating} onContinueFailed={onContinueFailed} />
		<div className="daily-summary-anonymous-note">作者已脱敏：使用圆桌成员 A/B/C… 代替真实作者名</div>
		<section className="daily-summary-block daily-summary-lead"><span>{summary.market_regime || '样本不足'}</span><div><small>一句话市场结论 · 跨作者综合</small><p>{summary.executive_summary}</p></div></section>
		<USMarketSnapshot market={summary.us_market} summary={summary.us_market_summary} />
		<section className="daily-summary-block market-framework-block"><header><TrendingUp size={16} /><div><strong>市场四层框架</strong><small>综合所有有效观点，直接归纳周期、资金、方向与执行</small></div></header><div className="market-framework-grid"><FrameworkItem label="周期位置" content={framework.cycle} /><FrameworkItem label="资金定价" content={framework.capital_pricing} /><FrameworkItem label="方向竞争" content={framework.direction_competition} /><FrameworkItem label="交易方法" content={framework.trading_method} /></div></section>
		<div className="daily-summary-two-column">
			<SummaryTextCard icon={<TrendingUp size={16} />} title="今日盘面分析" subtitle="跨作者综合盘面结论" content={summary.market_analysis} />
			<SummaryTextCard icon={<Target size={16} />} title="明日预期" subtitle="跨作者综合次日推演 · 已结合美股隔夜影响" content={summary.tomorrow_outlook} degraded={isTomorrowOutlookDegraded(summary)} />
		</div>
		{authorViews.length > 0 && <section className="daily-summary-block author-preview-block"><header><Users size={16} /><div><strong>主要作者观点</strong><small>先看各自最终判断，避免用跨作者结论抹平差异</small></div><button type="button" onClick={onShowAuthors}>查看全部 {authorViews.length} 位</button></header><div className="author-preview-grid">{authorViews.slice(0, 6).map((view) => <article key={`${view.source}-${view.author}`}><div><span className={`author-avatar ${sourceClass(view.source)}`} data-review-author={view.author}>{view.author.slice(0, 1)}</span><div><strong data-review-author={view.author}>{view.author}</strong><small>{view.source} · {view.confidence || '未评级'}置信度</small></div></div><p>{view.core_view}</p><div>{(view.themes || []).slice(0, 3).map((theme) => <span key={theme}>{theme}</span>)}</div></article>)}</div></section>}
		<section className="daily-summary-block consensus-block">
			<header><Zap size={16} /><div><strong>跨作者高频共识</strong><small>默认只看共识标题，点击后展开结论和依据</small></div></header>
			<div className="daily-consensus-grid">{summary.consensus?.length ? summary.consensus.map((item) => <details className="daily-consensus-item" key={`${item.topic}-${item.conclusion}`}><summary><strong>{item.topic}</strong><ChevronDown size={16} /></summary><div className="daily-consensus-detail"><p>{item.conclusion}</p><div><em>{item.support_count} 位作者共同支持</em>{item.authors.length > 0 && <small className="review-author-names"><ReviewAuthorNames names={item.authors} /></small>}</div>{item.evidence?.length > 0 && <ul>{item.evidence.slice(0, 3).map((evidence) => <li key={evidence}>{evidence}</li>)}</ul>}</div></details>) : <SummaryEmpty text="今日文章尚未形成两位以上作者共同支持的明确共识。" />}</div>
		</section>
		<section className="daily-summary-block disagreement-table-block"><header><GitCompareArrows size={16} /><div><strong>共识之外的关键分歧</strong><small>按作者保留原立场，不把分歧平均成一句空泛结论</small></div></header><div className="daily-disagreement-table">{summary.disagreements?.length ? summary.disagreements.map((item) => <article key={item.topic}><h3>{item.topic}</h3>{item.positions?.length ? item.positions.map((position) => <div key={`${position.author}-${position.view}`}><strong data-review-author={position.author}>{position.author}</strong><em>{position.stance || '观点'}</em><p>{position.view}</p>{position.evidence && <small>{position.evidence}</small>}</div>) : item.views.map((view, index) => { const author = item.authors[index] || '作者观点'; return <div key={view}><strong data-review-author={author}>{author}</strong><p>{view}</p></div>; })}</article>) : <SummaryEmpty text="今日样本未发现清晰的跨作者分歧。" />}</div></section>
		<section className="daily-summary-block scenario-block"><header><Target size={16} /><div><strong>次日三情景推演</strong><small>预期不是一个点位，而是三条可以被盘面证伪的路径</small></div></header><div className="daily-scenario-grid">{summary.scenarios?.length ? summary.scenarios.map((scenario) => <article className={scenario.key} key={scenario.key}><span>{scenario.name}</span><p>{scenario.summary}</p><dl><div><dt>触发</dt><dd>{scenario.trigger || '未明确'}</dd></div><div><dt>确认</dt><dd>{scenario.confirmation || '未明确'}</dd></div><div><dt>失效</dt><dd>{scenario.invalidation || '未明确'}</dd></div></dl>{scenario.focus?.length > 0 && <footer>{scenario.focus.map((item) => <em key={item}>{item}</em>)}</footer>}</article>) : <SummaryEmpty text="当前样本未形成完整的基础、偏强、偏弱三情景。" />}</div></section>
		<section className="daily-summary-block direction-block"><header><GitCompareArrows size={16} /><div><strong>题材与方向优先级</strong><small>同时展示支持者、反对者、确认与失效条件</small></div></header><div className="daily-direction-list">{summary.directions?.length ? summary.directions.map((direction) => <article key={direction.name}><div><strong>{direction.name}</strong><em>{direction.stance || '等待验证'}</em></div><p>{direction.summary}</p>{direction.stocks?.length > 0 && <div className="direction-stock-tags">{direction.stocks.map((stock) => <span key={stock}>{stock}</span>)}</div>}<dl><div><dt>支持</dt><dd><ReviewAuthorNames names={direction.supporting_authors} emptyLabel="无" /></dd></div><div><dt>保留/反对</dt><dd><ReviewAuthorNames names={direction.opposing_authors} emptyLabel="无" /></dd></div><div><dt>确认</dt><dd>{direction.trigger || '未明确'}</dd></div><div><dt>失效</dt><dd>{direction.invalidation || '未明确'}</dd></div></dl>{direction.risks?.length > 0 && <small><b>风险：</b>{direction.risks.join('；')}</small>}</article>) : <SummaryEmpty text="作者观点尚不足以形成有来源的方向优先级。" />}</div></section>
		<div className="daily-summary-two-column stock-view-columns">
			<StockViewSection title="今日超预期个股" subtitle="文章明确提到主动走强、逆势承接或超出盘前预期" items={summary.today_surprises || []} tone="surprise" />
			<StockViewSection title="明日预期个股" subtitle="只保留有逻辑、触发条件和失效条件的观察对象" items={summary.tomorrow_focus || []} tone="focus" />
		</div>
		<section className="daily-summary-block playbook-block">
			<header><ListChecks size={16} /><div><strong>明日观察剧本</strong><small>把预测拆成盘前到收盘的可验证条件</small></div></header>
			<div className="daily-playbook-grid"><PlaybookStage label="竞价 / 盘前" items={playbook.pre_open} /><PlaybookStage label="开盘前30分钟" items={playbook.opening} /><PlaybookStage label="盘中确认" items={playbook.intraday} /><PlaybookStage label="收盘验证" items={playbook.close} /></div>
		</section>
		<section className="daily-summary-block"><header><ShieldAlert size={16} /><div><strong>催化与风险</strong><small>重点防范共识拥挤和盘后叙事偏差</small></div></header><div className="daily-risk-grid"><SummaryBulletList title="潜在催化" items={summary.catalysts || []} /><SummaryBulletList title="主要风险" items={summary.risks || []} /></div></section>
		<section className="daily-summary-block verification-block"><header><ListChecks size={16} /><div><strong>明日验证清单</strong><small>逐条核对，而不是把预期当成结论</small></div></header><ol>{(summary.verification_checklist || []).map((item) => <li key={item}>{item}</li>)}</ol></section>
		{summary.sources?.length > 0 && <section className="daily-summary-block daily-sources-block"><header><BookOpen size={16} /><div><strong>来源与证据样本</strong><small>链接回到原作者文章，便于复核 AI 归纳是否准确</small></div></header><div>{summary.sources.slice(0, 12).map((source, index) => source.url ? <a href={source.url} target="_blank" rel="noreferrer" key={`${source.post_id || source.url}-${index}`}><strong data-review-author={source.author}>{source.author}</strong><span>{source.title}</span><ExternalLink size={13} /></a> : <span key={`${source.author}-${source.title}-${index}`}><strong data-review-author={source.author}>{source.author}</strong>{source.title}</span>)}</div></section>}
		{summary.limitations?.length > 0 && <footer><strong>样本局限</strong><span>{summary.limitations.join('；')}</span></footer>}
		<ReviewSummaryExportFooter summary={summary} />
		{exportNotice && <div className={`review-summary-export-notice ${exportNotice.includes('失败') ? 'error' : ''}`} role="status">{exportNotice}</div>}
	</section>
	{exportOptionsOpen && <ExportAuthorDialog onClose={() => setExportOptionsOpen(false)} onChoose={(anonymize) => void exportSummaryImage(anonymize)} />}
	</>;
}

function USMarketSnapshot({ market, summary }: { market?: ReviewDailySummary['us_market']; summary?: string }) {
	if (!market && !summary) return null;
	const indexes = market?.indexes || [];
	const leaders = market?.leading_sectors || [];
	const laggards = market?.lagging_sectors || [];
	const visibleSummary = visibleUSMarketSummary(summary);
	const changeLabel = (value: number) => `${value >= 0 ? '+' : ''}${value.toFixed(2)}%`;
	const changeClass = (value: number) => value >= 0 ? 'positive' : 'negative';
	return <section className="daily-summary-block daily-us-market-block">
		<header><Globe2 size={16} /><div><strong>美股隔夜摘要</strong><small>复盘发起时抓取 · 板块采用 SPDR 行业 ETF 代理</small></div>{market?.as_of && <em>{market.as_of}</em>}</header>
		{visibleSummary && <p className="daily-us-market-summary">{visibleSummary}</p>}
		{indexes.length > 0 && <div className="daily-us-index-grid">{indexes.map((item) => <article key={item.id}><span>{item.name}</span><strong className={changeClass(item.change_percent)}>{changeLabel(item.change_percent)}</strong>{item.price > 0 && <small>{item.price.toFixed(2)}</small>}</article>)}</div>}
		{(leaders.length > 0 || laggards.length > 0) && <div className="daily-us-sector-grid"><USMarketSectorList title="领涨板块" items={leaders} tone="positive" changeLabel={changeLabel} /><USMarketSectorList title="领跌板块" items={laggards} tone="negative" changeLabel={changeLabel} /></div>}
	</section>;
}

export function visibleUSMarketSummary(value?: string) {
	const summary = (value || '').trim();
	const cutAt = ['数据质量：', '影响解读：']
		.map((marker) => summary.indexOf(marker))
		.filter((index) => index >= 0)
		.reduce((earliest, index) => Math.min(earliest, index), summary.length);
	return summary.slice(0, cutAt).replace(/[；;\s]+$/, '');
}

function USMarketSectorList({ title, items, tone, changeLabel }: { title: string; items: NonNullable<ReviewDailySummary['us_market']>['leading_sectors']; tone: 'positive' | 'negative'; changeLabel: (value: number) => string }) {
	return <div className={`daily-us-sector-list ${tone}`}><strong>{title}</strong>{items.map((item) => <div key={item.proxy_symbol}><span>{item.name}<small>{item.proxy_symbol}</small></span><b>{changeLabel(item.change_percent)}</b></div>)}</div>;
}

function ReviewSummaryExportBrand({ summary }: { summary: ReviewDailySummary }) {
	return <header className="review-summary-export-brand">
		<div><span><BrainCircuit size={24} /></span><div><strong>easy-stock</strong><small>AI A股复盘工作台</small><em>开源 · 免费使用</em></div></div>
		<div><span>大V复盘日记 · AI 总结</span><strong>{summary.trade_date} 市场综合复盘</strong><small>{summary.author_count} 位作者 · {summary.article_count} 篇有效文章</small></div>
	</header>;
}

function ReviewSummaryExportFooter({ summary }: { summary: ReviewDailySummary }) {
	return <footer className="review-summary-export-footer">
		<div><strong>easy-stock</strong><span>AI 时代的 A 股行情分析软件</span></div>
		<div className="review-summary-export-promo"><span><Github size={13} />个人非商业免费 · 欢迎 Star</span><b>微信公众号：easy只吃番茄</b><strong>github.com/jundizhou/easy-stock</strong></div>
		<div><span>{formatDateTime(summary.generated_at)} 生成</span><strong>仅供研究参考，不构成任何投资建议</strong></div>
	</footer>;
}

function ExportAuthorDialog({ onClose, onChoose }: { onClose: () => void; onChoose: (anonymizeAuthors: boolean) => void }) {
	return <div className="daily-summary-export-modal-overlay" role="presentation" onMouseDown={(event) => { if (event.target === event.currentTarget) onClose(); }}>
		<section className="daily-summary-export-modal" role="dialog" aria-modal="true" aria-labelledby="daily-summary-export-modal-title">
			<header><div><span><Download size={16} />EXPORT SUMMARY IMAGE</span><h2 id="daily-summary-export-modal-title">导出大V复盘 AI 总结</h2><p>选择图片中如何显示作者姓名。此选择只影响导出的长图，不会修改页面或本地数据。</p></div><button type="button" onClick={onClose} aria-label="关闭"><X size={18} /></button></header>
			<div className="daily-summary-export-options">
				<button type="button" onClick={() => onChoose(false)}><strong>保留作者名</strong><span>图片中显示真实作者姓名，便于回看来源。</span></button>
				<button type="button" onClick={() => onChoose(true)}><strong>脱敏为圆桌成员 A/B/C…</strong><span>同一作者在整张图片中使用同一个成员编号。</span></button>
			</div>
			<footer><span>原始作者信息不会被删除或覆盖</span><button type="button" className="secondary" onClick={onClose}>取消</button></footer>
		</section>
	</div>;
}

function ReviewAuthorNames({ names, emptyLabel = '' }: { names?: string[]; emptyLabel?: string }) {
	const visibleNames = (names || []).map((name) => name.trim()).filter(Boolean);
	if (!visibleNames.length) return emptyLabel ? <span>{emptyLabel}</span> : null;
	return <>{visibleNames.map((name, index) => <span key={`${name}-${index}`} data-review-author={name}>{name}{index < visibleNames.length - 1 ? ' · ' : ''}</span>)}</>;
}

function replaceExportText(document: Document, root: HTMLElement, replacements: ExportAnonymizationReplacement[]) {
	const sorted = replacements
		.filter((item) => item.from.trim() && item.to.trim())
		.sort((left, right) => right.from.length - left.from.length);
	if (!sorted.length) return;
	const walker = document.createTreeWalker(root, 4);
	const textNodes: Text[] = [];
	let current = walker.nextNode();
	while (current) {
		textNodes.push(current as Text);
		current = walker.nextNode();
	}
	textNodes.forEach((node) => {
		let text = node.nodeValue || '';
		sorted.forEach((item) => { text = text.split(item.from).join(item.to); });
		node.nodeValue = text;
	});
}

function buildRoundtableAuthorMask(summary: ReviewDailySummary) {
	const names: string[] = [];
	const seen = new Set<string>();
	const add = (name?: string) => {
		const normalized = name?.trim() || '';
		if (!normalized || normalized === '作者观点' || normalized === '无' || seen.has(normalized)) return;
		seen.add(normalized);
		names.push(normalized);
	};
	(summary.author_views || []).forEach((view) => add(view.author));
	(summary.authors || []).forEach(add);
	(summary.consensus || []).forEach((item) => (item.authors || []).forEach(add));
	(summary.disagreements || []).forEach((item) => {
		(item.authors || []).forEach(add);
		(item.positions || []).forEach((position) => add(position.author));
	});
	(summary.directions || []).forEach((direction) => {
		(direction.supporting_authors || []).forEach(add);
		(direction.opposing_authors || []).forEach(add);
	});
	[...(summary.today_surprises || []), ...(summary.tomorrow_focus || [])].forEach((stock) => (stock.authors || []).forEach(add));
	(summary.sources || []).forEach((source) => add(source.author));
	return new Map(names.map((name, index) => [name, `圆桌成员 ${roundtableMemberLabel(index)}`]));
}

function roundtableMemberLabel(index: number) {
	let value = Math.max(0, index);
	let label = '';
	while (value >= 0) {
		label = String.fromCharCode(65 + (value % 26)) + label;
		value = Math.floor(value / 26) - 1;
	}
	return label;
}

function FrameworkItem({ label, content }: { label: string; content: string }) {
	return <article><span>{label}</span><p>{content || '样本不足，尚不能形成明确判断。'}</p></article>;
}

function ReviewSummaryEmpty({ running, onGenerate, onOpenLibrary, authors = false }: { running: boolean; onGenerate: () => void; onOpenLibrary: () => void; authors?: boolean }) {
	return <section className="review-summary-empty"><div><BrainCircuit size={34} /><span>{running ? 'Agent 正在处理作者观点' : authors ? '还没有可展示的作者观点卡' : '还没有今天的结构化复盘'}</span><strong>{running ? '任务完成后会自动出现在这里' : '先从本地原文资料生成一份可验证的综合复盘'}</strong><p>结果将包含作者独立观点、跨作者共识与分歧、三种次日情景、题材优先级和盘中验证清单。</p><div>{!running && <button type="button" onClick={onGenerate}><Sparkles size={15} />生成今日复盘</button>}<button type="button" className="secondary" onClick={onOpenLibrary}><BookOpen size={15} />查看原文资料</button></div></div></section>;
}

function AuthorViewpointLibrary({ views, tradeDate }: { views: ReviewDailyAuthorView[]; tradeDate: string }) {
	return <section className="author-viewpoint-library"><header><div><span>AUTHOR VIEWPOINTS</span><h2>{tradeDate} 作者独立观点</h2><p>每位作者最多一票；多篇文章先在作者内部去重与修正，再参与跨作者统计。</p></div><em>{views.length} 位作者</em></header><div>{views.map((view) => <AuthorViewpointCard key={`${view.source}-${view.author}`} view={view} />)}</div></section>;
}

function AuthorViewpointCard({ view }: { view: ReviewDailyAuthorView }) {
	return <article className="author-viewpoint-card">
		<header><span className={`author-avatar ${sourceClass(view.source)}`}>{view.author.slice(0, 1)}</span><div><h3>{view.author}</h3><small>{view.source} · 采用 {view.article_count}/{view.available_article_count} 篇 · {view.time_range}</small></div><em className={`confidence-${view.confidence || 'unknown'}`}>{view.confidence || '未评级'}置信度</em></header>
		<section><div className="author-core-view"><span>最终核心观点</span><p>{view.core_view}</p></div><div className="author-market-view"><span>盘面解释</span><p>{view.market_interpretation || '未明确'}</p></div></section>
		{view.themes?.length > 0 && <div className="author-theme-tags">{view.themes.map((theme) => <span key={theme}>{theme}</span>)}</div>}
		{view.view_evolution?.length > 0 && <div className="author-evolution"><strong>观点演变</strong><ol>{view.view_evolution.map((item) => <li key={item}>{item}</li>)}</ol></div>}
		<div className="author-card-columns"><div><strong>明日预期</strong><p>{view.tomorrow_outlook || '未明确'}</p><SummaryBulletList title="催化" items={view.catalysts || []} /><SummaryBulletList title="风险" items={view.risks || []} /></div><StockViewSection title="明日关注" subtitle="该作者明确给出的观察对象" items={view.tomorrow_focus || []} tone="focus" /></div>
		{view.evidence?.length > 0 && <details><summary>查看观点证据（{view.evidence.length}）</summary><ul>{view.evidence.map((item) => <li key={item}>{item}</li>)}</ul></details>}
		{view.sources?.length > 0 && <footer>{view.sources.map((source, index) => source.url ? <a href={source.url} target="_blank" rel="noreferrer" key={`${source.post_id || source.url}-${index}`}><span>{source.title}</span><small>{source.published_at ? formatDateTime(source.published_at) : source.source}</small><ExternalLink size={13} /></a> : <span key={`${source.title}-${index}`}>{source.title}</span>)}</footer>}
	</article>;
}

function SummaryTextCard({ icon, title, subtitle, content, degraded = false }: { icon: ReactNode; title: string; subtitle: string; content: string; degraded?: boolean }) {
	return <section className="daily-summary-block summary-text-card"><header>{icon}<div><strong>{title}</strong><small>{subtitle}</small></div>{degraded && <em className="daily-summary-degraded-badge" title="明日计划 AI 归纳失败，当前展示本地保底结果">降级</em>}</header><p>{content || '文章未形成明确结论。'}</p></section>;
}

export function isTomorrowOutlookDegraded(summary: Pick<ReviewDailySummary, 'tomorrow_outlook_degraded' | 'generation_errors'>) {
	return summary.tomorrow_outlook_degraded === true || Boolean(summary.generation_errors?.some((item) => item.trim().startsWith('明日计划归纳：')));
}

function SummaryWindowDialog({ value, error, onChange, onClose, onConfirm, submitting }: { value: SummaryWindowDraft; error?: string; onChange: (value: SummaryWindowDraft) => void; onClose: () => void; onConfirm: () => void; submitting: boolean }) {
	useEffect(() => {
		const onKeyDown = (event: KeyboardEvent) => { if (event.key === 'Escape' && !submitting) onClose(); };
		window.addEventListener('keydown', onKeyDown);
		return () => window.removeEventListener('keydown', onKeyDown);
	}, [onClose, submitting]);
	return <div className="summary-window-overlay" role="presentation" onMouseDown={(event) => { if (event.target === event.currentTarget) onClose(); }}>
		<section className="summary-window-dialog" role="dialog" aria-modal="true" aria-label="选择 AI 复盘时间窗口">
			<header><div><span><CalendarDays size={16} />SUMMARY WINDOW</span><h2>选择复盘文章时间</h2><p>默认按最近交易日收盘后至下一交易日开盘前统计，也可以自定义。</p></div><button type="button" onClick={onClose} aria-label="关闭"><X size={18} /></button></header>
			<div className="summary-window-fields"><label><span>开始时间</span><input type="datetime-local" value={value.start} onChange={(event) => onChange({ ...value, start: event.target.value })} /></label><ChevronRight size={18} /><label><span>结束时间</span><input type="datetime-local" value={value.end} onChange={(event) => onChange({ ...value, end: event.target.value })} /></label></div>
			{error && <div className="summary-window-error" role="alert"><ShieldAlert size={14} /><span>{error}</span></div>}
			<div className="summary-window-hint">仅使用该时间窗口内已确认发布时间的文章；默认范围已按周末和 A 股节假日自动延长。</div>
			<footer><button type="button" className="secondary" onClick={onClose}>取消</button><button type="button" onClick={onConfirm} disabled={submitting}><Sparkles size={14} />确认并开始总结</button></footer>
		</section>
	</div>;
}

function StockViewSection({ title, subtitle, items, tone }: { title: string; subtitle: string; items: ReviewDailyStockView[]; tone: string }) {
	return <section className={`daily-summary-block stock-view-section ${tone}`}><header><Target size={16} /><div><strong>{title}</strong><small>{subtitle}</small></div></header><div className="daily-stock-view-list">{items.length ? items.map((item) => <article key={`${item.name}-${item.logic}`}><div><strong>{item.name}</strong>{item.symbol && <span>{item.symbol}</span>}<em>{item.support_count > 1 ? `${item.support_count}位共识` : '单一来源'}</em></div><p>{item.logic}</p>{item.trigger && <small><b>确认：</b>{item.trigger}</small>}{item.invalidation && <small><b>失效：</b>{item.invalidation}</small>}{item.risk && <small><b>风险：</b>{item.risk}</small>}<footer className="review-author-names"><ReviewAuthorNames names={item.authors} /></footer></article>) : <SummaryEmpty text="文章没有提供足够证据。" />}</div></section>;
}

function PlaybookStage({ label, items }: { label: string; items: string[] }) {
	return <article><strong>{label}</strong>{items?.length ? <ul>{items.map((item) => <li key={item}>{item}</li>)}</ul> : <span>暂无明确信号</span>}</article>;
}

function SummaryBulletList({ title, items }: { title: string; items: string[] }) {
	return <div><strong>{title}</strong>{items.length ? <ul>{items.map((item) => <li key={item}>{item}</li>)}</ul> : <span>文章未明确提及</span>}</div>;
}

function SummaryEmpty({ text }: { text: string }) {
	return <div className="daily-summary-empty">{text}</div>;
}

function verdictLabel(value: string) {
	if (value === 'correct') return '正确';
	if (value === 'partial') return '部分正确';
	if (value === 'wrong') return '错误';
	return '无法验证';
}

function formatPercent(value: number) {
	return Number.isFinite(value) ? `${value.toFixed(1)}%` : '—';
}

function sourceLabel(source: string) {
	if (source === 'official') return '每日复盘';
	return sourceTabs.find((tab) => tab.id === source)?.name || source;
}

function sourceClass(source: string) {
	if (source.includes('微信')) return 'wechat';
	if (source.includes('雪球')) return 'xueqiu';
	if (source.includes('淘股吧')) return 'taoguba';
	if (source.includes('知识星球')) return 'zsxq';
	if (source.includes('每日复盘')) return 'official';
	return source.toLowerCase();
}

function sourceStatusLabel(status: string) {
	if (status === 'ready' || status === 'configured') return '可用';
	if (status === 'limited') return '受限';
	if (status === 'experimental') return '实验';
	return status;
}

function formatDay(value: string) {
	return new Date(value).toLocaleDateString('zh-CN', { month: '2-digit', day: '2-digit', weekday: 'short' });
}

function formatClock(value: string) {
	return new Date(value).toLocaleTimeString('zh-CN', { hour: '2-digit', minute: '2-digit' });
}

function formatDateTime(value: string) {
	return new Date(value).toLocaleString('zh-CN', { month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' });
}

function formatSummaryWindow(start: string, end: string) {
	return `${formatDateTime(start)} 至 ${formatDateTime(end)}`;
}

function reviewCanvasToPNGBlob(canvas: HTMLCanvasElement) {
	return new Promise<Blob>((resolve, reject) => {
		canvas.toBlob((blob) => blob ? resolve(blob) : reject(new Error('浏览器未能生成 PNG 图片')), 'image/png');
	});
}

function buildReviewSummaryFilename(summary: ReviewDailySummary, anonymized = false) {
	const tradeDate = sanitizeReviewFilename(summary.trade_date || '市场复盘');
	return `easy-stock-${tradeDate}-AI复盘总结${anonymized ? '-脱敏' : ''}.png`;
}

function sanitizeReviewFilename(value: string) {
	return value.replace(/[\\/:*?"<>|]/g, '-').replace(/\s+/g, '').slice(0, 48);
}

function readableAPIError(message: string) {
	try {
		const parsed = JSON.parse(message) as { error?: string; data?: { error?: string } };
		return parsed.error || parsed.data?.error || message;
	} catch {
		return message;
	}
}

function isWechatListUnavailableMessage(message: string) {
	const normalized = message.toLowerCase();
	return normalized.includes('微信公众号不提供自动订阅') || normalized.includes('微信已停用公众号历史文章列表接口') || normalized.includes('ret=200013') || normalized.includes('freq control');
}

function toDateTimeLocal(value: Date) {
	const parts = shanghaiDateTimeParts(value);
	const pad = (item: number) => String(item).padStart(2, '0');
	return `${parts.year}-${pad(parts.month)}-${pad(parts.day)}T${pad(parts.hour)}:${pad(parts.minute)}`;
}

function toRFC3339(value: string) {
	return `${value}:00+08:00`;
}

function summaryWindowQuery(start: string | undefined, end: string | undefined, path: string) {
	if (!start || !end) return path;
	const query = new URLSearchParams({ window_start: start, window_end: end });
	return `${path}?${query.toString()}`;
}

function shanghaiDateTimeParts(value: Date) {
	const parts = new Intl.DateTimeFormat('en-US', { timeZone: 'Asia/Shanghai', year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hourCycle: 'h23' }).formatToParts(value);
	const part = (type: Intl.DateTimeFormatPartTypes) => Number(parts.find((item) => item.type === type)?.value || 0);
	return { year: part('year'), month: part('month'), day: part('day'), hour: part('hour'), minute: part('minute') };
}

function formatCalendarDateTime(value: Date, hour: number, minute: number) {
	const pad = (item: number) => String(item).padStart(2, '0');
	return `${value.getUTCFullYear()}-${pad(value.getUTCMonth() + 1)}-${pad(value.getUTCDate())}T${pad(hour)}:${pad(minute)}`;
}

function previousWeekday(value: Date) {
	const day = new Date(value);
	do day.setUTCDate(day.getUTCDate() - 1); while (day.getUTCDay() === 0 || day.getUTCDay() === 6);
	return day;
}

function nextWeekday(value: Date) {
	const day = new Date(value);
	do day.setUTCDate(day.getUTCDate() + 1); while (day.getUTCDay() === 0 || day.getUTCDay() === 6);
	return day;
}
