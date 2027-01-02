import {
	Bot,
	CheckCircle2,
	CircleAlert,
	Clock3,
	Database,
	Eye,
	EyeOff,
	FolderOpen,
	Globe2,
	KeyRound,
	LoaderCircle,
	LogIn,
	PlugZap,
	Plus,
	QrCode,
	RefreshCw,
	Save,
	Trash2,
	X,
} from 'lucide-react';
import { FormEvent, useEffect, useMemo, useRef, useState } from 'react';
import { QRCodeSVG } from 'qrcode.react';
import { AppSettings, BackendConfig, BackendRequestError, BrowserAuthStatus, LLMConnectionTestResult, LLMModelOption, LLMModelsResult, LLMProfile, ReviewAutomationProfile, ReviewBrowserSource, ReviewSource as ReviewSourceInfo, ReviewZsxqAuthSession, RuntimeLogStatus, SecretSettingStatus, requestJSON } from '../lib/backend';
import { llmBaseURLForAPIMode, llmProviderDefinition, llmProviders } from '../lib/llm-providers';
import { hasConfiguredLLM } from '../lib/llm-setup';
import { LLMSetupTour } from './LLMSetupTour';
import { AppUpdatePanel } from './AppUpdatePanel';
import { AgentSettingsPanel } from './AgentSettingsPanel';
import { useAgentSettings } from '../lib/agent-settings';
import { SettingsSection } from './SettingsSection';
import { NotificationSettingsPanel } from './NotificationSettingsPanel';
import { notificationsDraft, notificationsUpdate, notificationSettingsChangedEvent, type NotificationsDraft } from '../lib/notifications';
import type { AgentSettings, NotificationSettings } from '../lib/backend';

type Props = {
	config: BackendConfig | null;
	open: boolean;
	initialSection?: 'llm' | 'updates' | 'notifications';
	onClose: () => void;
	onSaved?: () => void;
};

type SecretKey = 'llm_api_key' | 'tushare_token' | 'ths_cookie' | 'xueqiu_cookie' | 'eastmoney_cookie';
const reviewPlatforms = {
	xueqiu: { label: '雪球', url: 'https://xueqiu.com' },
	taoguba: { label: '淘股吧', url: 'https://www.tgb.cn' },
	zsxq: { label: '知识星球', url: 'https://wx.zsxq.com' },
	x: { label: 'X', url: 'https://x.com' },
};
type ReviewSource = keyof typeof reviewPlatforms;
const reviewPlatformIDs = Object.keys(reviewPlatforms) as ReviewSource[];
type ReviewProfileDraft = Omit<ReviewAutomationProfile, 'credential'> & { credential: SecretSettingStatus; credential_value: string; clear_credential: boolean };
type ModelListState = 'idle' | 'loading' | 'success' | 'error';

const manualModelOption = '__manual_model_input__';
const defaultResponseTimeoutSeconds = 300;

const emptySecrets = (): Record<SecretKey, string> => ({
	llm_api_key: '',
	tushare_token: '',
	ths_cookie: '',
	xueqiu_cookie: '',
	eastmoney_cookie: '',
});

export function SettingsDrawer({ config, open, initialSection, onClose, onSaved }: Props) {
	const agent = useAgentSettings(config, open);
	const [settings, setSettings] = useState<AppSettings | null>(null);
	const [notifications, setNotifications] = useState<NotificationsDraft | null>(null);
	const [notificationRevision, setNotificationRevision] = useState(0);
	const [notificationTesting, setNotificationTesting] = useState(false);
	const [agentRuntime, setAgentRuntime] = useState('hermes');
	const [llmProfiles, setLLMProfiles] = useState<LLMProfile[]>([]);
	const [activeLLMProfileID, setActiveLLMProfileID] = useState('');
	const [profileName, setProfileName] = useState('');
	const [profileKeyValues, setProfileKeyValues] = useState<Record<string, string>>({});
	const [clearProfileKeys, setClearProfileKeys] = useState<Set<string>>(new Set());
	const [provider, setProvider] = useState('openai');
	const [baseURL, setBaseURL] = useState(llmProviderDefinition('openai').baseURL);
	const [model, setModel] = useState('');
	const [apiMode, setAPIMode] = useState<string>(llmProviderDefinition('openai').apiMode);
	const [responseTimeoutSeconds, setResponseTimeoutSeconds] = useState(defaultResponseTimeoutSeconds);
	const [reviewSource, setReviewSource] = useState<ReviewSource>('xueqiu');
	const [reviewProfiles, setReviewProfiles] = useState<ReviewProfileDraft[]>([]);
	const [secrets, setSecrets] = useState<Record<SecretKey, string>>(emptySecrets);
	const [clearSecrets, setClearSecrets] = useState<Set<SecretKey>>(new Set());
	const [state, setState] = useState<'idle' | 'loading' | 'saving' | 'saved' | 'error'>('idle');
	const [reloadNonce, setReloadNonce] = useState(0);
	const [message, setMessage] = useState('');
	const [testState, setTestState] = useState<'idle' | 'testing' | 'success' | 'error'>('idle');
	const [testResult, setTestResult] = useState<LLMConnectionTestResult | null>(null);
	const [modelOptions, setModelOptions] = useState<LLMModelOption[]>([]);
	const [modelListState, setModelListState] = useState<ModelListState>('idle');
	const [modelListMessage, setModelListMessage] = useState('');
	const [manualModel, setManualModel] = useState(true);
	const [browserAuthStatuses, setBrowserAuthStatuses] = useState<Record<string, BrowserAuthStatus>>({});
	const [openingBrowserProfile, setOpeningBrowserProfile] = useState('');
	const [zsxqSource, setZsxqSource] = useState<ReviewSourceInfo | null>(null);
	const [runtimeLogStatus, setRuntimeLogStatus] = useState<RuntimeLogStatus | null>(null);
	const [openingRuntimeLogs, setOpeningRuntimeLogs] = useState(false);
	const modelFetchSequence = useRef(0);
	const updateSectionRef = useRef<HTMLDivElement>(null);
	const notificationSectionRef = useRef<HTMLDivElement>(null);
	const llmSectionRef = useRef<HTMLDivElement>(null);
	const formRef = useRef<HTMLFormElement>(null);
	const [llmSetupTourDismissed, setLLMSetupTourDismissed] = useState(false);
	const [llmSetupTourRequested, setLLMSetupTourRequested] = useState(false);
	const needsLLMSetup = Boolean(settings && notifications && !hasConfiguredLLM(settings));
	const llmSetupTourOpen = needsLLMSetup && state !== 'loading' && !llmSetupTourDismissed && (initialSection === 'llm' || llmSetupTourRequested);
	const initialSectionFocused = useRef<Props['initialSection']>(undefined);

	useEffect(() => {
		if (open) return;
		setLLMSetupTourDismissed(false);
		setLLMSetupTourRequested(false);
	}, [open]);

	useEffect(() => {
		if (!open || !initialSection || state === 'loading') {
			initialSectionFocused.current = undefined;
			return;
		}
		if (initialSectionFocused.current === initialSection) return;
		const target = initialSection === 'llm' ? llmSectionRef : initialSection === 'notifications' ? notificationSectionRef : updateSectionRef;
		const section = target.current?.querySelector('details');
		if (!section) return;
		section.open = true;
		if (!llmSetupTourOpen) {
			section.scrollIntoView({ block: 'start' });
			section.querySelector('summary')?.focus({ preventScroll: true });
		}
		initialSectionFocused.current = initialSection;
	}, [open, initialSection, state, llmSetupTourOpen]);

	const saving = state === 'saving' || testState === 'testing' || agent.busy || notificationTesting;
	const closeSettings = () => { if (!saving) onClose(); };

	useEffect(() => {
		if (!open || saving) return;
		const onKeyDown = (event: KeyboardEvent) => {
			if (event.key === 'Escape') onClose();
		};
		window.addEventListener('keydown', onKeyDown);
		return () => window.removeEventListener('keydown', onKeyDown);
	}, [onClose, open, saving]);

	useEffect(() => {
		if (!open || !config) return;
		let cancelled = false;
		modelFetchSequence.current += 1;
		setState('loading');
		setNotifications(null);
		setMessage('');
		setTestState('idle');
		setTestResult(null);
		setModelOptions([]);
		setModelListState('idle');
		setModelListMessage('');
		setManualModel(true);
		requestJSON<{ data: AppSettings }>(config, '/api/v1/settings')
			.then((payload) => {
				if (cancelled) return;
				setSettings(payload.data);
				loadNotifications(payload.data.notifications);
		setAgentRuntime(payload.data.agent_runtime || 'hermes');
				const modelProfiles = normalizeLLMProfiles(payload.data);
				setLLMProfiles(modelProfiles);
				const selected = modelProfiles.find((profile) => profile.id === payload.data.active_llm_profile_id) || modelProfiles[0];
				setActiveLLMProfileID(selected.id);
				loadProfileFields(selected);
				setResponseTimeoutSeconds(payload.data.llm.response_timeout_seconds || defaultResponseTimeoutSeconds);
				setProfileKeyValues({});
				setClearProfileKeys(new Set());
				const profiles = toProfileDrafts(payload.data.review_automation?.profiles || []);
				setReviewProfiles(profiles);
				void refreshBrowserAuthStatuses(profiles);
				setSecrets(emptySecrets());
				setClearSecrets(new Set());
				setState('idle');
			})
			.catch((error) => {
				if (cancelled) return;
				setState('error');
				setMessage(error instanceof Error ? error.message : '读取设置失败');
			});
		return () => {
			cancelled = true;
			modelFetchSequence.current += 1;
		};
	}, [config, open, reloadNonce]);

	useEffect(() => {
		if (!open || !window.aStock?.getRuntimeLogStatus) {
			setRuntimeLogStatus(null);
			return;
		}
		void window.aStock.getRuntimeLogStatus().then(setRuntimeLogStatus).catch(() => setRuntimeLogStatus(null));
	}, [open]);

	const selectedModelCapability = modelOptions.find((option) => option.id === model)?.reasoning;
	const selectedLLMProfile = useMemo(() => llmProfiles.find((profile) => profile.id === activeLLMProfileID), [activeLLMProfileID, llmProfiles]);

	const patchSelectedLLMProfile = (patch: Partial<LLMProfile>) => setLLMProfiles((current) => current.map((profile) => profile.id === activeLLMProfileID ? { ...profile, ...patch } : profile));

	const loadProfileFields = (profile: LLMProfile) => {
		const profileProvider = profile.provider || 'openai';
		const profileMode = profile.api_mode === 'responses' ? 'codex_responses' : profile.api_mode || (profileProvider === 'anthropic' ? 'anthropic_messages' : 'chat_completions');
		setProfileName(profile.name);
		setProvider(profileProvider);
		setBaseURL(profile.base_url || llmBaseURLForAPIMode(profileProvider, '', profileMode));
		setModel(profile.model || '');
		setAPIMode(profileMode);
	};

	const selectLLMProfile = (id: string) => {
		const profile = llmProfiles.find((item) => item.id === id);
		if (!profile) return;
		setActiveLLMProfileID(id);
		loadProfileFields(profile);
		resetModelList();
		setTestState('idle');
		setTestResult(null);
	};

	const addLLMProfile = () => {
		const id = `llm-${Date.now()}-${Math.random().toString(16).slice(2)}`;
		const definition = llmProviderDefinition('openai');
		const profile: LLMProfile = { id, name: '新模型配置', provider: 'openai', base_url: definition.baseURL, model: definition.defaultModel, api_mode: definition.apiMode, api_key: { configured: false } };
		setLLMProfiles((current) => [...current, profile]);
		setActiveLLMProfileID(id);
		loadProfileFields(profile);
		resetModelList();
	};

	const removeLLMProfile = () => {
		if (llmProfiles.length <= 1) return;
		const remaining = llmProfiles.filter((profile) => profile.id !== activeLLMProfileID);
		const next = remaining[0];
		setLLMProfiles(remaining);
		setActiveLLMProfileID(next.id);
		loadProfileFields(next);
		setProfileKeyValues((current) => { const copy = { ...current }; delete copy[activeLLMProfileID]; return copy; });
		setClearProfileKeys((current) => { const copy = new Set(current); copy.delete(activeLLMProfileID); return copy; });
		resetModelList();
	};

	const selectableModels = useMemo(() => {
		const currentModel = model.trim();
		if (!currentModel || modelOptions.some((option) => option.id === currentModel)) return modelOptions;
		return [{ id: currentModel, display_name: '当前配置' }, ...modelOptions];
	}, [model, modelOptions]);

	const resetModelList = () => {
		modelFetchSequence.current += 1;
		setModelOptions([]);
		setModelListState('idle');
		setModelListMessage('');
		setManualModel(true);
	};

	const updateProvider = (nextProvider: string) => {
		const nextDefinition = llmProviderDefinition(nextProvider);
		setProvider(nextProvider);
		setBaseURL(nextDefinition.baseURL);
		setModel(nextDefinition.defaultModel);
		setAPIMode(nextDefinition.apiMode);
		patchSelectedLLMProfile({ provider: nextProvider, base_url: nextDefinition.baseURL, model: nextDefinition.defaultModel, api_mode: nextDefinition.apiMode });
		resetModelList();
		setTestState('idle');
		setTestResult(null);
		setModelListMessage(nextDefinition.baseURL
			? '请确认 Base URL，输入模型 API Key，然后点击“获取模型”。'
			: '请输入兼容接口的 Base URL 和 API Key，再获取模型列表。');
	};

	const updateAPIMode = (nextMode: string) => {
		const nextBaseURL = llmBaseURLForAPIMode(provider, baseURL, nextMode);
		setAPIMode(nextMode);
		setBaseURL(nextBaseURL);
		patchSelectedLLMProfile({ api_mode: nextMode, base_url: nextBaseURL });
		resetModelList();
		setTestState('idle');
		setTestResult(null);
	};

	const updateSecret = (key: SecretKey, value: string) => {
		if (key === 'llm_api_key') {
			setProfileKeyValues((current) => ({ ...current, [activeLLMProfileID]: value }));
			setClearProfileKeys((current) => { const next = new Set(current); if (value) next.delete(activeLLMProfileID); return next; });
			resetModelList(); setTestState('idle'); setTestResult(null); return;
		}
		setSecrets((current) => ({ ...current, [key]: value }));
		if (value) {
			setClearSecrets((current) => {
				const next = new Set(current);
				next.delete(key);
				return next;
			});
		}
	};

	const toggleClear = (key: SecretKey) => {
		if (key === 'llm_api_key') {
			setClearProfileKeys((current) => { const next = new Set(current); if (next.has(activeLLMProfileID)) next.delete(activeLLMProfileID); else next.add(activeLLMProfileID); return next; });
			setProfileKeyValues((current) => ({ ...current, [activeLLMProfileID]: '' }));
			resetModelList(); return;
		}
		setClearSecrets((current) => {
			const next = new Set(current);
			if (next.has(key)) next.delete(key);
			else next.add(key);
			return next;
		});
		setSecrets((current) => ({ ...current, [key]: '' }));
	};

	const updateModel = (nextModel: string) => {
		setModel(nextModel);
		patchSelectedLLMProfile({ model: nextModel });
		setTestState('idle');
		setTestResult(null);
	};

	const updateBaseURL = (nextBaseURL: string) => {
		setBaseURL(nextBaseURL);
		patchSelectedLLMProfile({ base_url: nextBaseURL });
		resetModelList();
		setTestState('idle');
		setTestResult(null);
	};

	const fetchModels = async () => {
		if (!config) return;
		const fetchID = ++modelFetchSequence.current;
		const requestProvider = provider;
		const requestBaseURL = baseURL.trim();
		const requestAPIKey = (profileKeyValues[activeLLMProfileID] || '').trim();
		setModelListState('loading');
		setModelListMessage('正在读取模型服务的模型列表…');
		try {
			const request: { provider: string; base_url: string; api_mode: string; api_key?: string } = { provider: requestProvider, base_url: requestBaseURL, api_mode: apiMode };
			if (requestAPIKey || clearProfileKeys.has(activeLLMProfileID)) request.api_key = requestAPIKey;
			(request as { profile_id?: string }).profile_id = activeLLMProfileID;
			const payload = await requestJSON<{ data: LLMModelsResult }>(config, '/api/v1/settings/llm/models', {
				method: 'POST',
				headers: { 'Content-Type': 'application/json' },
				body: JSON.stringify(request),
			});
			if (fetchID !== modelFetchSequence.current) return;
			setModelOptions(payload.data.models);
			setModelListState('success');
			setModelListMessage(`已从 ${payload.data.source_url} 获取 ${payload.data.models.length} 个模型`);
			setManualModel(false);
		} catch (error) {
			if (fetchID !== modelFetchSequence.current) return;
			setModelOptions([]);
			setModelListState('error');
			setModelListMessage(error instanceof Error ? error.message : '获取模型列表失败');
			setManualModel(true);
		}
	};

	const updateReviewProfile = (id: string, patch: Partial<ReviewProfileDraft>) => setReviewProfiles((current) => current.map((profile) => profile.id === id ? { ...profile, ...patch } : profile));
	const addReviewProfile = (source: ReviewSource) => setReviewProfiles((current) => [...current, newProfileDraft(source)]);
	const removeReviewProfile = (id: string) => setReviewProfiles((current) => current.filter((profile) => profile.id !== id));

	const refreshBrowserAuthStatuses = async (profiles: ReviewProfileDraft[]) => {
		const browserProfiles = profiles.filter((profile) => profile.source !== 'zsxq');
		if (!window.aStock?.getBrowserAuthStatus) {
			setBrowserAuthStatuses(Object.fromEntries(browserProfiles.map((profile) => [profile.id, { configured: false, message: '请在桌面应用中配置浏览器登录态' }])));
			return;
		}
		const statuses = await Promise.all(browserProfiles.map(async (profile) => {
			try {
				return [profile.id, await window.aStock!.getBrowserAuthStatus!(profile.id, profile.source as ReviewBrowserSource)] as const;
			} catch (error) {
				return [profile.id, { configured: false, message: error instanceof Error ? error.message : '读取浏览器登录态失败' }] as const;
			}
		}));
		setBrowserAuthStatuses(Object.fromEntries(statuses));
	};

	const refreshZsxqSource = async () => {
		if (!config) return;
		try {
			const payload = await requestJSON<{ data: ReviewSourceInfo[] }>(config, '/api/v1/reviews/sources');
			setZsxqSource(payload.data.find((item) => item.id === 'zsxq') || null);
		} catch {
			// 来源状态读取失败不影响设置页其他功能，卡片退回“未授权”引导。
			setZsxqSource(null);
		}
	};

	useEffect(() => {
		if (!open || reviewSource !== 'zsxq') return;
		void refreshZsxqSource();
		// config 是对象，取 backendUrl 作为稳定依赖，避免每次渲染都重复请求。
	}, [open, reviewSource, config?.backendUrl]);

	const openReviewSourceLogin = async (profile: ReviewProfileDraft) => {
		const source = profile.source as ReviewBrowserSource;
		const label = reviewSourceLabel(source);
		const opener = window.aStock?.openReviewSourceLogin
			? (id: string, homepageURL: string) => window.aStock!.openReviewSourceLogin!(source, id, homepageURL)
			: source === 'xueqiu' && window.aStock?.openXueqiuLogin
				? (id: string, homepageURL: string) => window.aStock!.openXueqiuLogin!(id, homepageURL)
				: null;
		if (!opener) {
			setBrowserAuthStatuses((current) => ({ ...current, [profile.id]: { configured: false, message: '内置登录窗口仅在桌面应用中可用' } }));
			return;
		}
		setOpeningBrowserProfile(profile.id);
		setBrowserAuthStatuses((current) => ({ ...current, [profile.id]: { ...current[profile.id], configured: current[profile.id]?.configured || false, message: `登录窗口已打开；完成${label}登录或安全验证后，点击“我已完成登录”` } }));
		try {
			const status = await opener(profile.id, profile.base_url || reviewPlatforms[source].url);
			setBrowserAuthStatuses((current) => ({ ...current, [profile.id]: status }));
		} catch (error) {
			setBrowserAuthStatuses((current) => ({ ...current, [profile.id]: { configured: false, message: error instanceof Error ? error.message : `打开${label}登录窗口失败` } }));
		} finally {
			setOpeningBrowserProfile('');
		}
	};

	const readSavedModelKey = async (signal: AbortSignal) => {
		if (!config) throw new Error('后端尚未连接');
		const payload = await requestJSON<{ data: { api_key: string } }>(config, '/api/v1/settings/llm/api-key/reveal', {
			method: 'POST',
			headers: { 'Content-Type': 'application/json' },
			body: JSON.stringify({ profile_id: activeLLMProfileID }),
			cache: 'no-store',
			signal,
		});
		return payload.data.api_key;
	};

	const loadNotifications = (values: NotificationSettings | undefined) => {
		setNotifications(values ? notificationsDraft(values) : null);
		setNotificationRevision((value) => value + 1);
	};
	const changeNotifications = (draft: NotificationsDraft) => {
		setNotifications(draft);
		setState('idle');
		setMessage('通知配置已修改，尚未保存。');
	};

	const saveNotifications = async () => {
		if (!config || !notifications || saving) return;
		setState('saving');
		setMessage('');
		try {
			const { data } = await requestJSON<{ data: NotificationSettings }>(config, '/api/v1/settings/notifications', {
				method: 'PUT', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(notificationsUpdate(notifications)),
			});
			loadNotifications(data);
			setState('saved');
			setMessage('通知配置已保存，其他设置修改仍需点击“保存设置”。');
			window.dispatchEvent(new Event(notificationSettingsChangedEvent));
		} catch (error) {
			setState('error');
			setMessage(error instanceof Error ? error.message : '保存通知配置失败');
		}
	};

	const persistSettings = async (options?: { includeAgent?: boolean }) => {
		if (!config) throw new Error('后端尚未连接');
		if (!notifications) throw new Error('通知配置尚未读取成功，请重新打开设置后重试');
		const includeAgent = options?.includeAgent ?? (agent.ready && agent.dirty);
		const credentials: Record<string, string> = {};
		for (const key of ['tushare_token', 'ths_cookie', 'xueqiu_cookie', 'eastmoney_cookie'] as SecretKey[]) {
			if (secrets[key].trim()) credentials[key] = secrets[key].trim();
		}
		const modelProfiles = llmProfiles.map((profile) => {
			const current = profile.id === activeLLMProfileID ? { ...profile, name: profileName.trim(), provider, base_url: baseURL.trim(), model: model.trim(), api_mode: apiMode } : profile;
			return { id: current.id, name: current.name.trim(), provider: current.provider, base_url: current.base_url.trim(), model: current.model.trim(), api_mode: current.api_mode, api_key: (profileKeyValues[current.id] || '').trim() || undefined, clear_api_key: clearProfileKeys.has(current.id) };
		});
		const payload = await requestJSON<{ data: AppSettings; agent_settings?: AgentSettings }>(config, '/api/v1/settings', {
			method: 'PUT',
			headers: { 'Content-Type': 'application/json' },
			body: JSON.stringify({ agent_settings: includeAgent ? agent.update : undefined, notifications: notificationsUpdate(notifications), agent_runtime: agentRuntime, llm: { response_timeout_seconds: responseTimeoutSeconds }, llm_profiles: modelProfiles, active_llm_profile_id: activeLLMProfileID, credentials, review_automation: { profiles: reviewProfiles.map((profile) => ({ id: profile.id, source: profile.source, name: profile.name.trim(), base_url: profile.base_url.trim(), credential: profile.credential_value.trim() || undefined, clear_credential: profile.clear_credential, sync_hour: profile.sync_hour, auto_analyze: profile.auto_analyze, enabled: profile.enabled })) }, clear_secrets: [...clearSecrets].filter((key) => key !== 'llm_api_key') }),
		});
		if (includeAgent) {
			if (!payload.agent_settings) throw new Error('保存响应缺少 Skill/MCP 配置，请重新读取确认');
			agent.acceptSaved(payload.agent_settings);
		}
		setSettings(payload.data);
		loadNotifications(payload.data.notifications);
		window.dispatchEvent(new Event(notificationSettingsChangedEvent));
		setAgentRuntime(payload.data.agent_runtime || 'hermes');
		const savedProfiles = normalizeLLMProfiles(payload.data);
		setLLMProfiles(savedProfiles);
		const savedActive = savedProfiles.find((profile) => profile.id === payload.data.active_llm_profile_id) || savedProfiles[0];
		setActiveLLMProfileID(savedActive.id);
		loadProfileFields(savedActive);
		setProfileKeyValues({});
		setClearProfileKeys(new Set());
		const savedReviewProfiles = toProfileDrafts(payload.data.review_automation?.profiles || []);
		setReviewProfiles(savedReviewProfiles);
		void refreshBrowserAuthStatuses(savedReviewProfiles);
		setSecrets(emptySecrets());
		setClearSecrets(new Set());
		return payload.data;
	};

	const save = async (event: FormEvent) => {
		event.preventDefault();
		if (!config || !notifications || saving) return;
		setState('saving');
		setMessage('');
		try {
			await agent.run(async () => { await persistSettings(); });
			setState('saved');
			setMessage('保存成功');
			onSaved?.();
			onClose();
		} catch (error) {
			setState('error');
			setMessage(error instanceof Error && error.message ? `保存失败：${error.message}` : '保存失败');
		}
	};

	const saveWithoutAgent = async () => {
		if (!config || !notifications || saving || agent.loading || agent.dirty) return;
		setState('saving');
		setMessage('');
		try {
			await agent.run(async () => { await persistSettings({ includeAgent: false }); }, { allowWithoutAgent: true });
			setState('saved');
			setMessage('模型与基础设置已保存（未改动原有 Skill/MCP 配置）');
			onSaved?.();
			onClose();
		} catch (error) {
			setState('error');
			setMessage(error instanceof Error && error.message ? `保存失败：${error.message}` : '保存失败');
		}
	};

	const testConnection = async () => {
		if (!config || !notifications || saving) return;
		setState('saving');
		setMessage('正在保存设置并通过 Agent 调用模型探针');
		setTestState('testing');
		setTestResult(null);
		try {
			const allowWithoutAgent = !agent.ready && !agent.dirty;
			await agent.run(async () => { await persistSettings({ includeAgent: agent.ready && agent.dirty }); }, { allowWithoutAgent });
			const payload = await requestJSON<{ data: LLMConnectionTestResult }>(config, '/api/v1/settings/llm/test', { method: 'POST' });
			setTestResult(payload.data);
			setTestState('success');
			setState('saved');
			setMessage(`Agent 模型连接成功，耗时 ${payload.data.latency_ms}ms`);
		} catch (error) {
			setTestState('error');
			setState('error');
			setMessage(error instanceof Error ? error.message : '模型连接测试失败');
		}
	};

	const openRuntimeLogs = async () => {
		if (!window.aStock?.openRuntimeLogs) return;
		setOpeningRuntimeLogs(true);
		try {
			await window.aStock.openRuntimeLogs();
		} catch (error) {
			setState('error');
			setMessage(error instanceof Error ? error.message : '打开日志目录失败');
		} finally {
			setOpeningRuntimeLogs(false);
		}
	};

	if (!open) return null;

	return (
		<div className="settings-overlay" role="dialog" aria-modal="true" aria-label="系统设置" onMouseDown={(event) => { if (event.target === event.currentTarget) closeSettings(); }}>
			<aside className="settings-drawer">
				<header className="settings-header">
					<div><span>AI RUNTIME</span><h2>系统设置</h2><p>管理运行引擎、共享模型、数据源与钉钉和飞书机器人</p></div>
					<button type="button" onClick={closeSettings} disabled={saving} aria-label="关闭设置"><X size={20} /></button>
				</header>

				{state === 'loading' && <div className="settings-loading"><LoaderCircle className="spin" size={22} /><span>读取本机设置</span></div>}
				{state !== 'loading' && (
					<form ref={formRef} className="settings-form" onSubmit={save}>
						{state === 'error' && !settings && (
							<div className="settings-load-error" role="alert">
								<CircleAlert size={18} />
								<span>{message || '读取本机设置失败'}</span>
								<button type="button" onClick={() => setReloadNonce((current) => current + 1)}>
									<RefreshCw size={14} />
									重试读取
								</button>
							</div>
						)}
						<fieldset className="settings-form-fields" disabled={saving}>
						<AgentSettingsPanel config={config} open={open} agent={agent} disabled={saving} />

						<div ref={llmSectionRef}>
						<SettingsSection title="大模型和运行时配置" description="对话、个股研究、复盘与持仓检查使用同一个引擎选择，模型、Skills 和 MCP 共用一套设置。" icon={<Bot size={18} />}>
							{needsLLMSetup && <div className="llm-setup-entry"><span>配置一个大模型，开启 AI 功能</span><button type="button" onClick={() => { setLLMSetupTourDismissed(false); setLLMSetupTourRequested(true); }}>开始配置引导</button></div>}
							<div className="runtime-selector">
								<span className="runtime-selector-label">运行引擎</span>
								<div className="runtime-selector-buttons" role="group" aria-label="运行引擎">
									<button type="button" aria-pressed={agentRuntime === 'hermes'} onClick={() => setAgentRuntime('hermes')}>Hermes</button>
									<button type="button" aria-pressed={agentRuntime === 'codex'} onClick={() => setAgentRuntime('codex')}>Codex<span className="runtime-beta-badge">Beta</span></button>
									<button type="button" aria-pressed={agentRuntime === 'eino'} onClick={() => setAgentRuntime('eino')}>Eino<span className="runtime-beta-badge">纯Go</span></button>
								</div>
								<small>保存后新对话轮次和新任务使用所选引擎；进行中的任务继续完成。</small>
							</div>
                            {agentRuntime === 'codex' && !['auto', 'responses', 'codex_responses'].includes(apiMode) && <p className="model-list-message error">保存时会检测此连接是否支持 Responses；检测通过后统一使用 Responses，不支持时无法启用 Codex。</p>}
                            {Object.entries(settings?.runtimes || {}).map(([id, status]) => <div key={id} className={`llm-connection-test ${status.available && status.configured ? 'success' : ''}`}><div><Bot size={17} /><span><strong>{id === 'codex' ? 'Codex' : id === 'eino' ? 'Eino' : 'Hermes'} {status.version || ''} · {status.available ? '已安装' : '不可用'}</strong><small>{status.message || (status.configured ? '共享模型配置已就绪' : '请配置模型连接')}</small></span></div></div>)}
                            <div className="llm-profile-toolbar">
								<label><span>模型配置</span><select value={activeLLMProfileID} onChange={(event) => selectLLMProfile(event.target.value)}>{llmProfiles.map((profile) => <option value={profile.id} key={profile.id}>{profile.name} · {profile.model || llmProviderDefinition(profile.provider).label}</option>)}</select></label>
								<button type="button" onClick={addLLMProfile}><Plus size={14} />新增配置</button>
								<button type="button" className="danger" onClick={removeLLMProfile} disabled={llmProfiles.length <= 1}><Trash2 size={14} />删除</button>
							</div>
							<label><span>配置名称</span><input value={profileName} onChange={(event) => { setProfileName(event.target.value); patchSelectedLLMProfile({ name: event.target.value }); }} placeholder="例如 DeepSeek 日常 / GPT-5.6 Sol 深度分析" /></label>
							<div className="llm-setup-provider-fields" data-llm-setup-target="provider">
							<div className="settings-grid two-columns">
								<label><span>服务商</span><select value={provider} onChange={(event) => updateProvider(event.target.value)}>{llmProviders.map((item) => <option value={item.id} key={item.id}>{item.label}</option>)}</select></label>
								<label><span>接口协议</span><select value={apiMode} onChange={(event) => updateAPIMode(event.target.value)}><option value="codex_responses">Responses API</option><option value="chat_completions">Chat Completions</option><option value="anthropic_messages">Anthropic Messages</option><option value="auto">自动检测（优先 Responses）</option></select></label>
							</div>
								<label><span>API Base URL</span><input value={baseURL} onChange={(event) => updateBaseURL(event.target.value)} placeholder="https://api.example.com/v1" />{llmProviderDefinition(provider).protocolBaseURLs && <small>切换协议时同步对应的官方地址；自定义地址保持不变。</small>}</label>
							</div>
							<div data-llm-setup-target="key">
								<SecretField key={`llm-api-key-${activeLLMProfileID}-${settings?.updated_at}`} label="模型 API Key" secretKey="llm_api_key" status={selectedLLMProfile?.api_key} value={profileKeyValues[activeLLMProfileID] || ''} clearing={clearProfileKeys.has(activeLLMProfileID)} onChange={updateSecret} onClear={toggleClear} hint="已保存密钥默认隐藏，点击眼睛可查看；输入新值可替换当前配置的密钥" revealable readSavedValue={readSavedModelKey} />
							</div>
								<div className="model-field" data-llm-setup-target="model">
									<span className="model-field-heading"><span>模型</span>{modelListState === 'success' && <button type="button" onClick={() => setManualModel((current) => !current)}>{manualModel ? '使用下拉' : '手动输入'}</button>}</span>
									<span className="model-picker-row">
										{modelListState === 'success' && !manualModel ? <select value={model} onChange={(event) => { if (event.target.value === manualModelOption) setManualModel(true); else updateModel(event.target.value); }}><option value="">请选择模型</option>{selectableModels.map((option) => <option value={option.id} key={option.id}>{modelOptionLabel(option)}</option>)}<option value={manualModelOption}>手动输入其他模型…</option></select> : <input value={model} onChange={(event) => updateModel(event.target.value)} placeholder="例如 gpt-5.5 或 deepseek-v4-pro" />}
										<button type="button" className="model-refresh-button" onClick={() => void fetchModels()} disabled={!config || state === 'saving' || modelListState === 'loading'}>{modelListState === 'loading' ? <LoaderCircle className="spin" size={14} /> : <RefreshCw size={14} />}{modelListState === 'success' ? '刷新' : '获取模型'}</button>
									</span>
									<small className={`model-list-message ${modelListState}`}>{modelListMessage || '请先填写 Base URL 和 API Key，再获取模型列表；也可继续手动输入。'}</small>
									{selectedModelCapability && <small className="model-list-message">思考选项：{selectedModelCapability.options.map((option) => option.label).join('、')} · {selectedModelCapability.source === 'model_api' ? '来源：模型接口' : selectedModelCapability.source === 'hermes' ? '来源：Hermes 模型目录' : selectedModelCapability.source === 'unknown' ? '能力未确认' : '来源：官方文档'}</small>}
								</div>
							<label className="settings-timeout-field"><span>模型响应等待时间（秒）</span><input type="number" min={30} max={3600} step={30} value={responseTimeoutSeconds} onChange={(event) => setResponseTimeoutSeconds(Number(event.target.value) || defaultResponseTimeoutSeconds)} /><small>默认 300 秒，范围 30–3600 秒；模型长时间无响应时将等待更久再重试。</small></label>
							<div className={`llm-connection-test ${testState}`}>
								<div><PlugZap size={17} /><span><strong>{testState === 'success' ? 'Agent 模型连接可用' : testState === 'error' ? '连接测试未通过' : testState === 'testing' ? 'Agent 正在请求模型' : 'Agent 真实模型探针'}</strong><small>{testResult ? `${testResult.runtime === 'codex' ? 'Codex' : testResult.runtime === 'eino' ? 'Eino' : 'Hermes'} · ${testResult.model} · ${testResult.api_mode} · ${testResult.latency_ms}ms · ${testResult.response}` : '自动检测会发送一次简短的 Responses 请求；密钥或网络错误会保留原设置。保存后可测试当前引擎。'}</small></span></div>
								<button type="button" onClick={testConnection} disabled={!config || !notifications || (!agent.ready && agent.dirty) || agent.loading || saving}>{testState === 'testing' ? <LoaderCircle className="spin" size={15} /> : <PlugZap size={15} />}保存并测试连接</button>
							</div>
						</SettingsSection>

						</div>

						<SettingsSection title="大V复盘自动化" description="按平台管理多套采集配置，每个大V订阅可以绑定其中一套。" icon={<Clock3 size={18} />}>
							<div className="review-profile-tabs" role="tablist" aria-label="复盘平台">{reviewPlatformIDs.map((source) => <button type="button" role="tab" aria-selected={reviewSource === source} className={reviewSource === source ? 'active' : ''} onClick={() => setReviewSource(source)} key={source}>{reviewSourceLabel(source)}<em>{reviewProfiles.filter((profile) => profile.source === source).length}</em></button>)}</div>
							<div className="review-profile-list">
								{reviewProfiles.filter((profile) => profile.source === reviewSource).map((profile) => <ReviewProfileCard config={config} zsxqStatus={profile.source === 'zsxq' ? zsxqSource : undefined} onZsxqAuthorized={() => void refreshZsxqSource()} profile={profile} browserAuthStatus={browserAuthStatuses[profile.id]} openingBrowser={openingBrowserProfile === profile.id} onOpenBrowserLogin={() => void openReviewSourceLogin(profile)} onChange={(patch) => updateReviewProfile(profile.id, patch)} onRemove={() => removeReviewProfile(profile.id)} canRemove key={profile.id} />)}
								{!reviewProfiles.some((profile) => profile.source === reviewSource) && <div className="review-profile-empty"><strong>还没有{reviewSourceLabel(reviewSource)}配置</strong><span>可以添加多套配置，并让不同大V订阅使用不同登录态或同步时段。</span></div>}
							</div>
							<button type="button" className="review-profile-add" onClick={() => addReviewProfile(reviewSource)}><Plus size={14} />添加{reviewSourceLabel(reviewSource)}配置</button>
							<p className="settings-field-note">雪球、淘股吧和 X 使用内置浏览器，登录凭据保存在本机。知识星球通过官方 zsxq-cli 授权，只读取星主已开通 Skill 权限的星球。公开 X 帖子和微信公众号文章可在「大V复盘日记」粘贴链接导入。</p>
						</SettingsSection>

						<SettingsSection title="行情与内容数据源" description="现有公共接口继续直接使用；以下凭据为增强数据与后续接入准备。" icon={<Database size={18} />}>
							<div className="public-source-status">
								<span><CheckCircle2 size={14} />东方财富：公共行情已接入</span>
								<span><CheckCircle2 size={14} />新浪财经：公共行情已接入</span>
								<span><CheckCircle2 size={14} />财联社：公开资讯已接入</span>
							</div>
							<SecretField label="Tushare Pro Token" secretKey="tushare_token" status={settings?.credentials.tushare_token} value={secrets.tushare_token} clearing={clearSecrets.has('tushare_token')} onChange={updateSecret} onClear={toggleClear} hint="预留：基础数据、指数和日线增强" />
							<SecretField label="同花顺 Cookie / Token" secretKey="ths_cookie" status={settings?.credentials.ths_cookie} value={secrets.ths_cookie} clearing={clearSecrets.has('ths_cookie')} onChange={updateSecret} onClear={toggleClear} hint="预留：涨停原因与题材催化数据" />
							<SecretField label="东方财富 Cookie" secretKey="eastmoney_cookie" status={settings?.credentials.eastmoney_cookie} value={secrets.eastmoney_cookie} clearing={clearSecrets.has('eastmoney_cookie')} onChange={updateSecret} onClear={toggleClear} hint="当前公共行情不需要，预留登录态接口" />
						</SettingsSection>

						<div ref={notificationSectionRef}>{notifications ? <NotificationSettingsPanel revision={notificationRevision} config={config} draft={notifications} disabled={state === 'saving' || testState === 'testing'} onChange={changeNotifications} onSave={() => void saveNotifications()} onTestingChange={setNotificationTesting} /> : <p role="alert">通知配置未读取成功，请重新打开设置后重试。</p>}</div>

						<div ref={updateSectionRef}><AppUpdatePanel /></div>

						<SettingsSection className="runtime-log-section" title="运行日志" description="遇到问题时，可将此目录中的日志文件提供给开发者排查。" icon={<FolderOpen size={18} />}>
							<div className="runtime-log-summary">
								<span><strong>{runtimeLogStatus?.available ? '日志正在自动保存' : '请在桌面应用中查看日志'}</strong><small>{runtimeLogStatus ? `每个文件最多 ${runtimeLogStatus.max_file_mb} MB，保留 ${runtimeLogStatus.backup_files} 份历史记录；密钥和登录凭据会在写入前隐藏。` : '浏览器开发模式不保存桌面运行日志。'}</small>{runtimeLogStatus?.directory && <code title={runtimeLogStatus.directory}>{runtimeLogStatus.directory}</code>}</span>
								<button type="button" onClick={() => void openRuntimeLogs()} disabled={!runtimeLogStatus?.available || openingRuntimeLogs}>{openingRuntimeLogs ? <LoaderCircle className="spin" size={15} /> : <FolderOpen size={15} />}打开日志目录</button>
							</div>
						</SettingsSection>

						<footer className="settings-footer">
							<div className={`settings-message ${state}`} role={state === 'error' ? 'alert' : 'status'}>{state === 'saved' && <CheckCircle2 size={15} />}{state === 'error' && <CircleAlert size={15} />}<span>{state === 'error' && !settings ? '设置尚未加载，请先重试读取。' : (message || '留空的模型密钥会保留已保存的值。')}</span></div>
							<button type="button" onClick={closeSettings} disabled={saving}>取消</button>
							{!agent.ready && !agent.loading && !agent.dirty && <button type="button" data-llm-setup-target="save" onClick={() => void saveWithoutAgent()} disabled={!config || !notifications || saving}>{state === 'saving' ? <LoaderCircle className="spin" size={16} /> : <Save size={16} />}仅保存模型与引擎设置</button>}
							<button type="submit" className="settings-save" data-llm-setup-target={!agent.ready && !agent.loading && !agent.dirty ? undefined : 'save'} disabled={!config || !notifications || !agent.ready || agent.loading || saving}>{state === 'saving' ? <LoaderCircle className="spin" size={16} /> : <Save size={16} />}保存设置</button>
						</footer>
						</fieldset>
					</form>
				)}
			</aside>
			{llmSetupTourOpen && <LLMSetupTour formRef={formRef} canContinue={[Boolean(provider && baseURL.trim()), provider === 'custom' || Boolean((profileKeyValues[activeLLMProfileID] || '').trim()) || Boolean(selectedLLMProfile?.api_key.configured && !clearProfileKeys.has(activeLLMProfileID)), Boolean(model.trim()), Boolean(config && notifications && (agent.ready || (!agent.loading && !agent.dirty)))]} busy={saving} error={state === 'error' ? message : (!agent.ready && agent.loadError ? agent.loadError : undefined)} onDismiss={() => setLLMSetupTourDismissed(true)} onSave={() => { if (!agent.ready && !agent.dirty) void saveWithoutAgent(); else formRef.current?.requestSubmit(); }} />}
		</div>
	);
}

function ReviewProfileCard({ profile, browserAuthStatus, openingBrowser, onOpenBrowserLogin, onChange, onRemove, canRemove, config, zsxqStatus, onZsxqAuthorized }: { profile: ReviewProfileDraft; browserAuthStatus?: BrowserAuthStatus; openingBrowser: boolean; onOpenBrowserLogin: () => void; onChange: (patch: Partial<ReviewProfileDraft>) => void; onRemove: () => void; canRemove: boolean; config: BackendConfig | null; zsxqStatus?: ReviewSourceInfo | null; onZsxqAuthorized: () => void }) {
	const sourceLabel = reviewSourceLabel(profile.source as ReviewSource);
	return <article className={`review-profile-card ${profile.enabled ? '' : 'disabled'}`}>
		<header><div><span className={`review-profile-source ${profile.source}`}>{sourceLabel}</span><strong>{profile.name || '未命名配置'}</strong></div><div><button type="button" className={profile.enabled ? 'profile-enabled active' : 'profile-enabled'} onClick={() => onChange({ enabled: !profile.enabled })}>{profile.enabled ? '已启用' : '已停用'}</button>{canRemove && <button type="button" className="profile-remove" title="删除配置" onClick={onRemove}><Trash2 size={14} /></button>}</div></header>
		<div className="review-profile-grid">
			<label><span>配置名称</span><input value={profile.name} onChange={(event) => onChange({ name: event.target.value })} placeholder={`${sourceLabel}配置名称`} /></label>
			<label><span>每日同步时间</span><select value={profile.sync_hour} onChange={(event) => onChange({ sync_hour: Number(event.target.value) })}>{Array.from({ length: 24 }, (_, hour) => <option value={hour} key={hour}>{String(hour).padStart(2, '0')}:00</option>)}</select></label>
		</div>
		{profile.source !== 'x' && <label><span>平台地址</span><input value={profile.base_url} onChange={(event) => onChange({ base_url: event.target.value })} placeholder={reviewPlatforms[profile.source as ReviewSource].url} /></label>}
		{profile.source === 'zsxq'
			? <ZsxqAuthPanel config={config} status={zsxqStatus} onAuthorized={onZsxqAuthorized} />
			: <div className={`profile-browser-auth ${browserAuthStatus?.configured ? 'ready' : ''}`}><Globe2 size={18} /><span><strong>{browserAuthStatus?.configured ? `${sourceLabel}浏览器已登录` : `使用内置浏览器登录${sourceLabel}`}</strong><small>{browserAuthStatus?.message || '打开后由你亲自完成登录或安全验证，然后点击“我已完成登录”保存登录态。'}</small>{browserAuthStatus?.updated_at && <em>最近保存 {new Date(browserAuthStatus.updated_at).toLocaleString('zh-CN', { hour12: false })}</em>}</span><button type="button" onClick={onOpenBrowserLogin} disabled={openingBrowser}>{openingBrowser ? <LoaderCircle className="spin" size={14} /> : <LogIn size={14} />}{openingBrowser ? '等待确认登录' : browserAuthStatus?.configured ? '重新登录' : '打开登录窗口'}</button></div>}
		<label className="profile-ai-toggle"><span>抓取后自动 AI 提炼</span><button type="button" className={profile.auto_analyze ? 'active' : ''} onClick={() => onChange({ auto_analyze: !profile.auto_analyze })}>{profile.auto_analyze ? '已开启' : '已关闭'}</button></label>
	</article>;
}

// ZsxqAuthPanel 把官方 CLI 的设备授权搬到页面上：后端生成 device code 并代持轮询，
// 页面只负责展示二维码和确认码。device code 不会出现在前端。
function ZsxqAuthPanel({ config, status, onAuthorized }: { config: BackendConfig | null; status?: ReviewSourceInfo | null; onAuthorized: () => void }) {
	const authorized = Boolean(status?.sync_ready);
	const [session, setSession] = useState<ReviewZsxqAuthSession | null>(null);
	const [starting, setStarting] = useState(false);
	const [error, setError] = useState('');
	const authorizedRef = useRef(onAuthorized);

	useEffect(() => {
		authorizedRef.current = onAuthorized;
	}, [onAuthorized]);

	// 重新挂载时恢复未完成的授权：设置抽屉关掉再打开，二维码不应该消失。
	useEffect(() => {
		if (!config) return;
		let cancelled = false;
		requestJSON<{ data: ReviewZsxqAuthSession | null }>(config, '/api/v1/reviews/zsxq/auth/device')
			.then((payload) => {
				if (!cancelled && payload.data?.status === 'pending') setSession(payload.data);
			})
			.catch(() => undefined);
		return () => { cancelled = true; };
	}, [config]);

	useEffect(() => {
		if (!config || session?.status !== 'pending') return;
		let cancelled = false;
		const timer = window.setInterval(() => {
			void requestJSON<{ data: ReviewZsxqAuthSession | null }>(config, '/api/v1/reviews/zsxq/auth/device')
				.then((payload) => {
					if (cancelled) return;
					setSession(payload.data);
					if (payload.data?.status === 'authorized') authorizedRef.current();
				})
				.catch(() => undefined);
		}, 2500);
		return () => { cancelled = true; window.clearInterval(timer); };
	}, [config, session?.id, session?.status]);

	const start = async () => {
		if (!config) return;
		setStarting(true);
		setError('');
		try {
			const payload = await requestJSON<{ data: ReviewZsxqAuthSession }>(config, '/api/v1/reviews/zsxq/auth/device', { method: 'POST' });
			setSession(payload.data);
		} catch (reason) {
			setError(reason instanceof Error ? reason.message : '生成授权二维码失败');
		} finally {
			setStarting(false);
		}
	};

	const cancel = async () => {
		if (config) {
			try {
				await requestJSON(config, '/api/v1/reviews/zsxq/auth/device', { method: 'DELETE' });
			} catch {
				// 取消失败不影响本地收起，后端会等设备码自然过期。
			}
		}
		setSession(null);
	};

	const showingQR = session?.status === 'pending';
	return <div className={`zsxq-auth ${authorized && !showingQR ? 'ready' : ''}`}>
		<div className="zsxq-auth-head">
			<QrCode size={18} />
			<span>
				<strong>{showingQR ? '等待手机扫码' : authorized ? '知识星球已授权' : '扫码授权知识星球'}</strong>
				<small>{authorized && !showingQR ? (status?.message || '授权有效，可同步星主已开通 Skill 权限的星球') : '点击生成二维码，用知识星球 App 扫码确认。凭据写入系统钥匙串，本应用不保存 token。'}</small>
			</span>
			{!showingQR && <button type="button" onClick={() => void start()} disabled={!config || starting}>{starting ? <LoaderCircle className="spin" size={14} /> : <QrCode size={14} />}{starting ? '生成中' : authorized ? '重新授权' : '扫码授权'}</button>}
		</div>
		{error && <small className="zsxq-auth-error" role="alert">{error}</small>}
		{showingQR && <div className="zsxq-auth-body">
			<div className="zsxq-auth-qr"><QRCodeSVG value={session.verification_url} size={164} marginSize={1} /></div>
			<div className="zsxq-auth-meta">
				<span>确认码</span>
				<strong>{session.user_code}</strong>
				<small>二维码与确认码等效，约 10 分钟内有效。扫码完成后这里会自动刷新。</small>
				<a href={session.verification_url} target="_blank" rel="noreferrer">在浏览器中打开</a>
				<button type="button" className="zsxq-auth-cancel" onClick={() => void cancel()}>取消本次授权</button>
			</div>
		</div>}
		{session && session.status !== 'pending' && session.status !== 'authorized' && <div className="zsxq-auth-state" role="status">
			<CircleAlert size={14} />
			<span>{session.message}</span>
			<button type="button" onClick={() => void start()} disabled={!config || starting}>重新生成</button>
			<button type="button" onClick={() => setSession(null)}>关闭</button>
		</div>}
	</div>;
}

function toProfileDrafts(profiles: ReviewAutomationProfile[]): ReviewProfileDraft[] {
	return profiles.filter((profile) => reviewPlatformIDs.includes(profile.source as ReviewSource)).map((profile) => ({ ...profile, credential_value: '', clear_credential: false }));
}

function normalizeLLMProfiles(settings: AppSettings): LLMProfile[] {
	const profiles = settings.llm_profiles?.length ? settings.llm_profiles : [{ id: 'llm-default', name: settings.llm.model || llmProviderDefinition(settings.llm.provider).label, provider: settings.llm.provider, base_url: settings.llm.base_url, model: settings.llm.model, api_mode: settings.llm.api_mode, api_key: settings.llm.api_key }];
	return profiles.map((profile) => {
		// The backend's initial empty profile uses legacy display defaults. Apply
		// new form defaults only to that untouched profile, never a saved connection.
		if (profile.provider || profile.base_url || profile.model || profile.api_key.configured) return profile;
		const definition = llmProviderDefinition('openai');
		return { ...profile, provider: definition.id, base_url: definition.baseURL, api_mode: definition.apiMode };
	});
}

function newProfileDraft(source: ReviewSource): ReviewProfileDraft {
	const suffix = `${Date.now()}-${Math.random().toString(16).slice(2)}`;
	const baseURL = reviewPlatforms[source].url;
	// 知识星球单日主题可达 20 条以上，逐条 AI 提炼成本高，默认关闭，交给每日复盘统一归纳。
	return { id: `${source}-${suffix}`, source, name: `${reviewSourceLabel(source)}配置`, base_url: baseURL, credential: { configured: false }, credential_value: '', clear_credential: false, sync_hour: 7, auto_analyze: source !== 'zsxq', enabled: true };
}

function reviewSourceLabel(source: ReviewSource) { return reviewPlatforms[source].label; }

function modelOptionLabel(option: LLMModelOption) {
	const detail = option.display_name || option.owned_by;
	return detail && detail !== option.id ? `${option.id} · ${detail}` : option.id;
}

function SecretField({ label, secretKey, status, value, clearing, onChange, onClear, hint, revealable = false, readSavedValue }: {
	label: string;
	secretKey: SecretKey;
	status?: SecretSettingStatus;
	value: string;
	clearing: boolean;
	onChange: (key: SecretKey, value: string) => void;
	onClear: (key: SecretKey) => void;
	hint?: string;
	revealable?: boolean;
	readSavedValue?: (signal: AbortSignal) => Promise<string>;
}) {
	const [revealed, setRevealed] = useState(false);
	// Viewing a saved key must not turn it (or the mask) into an unsaved edit.
	const [savedValue, setSavedValue] = useState('');
	const [loading, setLoading] = useState(false);
	const [revealError, setRevealError] = useState('');
	const revealRequest = useRef<AbortController | null>(null);
	useEffect(() => () => revealRequest.current?.abort(), []);

	const cancelReveal = () => {
		revealRequest.current?.abort();
		revealRequest.current = null;
		setLoading(false);
		setSavedValue('');
		setRevealError('');
	};
	const toggleRevealed = async () => {
		cancelReveal();
		if (revealed) {
			setRevealed(false);
			return;
		}
		if (value) {
			setRevealed(true);
			return;
		}
		if (!status?.configured || !readSavedValue) return;
		const controller = new AbortController();
		revealRequest.current = controller;
		setLoading(true);
		try {
			const key = await readSavedValue(controller.signal);
			if (controller.signal.aborted) return;
			setSavedValue(key);
			setRevealed(true);
		} catch (error) {
			if (!controller.signal.aborted) {
				const missingEndpoint = error instanceof BackendRequestError && error.status === 404 && error.message.trim() === '404 page not found';
				setRevealError(missingEndpoint ? '当前后端尚未加载密钥查看功能，请重新启动应用后再试' : '读取已保存密钥失败，请重试');
			}
		} finally {
			if (!controller.signal.aborted) {
				revealRequest.current = null;
				setLoading(false);
			}
		}
	};
	const hasSavedValue = revealable && status?.configured && !clearing;
	return (
		<label className={`secret-field ${clearing ? 'clearing' : ''}`}>
			<span className="secret-field-heading"><span>{label}{hint && <small>{hint}</small>}</span>{status?.configured && <em>{clearing ? '等待清除' : `已配置 ${status.masked || ''}`}</em>}</span>
			<span className="secret-input-row">
				<KeyRound size={15} />
				<input aria-label={label} type={revealable && revealed ? 'text' : 'password'} autoComplete="new-password" value={value || (revealed ? savedValue : '')} disabled={clearing} onChange={(event) => { cancelReveal(); onChange(secretKey, event.target.value); }} placeholder={hasSavedValue ? '••••••••••••' : status?.configured ? '输入新值可覆盖，留空保持不变' : '输入凭据'} />
				{revealable && <button type="button" className="secret-visibility-button" onClick={() => void toggleRevealed()} disabled={clearing || loading || (!value && !(hasSavedValue && readSavedValue))} title={revealed ? '隐藏 API Key' : '显示 API Key'} aria-label={revealed ? '隐藏 API Key' : '显示 API Key'} aria-pressed={revealed} aria-busy={loading}>{loading ? <LoaderCircle className="spin" size={15} /> : revealed ? <EyeOff size={15} /> : <Eye size={15} />}</button>}
				{status?.configured && <button type="button" className="secret-clear-button" onClick={() => { cancelReveal(); setRevealed(false); onClear(secretKey); }} title={clearing ? '取消清除' : '清除已保存凭据'}><Trash2 size={14} />{clearing ? '撤销' : '清除'}</button>}
			</span>
			{revealError && <small className="model-list-message error" role="alert">{revealError}</small>}
		</label>
	);
}
