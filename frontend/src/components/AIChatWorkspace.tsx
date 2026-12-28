import { ReasoningControl } from './ReasoningControl';
import {
	Bot,
	Check,
	Copy,
	Eye,
	LoaderCircle,
	MessageSquarePlus,
	PanelLeft,
	PanelLeftClose,
	PanelLeftOpen,
	RefreshCw,
	Send,
	Settings,
	Shield,
	ShieldAlert,
	ShieldCheck,
	Square,
	Trash2,
} from 'lucide-react';
import { FormEvent, KeyboardEvent, useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { AppSettings, BackendConfig, LLMModelOption, LLMModelsResult, LLMProfile, requestJSON } from '../lib/backend';
import { llmProviderDefaultModel } from '../lib/llm-providers';
import {
	ChatConversation,
	ChatMessage,
	ChatPermissionMode,
	chatModelKey,
	chatPermissionOptions,
	clearAgentSessionIDs,
	createChatConversation,
	createChatID,
	deriveChatTitle,
	effectiveChatPermissionMode,
	normalizeChatPermissionMode,
	parseStoredConversations,
	resumableAgentSessionID,
	storeableConversations,
} from '../lib/chat';
import { streamAgentPrompt, type AgentClarifyRequest } from '../lib/agent';
import { MessageContent } from './MarkdownContent';
import { AIThinkingPanel } from './AIThinkingPanel';

type Props = {
	config: BackendConfig | null;
	refreshKey: number;
	hidden?: boolean;
	initialPrompt?: string;
	initialAnalysisID?: string;
	onInitialPromptConsumed?: () => void;
	onOpenSettings: () => void;
};

type ModelState = 'loading' | 'ready' | 'missing' | 'error';
type ModelListState = 'idle' | 'loading' | 'ready' | 'error';
type ModelSwitchState = 'idle' | 'switching' | 'saved' | 'error';
type ChatLLMConfig = Pick<AppSettings['llm'], 'provider' | 'base_url' | 'model' | 'api_mode'>;
const STORAGE_KEY = 'easy-stock.ai-conversations.v1';
const LEGACY_STORAGE_KEY = 'a-stock-ai.ai-conversations.v1';
const RAIL_COLLAPSED_KEY = 'easy-stock.ai-rail-collapsed.v1';
const manualModelOption = '__manual_model_input__';

function loadInitialRailCollapsed(): boolean {
	try {
		const saved = window.localStorage.getItem(RAIL_COLLAPSED_KEY);
		if (saved === '1') return true;
		if (saved === '0') return false;
	} catch {
		// ignore storage errors
	}
	return typeof window !== 'undefined' && window.innerWidth < 1400;
}

function loadStoredConversations() {
	const current = window.localStorage.getItem(STORAGE_KEY);
	if (current !== null) return parseStoredConversations(current);
	const legacy = window.localStorage.getItem(LEGACY_STORAGE_KEY);
	if (legacy === null) return [];
	const conversations = parseStoredConversations(legacy);
	window.localStorage.setItem(STORAGE_KEY, JSON.stringify(storeableConversations(conversations)));
	return conversations;
}

const starterPrompts = [
	'结合这套交易体系，梳理大拐点、小拐点和锚定物之间的关系。',
	'把一个主观交易判断拆成可回测的量化因子，并说明验证方法。',
	'审查当前项目的拐点识别方案，找出可能造成未来函数的地方。',
	'帮我设计今天的复盘清单，区分事实、预期与明日验证条件。',
];

export function AIChatWorkspace({ config, refreshKey, hidden = false, initialPrompt, initialAnalysisID, onInitialPromptConsumed, onOpenSettings }: Props) {
	const [conversations, setConversations] = useState<ChatConversation[]>(() => {
		try {
			return loadStoredConversations();
		} catch {
			return [];
		}
	});
	const [activeID, setActiveID] = useState(() => conversations[0]?.id || '');
	const [railCollapsed, setRailCollapsed] = useState<boolean>(() => loadInitialRailCollapsed());
	const [draft, setDraft] = useState('');
	const [sending, setSending] = useState(false);
	const [modelState, setModelState] = useState<ModelState>('loading');
	const [llmConfig, setLLMConfig] = useState<ChatLLMConfig | null>(null);
	const [llmProfiles, setLLMProfiles] = useState<LLMProfile[]>([]);
	const [activeLLMProfileID, setActiveLLMProfileID] = useState('');
	const [modelOptions, setModelOptions] = useState<LLMModelOption[]>([]);
	const [modelListState, setModelListState] = useState<ModelListState>('idle');
	const [modelListMessage, setModelListMessage] = useState('');
	const [modelSwitchState, setModelSwitchState] = useState<ModelSwitchState>('idle');
	const [modelSwitchMessage, setModelSwitchMessage] = useState('');
	const [manualModelEditing, setManualModelEditing] = useState(false);
	const [manualModelDraft, setManualModelDraft] = useState('');
	const [copiedID, setCopiedID] = useState('');
	const [pendingMessageID, setPendingMessageID] = useState('');
	const [activityStatus, setActivityStatus] = useState('正在理解问题并组织答案…');
	const [activityTrail, setActivityTrail] = useState<string[]>([]);
	const [sendingStartedAt, setSendingStartedAt] = useState<number | null>(null);
	const [elapsedSeconds, setElapsedSeconds] = useState(0);
	const [approvalQueue, setApprovalQueue] = useState<Array<{ id: string; description?: string; command?: string; respond: (choice: 'once' | 'session' | 'deny') => void }>>([]);
	const [agentRuntime, setAgentRuntime] = useState('hermes');
	const [draftPermissionMode, setDraftPermissionMode] = useState<ChatPermissionMode>('default');
	const [clarifyQueue, setClarifyQueue] = useState<Array<{ id: string; request: AgentClarifyRequest; respond: (answer: string) => void }>>([]);
	const [clarifyDraft, setClarifyDraft] = useState('');
	const approvalRequest = approvalQueue[0] || null;
	const clarifyRequest = clarifyQueue[0] || null;
	const abortRef = useRef<AbortController | null>(null);
	const textareaRef = useRef<HTMLTextAreaElement | null>(null);
	const messageStageRef = useRef<HTMLDivElement | null>(null);
	const followEndRef = useRef(true);
	const modelMessageTimerRef = useRef<number | null>(null);

	const activeConversation = useMemo(
		() => conversations.find((conversation) => conversation.id === activeID) || null,
		[activeID, conversations],
	);
	const permissionOptions = useMemo(() => chatPermissionOptions(agentRuntime), [agentRuntime]);
	const rawPermissionMode = activeConversation ? activeConversation.permission_mode : draftPermissionMode;
	const effectivePermissionMode = useMemo(
		() => effectiveChatPermissionMode(rawPermissionMode, agentRuntime),
		[rawPermissionMode, agentRuntime],
	);
	const activePermissionOption = useMemo(
		() => permissionOptions.find((option) => option.value === effectivePermissionMode) || permissionOptions[0],
		[permissionOptions, effectivePermissionMode],
	);
	const selectableModels = useMemo(() => {
		const currentModel = llmConfig?.model.trim() || '';
		if (!currentModel || modelOptions.some((option) => option.id === currentModel)) return modelOptions;
		return [{ id: currentModel, display_name: '当前配置' }, ...modelOptions];
	}, [llmConfig?.model, modelOptions]);

	useEffect(() => {
		try {
			window.localStorage.setItem(STORAGE_KEY, JSON.stringify(storeableConversations(conversations)));
		} catch {
			// Local history is a convenience; storage failures must not block chat.
		}
	}, [conversations]);

	const lastMessage = activeConversation?.messages[activeConversation.messages.length - 1];

	useEffect(() => {
		followEndRef.current = true;
		const stage = messageStageRef.current;
		stage?.scrollTo?.({ top: stage.scrollHeight, behavior: 'auto' });
	}, [activeID]);

	useEffect(() => {
		if (!followEndRef.current) return;
		const stage = messageStageRef.current;
		stage?.scrollTo?.({ top: stage.scrollHeight, behavior: 'auto' });
	}, [activeConversation?.messages.length, lastMessage?.content, lastMessage?.reasoning, activityStatus]);

	const handleStageScroll = () => {
		const stage = messageStageRef.current;
		if (!stage) return;
		followEndRef.current = stage.scrollHeight - stage.scrollTop - stage.clientHeight <= 80;
	};

	useEffect(() => {
		if (!sending || sendingStartedAt === null) {
			setElapsedSeconds(0);
			return;
		}
		setElapsedSeconds(Math.max(0, Math.floor((Date.now() - sendingStartedAt) / 1000)));
		const timer = window.setInterval(() => {
			setElapsedSeconds(Math.max(0, Math.floor((Date.now() - sendingStartedAt) / 1000)));
		}, 1000);
		return () => window.clearInterval(timer);
	}, [sending, sendingStartedAt]);

	useEffect(() => {
		const prompt = initialPrompt?.trim();
		if (!prompt) return;
		if (initialAnalysisID) {
			abortRef.current?.abort();
			const conversation = { ...createChatConversation(), analysis_id: initialAnalysisID };
			setConversations((current) => [conversation, ...current]); setActiveID(conversation.id);
		}
		setDraft(prompt);
		window.setTimeout(() => textareaRef.current?.focus(), 0);
		onInitialPromptConsumed?.();
	}, [initialPrompt, initialAnalysisID, onInitialPromptConsumed]);

	useEffect(() => {
		const textarea = textareaRef.current;
		if (!textarea) return;
		textarea.style.height = 'auto';
		textarea.style.height = `${Math.min(textarea.scrollHeight, 160)}px`;
	}, [draft]);

	const loadModel = useCallback(async () => {
		if (!config) {
			setModelState('error');
			setLLMConfig(null);
			setModelOptions([]);
			setModelListState('error');
			setModelListMessage('后端尚未连接，无法获取模型列表');
			return;
		}
		setModelState('loading');
		setModelListState('loading');
		setModelListMessage('正在读取模型列表…');
		setModelSwitchState('idle');
		setModelSwitchMessage('');
		setManualModelEditing(false);
		try {
			const payload = await requestJSON<{ data: AppSettings }>(config, '/api/v1/settings');
			const { agent, llm } = payload.data;
			setAgentRuntime(payload.data.agent_runtime || 'hermes');
			const profiles = payload.data.llm_profiles || [];
			setLLMProfiles(profiles);
			setActiveLLMProfileID(payload.data.active_llm_profile_id || profiles[0]?.id || '');
			const provider = llm.provider || 'openai';
			const model = llm.model || llmProviderDefaultModel(provider);
			const nextLLM = { provider, base_url: llm.base_url, model, api_mode: llm.api_mode };
			const usable = agent.available && agent.configured;
			setLLMConfig(nextLLM);
			setModelState(usable ? 'ready' : agent.available ? 'missing' : 'error');

			try {
				const models = await requestChatModels(config, nextLLM, payload.data.active_llm_profile_id || profiles[0]?.id || '');
				setModelOptions(models.models);
				setModelListState('ready');
				setModelListMessage(`已从模型服务获取 ${models.models.length} 个模型`);
			} catch (error) {
				setModelOptions([]);
				setModelListState('error');
				setModelListMessage(error instanceof Error ? error.message : '获取模型列表失败');
			}
		} catch (error) {
			setModelState('error');
			setLLMConfig(null);
			setModelOptions([]);
			setModelListState('error');
			setModelListMessage(error instanceof Error ? error.message : '模型配置读取失败');
		}
	}, [config]);

	useEffect(() => {
		void loadModel();
	}, [loadModel, refreshKey]);

	useEffect(() => () => {
		abortRef.current?.abort();
		if (modelMessageTimerRef.current !== null) window.clearTimeout(modelMessageTimerRef.current);
	}, []);

	const refreshModels = async () => {
		if (!config || !llmConfig || modelListState === 'loading') return;
		setModelListState('loading');
		setModelListMessage('正在刷新模型列表…');
		try {
			const models = await requestChatModels(config, llmConfig, activeLLMProfileID);
			setModelOptions(models.models);
			setModelListState('ready');
			setModelListMessage(`已从模型服务获取 ${models.models.length} 个模型`);
		} catch (error) {
			setModelListState('error');
			setModelListMessage(error instanceof Error ? error.message : '获取模型列表失败');
		}
	};

	const switchProfile = async (profileID: string) => {
		if (!config || profileID === activeLLMProfileID || sending || modelSwitchState === 'switching') return;
		const profile = llmProfiles.find((item) => item.id === profileID);
		if (!profile) return;
		setModelSwitchState('switching');
		setModelSwitchMessage(`正在切换到 ${profile.name}…`);
		try {
			const payload = await requestJSON<{ data: AppSettings }>(config, '/api/v1/settings', { method: 'PUT', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ active_llm_profile_id: profileID }) });
			const nextProfiles = payload.data.llm_profiles || [];
			const active = nextProfiles.find((item) => item.id === profileID) || profile;
			setLLMProfiles(nextProfiles);
			setActiveLLMProfileID(profileID);
			setLLMConfig({ provider: active.provider, base_url: active.base_url, model: active.model, api_mode: active.api_mode });
			setModelOptions([]);
			setModelListState('loading');
			try { const models = await requestChatModels(config, active, profileID); setModelOptions(models.models); setModelListState('ready'); setModelListMessage(`已从模型服务获取 ${models.models.length} 个模型`); } catch { setModelListState('error'); }
			setConversations((current) => clearAgentSessionIDs(current));
			const usable = payload.data.agent.available && payload.data.agent.configured;
			setModelState(usable ? 'ready' : payload.data.agent.available ? 'missing' : 'error');
			setModelSwitchState('saved');
			setModelSwitchMessage(`已切换为 ${profile.name}，下一条消息生效`);
			window.setTimeout(() => { setModelSwitchState('idle'); setModelSwitchMessage(''); }, 3500);
		} catch (error) { setModelSwitchState('error'); setModelSwitchMessage(error instanceof Error ? error.message : '切换模型配置失败'); }
	};

	const switchModel = async (nextModel: string) => {
		if (!config || !llmConfig || !nextModel || nextModel === llmConfig.model || sending || modelSwitchState === 'switching') return;
		const previous = llmConfig;
		setLLMConfig({ ...llmConfig, model: nextModel });
		setModelSwitchState('switching');
		setModelSwitchMessage(`正在切换到 ${nextModel}…`);
		if (modelMessageTimerRef.current !== null) window.clearTimeout(modelMessageTimerRef.current);
		try {
			const payload = await requestJSON<{ data: AppSettings }>(config, '/api/v1/settings', {
				method: 'PUT',
				headers: { 'Content-Type': 'application/json' },
				body: JSON.stringify({ llm: { provider: llmConfig.provider, base_url: llmConfig.base_url, model: nextModel, api_mode: llmConfig.api_mode } }),
			});
			const { agent, llm } = payload.data;
			setAgentRuntime(payload.data.agent_runtime || 'hermes');
			const savedLLM = { provider: llm.provider, base_url: llm.base_url, model: llm.model, api_mode: llm.api_mode };
			setLLMConfig(savedLLM);
			setConversations((current) => clearAgentSessionIDs(current));
			const usable = agent.available && agent.configured;
			setModelState(usable ? 'ready' : agent.available ? 'missing' : 'error');
			setModelSwitchState('saved');
			setModelSwitchMessage(`已切换为 ${llm.model}，下一条消息生效`);
			modelMessageTimerRef.current = window.setTimeout(() => {
				setModelSwitchState('idle');
				setModelSwitchMessage('');
				modelMessageTimerRef.current = null;
			}, 3500);
		} catch (error) {
			setLLMConfig(previous);
			setModelSwitchState('error');
			setModelSwitchMessage(error instanceof Error ? error.message : '切换模型失败');
		}
	};

	const chooseModel = (nextModel: string) => {
		if (nextModel === manualModelOption) {
			setManualModelDraft(llmConfig?.model || '');
			setManualModelEditing(true);
			return;
		}
		void switchModel(nextModel);
	};

	const applyManualModel = () => {
		const nextModel = manualModelDraft.trim();
		if (!nextModel) return;
		setManualModelEditing(false);
		if (nextModel !== llmConfig?.model) void switchModel(nextModel);
	};

	const upsertConversation = (next: ChatConversation) => {
		setConversations((current) => [next, ...current.filter((conversation) => conversation.id !== next.id)]);
	};

	const newConversation = () => {
		if (activeConversation && activeConversation.messages.length === 0 && !sending) {
			setDraft('');
			window.setTimeout(() => textareaRef.current?.focus(), 0);
			return;
		}
		abortRef.current?.abort();
		setSending(false);
		setPendingMessageID('');
		setDraftPermissionMode('default');
		const next = createChatConversation();
		upsertConversation(next);
		setActiveID(next.id);
		setDraft('');
		window.setTimeout(() => textareaRef.current?.focus(), 0);
	};

	const updatePermissionMode = (nextValue: string) => {
		const mode = effectiveChatPermissionMode(normalizeChatPermissionMode(nextValue), agentRuntime);
		if (!activeConversation) {
			setDraftPermissionMode(mode);
			return;
		}
		setConversations((current) => current.map((conversation) => conversation.id === activeConversation.id
			? { ...conversation, permission_mode: mode }
			: conversation));
	};

	const deleteConversation = (id: string) => {
		if (sending && id === activeID) abortRef.current?.abort();
		setConversations((current) => {
			const next = current.filter((conversation) => conversation.id !== id);
			if (id === activeID) setActiveID(next[0]?.id || '');
			return next;
		});
	};

	const sendMessage = async (event?: FormEvent) => {
		event?.preventDefault();
		const content = draft.trim();
		if (!content || !config || !llmConfig || modelState !== 'ready' || sending) return;

		const now = new Date().toISOString();
		const current = activeConversation || { ...createChatConversation(now), permission_mode: draftPermissionMode };
		let modelKey = "";
		const userMessage: ChatMessage = {
			id: createChatID('message'),
			role: 'user',
			content,
			created_at: now,
		};
		const pendingConversation: ChatConversation = {
			...current,
			title: current.messages.length ? current.title : deriveChatTitle(content),
			messages: [...current.messages, userMessage],
			updated_at: now,
		};
		upsertConversation(pendingConversation);
		setActiveID(pendingConversation.id);
		followEndRef.current = true;
		setDraft('');
		setSending(true);
		setSendingStartedAt(Date.now());
		setActivityTrail([]);
		const assistantID = createChatID('message');
		const assistantMessage: ChatMessage = {
			id: assistantID,
			role: 'assistant',
			content: '',
			created_at: now,
		};
		setPendingMessageID(assistantID);
		setConversations((items) => items.map((conversation) => conversation.id === pendingConversation.id
			? { ...conversation, messages: [...conversation.messages, assistantMessage] }
			: conversation));

		const controller = new AbortController();
		abortRef.current = controller;
		try {
            const { data: latest } = await requestJSON<{data: AppSettings}>(config, '/api/v1/settings');
            if (controller.signal.aborted) throw new DOMException('Aborted', 'AbortError');
            if (!latest.agent.available || !latest.agent.configured) throw new Error(latest.agent.message || '当前引擎不可用');
            const runtime = latest.agent_runtime || 'hermes';
            setAgentRuntime(runtime);
            setLLMConfig(latest.llm);
            setActiveLLMProfileID(latest.active_llm_profile_id);
            modelKey = chatModelKey(latest.llm, latest.active_llm_profile_id, runtime);
            const agentSessionID = resumableAgentSessionID(current, modelKey);
			const permissionMode = effectiveChatPermissionMode(pendingConversation.permission_mode, runtime);
			const responseTimeoutSec = latest.llm.response_timeout_seconds || 180;
			const idleTimeoutMs = Math.min(Math.max(responseTimeoutSec * 1000, 120_000), 360_000);
			const seedMessages = current.messages
				.filter((message) => !message.error)
				.slice(-40)
				.map(({ role, content: messageContent }) => ({ role, content: messageContent }));
			const result = await streamAgentPrompt({
				config,
 configurationID: latest.agent.configuration_id,
				prompt: content,
				analysisID: current.analysis_id,
				agentSessionID,
				permissionMode,
				idleTimeoutMs,
				seedMessages,
				signal: controller.signal,
				module: 'ai-chat',
				onUsage: (usage) => { void requestJSON(config, '/api/v1/settings/token-usage', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ module: 'ai-chat', ...usage, runtime }) }); },
				onStatus: (status) => {
					const text = status.text || (status.kind === 'process' ? '正在执行操作…' : '正在处理…');
					setActivityStatus(text);
					if (status.kind === 'process' || status.kind === 'tool' || status.kind === 'retry') {
						setActivityTrail((prev) => (prev[prev.length - 1] === text ? prev : [...prev.slice(-3), text]));
					}
				},
				onApproval: (approval, respond) => {
					setApprovalQueue((queue) => [...queue.filter((item) => item.id !== approval.requestID), {
						id: approval.requestID,
						description: approval.description,
						command: approval.command,
						respond,
					}]);
					setActivityStatus('等待你的授权后继续');
				},
				onClarify: (request, respond) => {
					setClarifyQueue((queue) => [...queue.filter((item) => item.id !== request.requestID), {
						id: request.requestID,
						request,
						respond,
					}]);
					setClarifyDraft('');
					setActivityStatus('等待你选择后继续');
				},
				onRequestCancel: (requestID) => {
					setApprovalQueue((queue) => queue.filter((item) => item.id !== requestID));
					setClarifyQueue((queue) => queue.filter((item) => item.id !== requestID && !item.id.startsWith(`${requestID}:`)));
				},
				onSession: (agentSessionID) => setConversations((items) => items.map((conversation) => conversation.id === pendingConversation.id
					? { ...conversation, agent_session_id: agentSessionID, agent_model_key: modelKey }
					: conversation)),
				onDelta: (nextContent) => setConversations((items) => items.map((conversation) => conversation.id === pendingConversation.id
					? { ...conversation, messages: conversation.messages.map((message) => message.id === assistantID ? { ...message, content: nextContent } : message) }
					: conversation)),
				onReasoning: (reasoning) => setConversations((items) => items.map((conversation) => conversation.id === pendingConversation.id
					? { ...conversation, messages: conversation.messages.map((message) => message.id === assistantID ? { ...message, reasoning } : message) }
					: conversation)),
			});
			const completedAt = new Date().toISOString();
			setConversations((items) => items.map((conversation) => conversation.id === pendingConversation.id
				? { ...conversation, agent_session_id: result.agentSessionID || conversation.agent_session_id, agent_model_key: modelKey, messages: conversation.messages.map((message) => message.id === assistantID ? { ...message, content: result.content, reasoning: result.reasoning || message.reasoning, created_at: completedAt } : message), updated_at: completedAt }
				: conversation));
			setModelState('ready');
		} catch (error) {
			if ((error as Error)?.name !== 'AbortError') {
				const failedAt = new Date().toISOString();
				setConversations((items) => items.map((conversation) => conversation.id === pendingConversation.id
					? { ...conversation, messages: conversation.messages.map((message) => message.id === assistantID ? { ...message, content: error instanceof Error ? error.message : 'Agent 对话请求失败，请稍后重试。', created_at: failedAt, error: true } : message), updated_at: failedAt }
					: conversation));
			} else {
				setConversations((items) => items.map((conversation) => conversation.id === pendingConversation.id
					? { ...conversation, messages: conversation.messages.filter((message) => message.id !== assistantID || message.content || message.reasoning) }
					: conversation));
			}
		} finally {
			setApprovalQueue([]);
			setClarifyQueue([]);
			setClarifyDraft('');
			setActivityStatus('正在理解问题并组织答案…');
			setActivityTrail([]);
			setSendingStartedAt(null);
			if (abortRef.current === controller) abortRef.current = null;
			setSending(false);
			setPendingMessageID('');
		}
	};

	const respondApproval = (choice: 'once' | 'session' | 'deny') => {
		const currentApproval = approvalQueue[0];
		if (!currentApproval) return;
		currentApproval.respond(choice);
		setApprovalQueue((queue) => queue.filter((item) => item.id !== currentApproval.id));
		setActivityStatus(
			choice === 'deny'
				? '已拒绝操作，等待 AI 返回说明…'
				: choice === 'session'
					? '本次会话已授权，继续执行…'
					: '正在继续执行…',
		);
	};

	const answerClarify = (answer: string) => {
		const currentClarify = clarifyQueue[0];
		if (!currentClarify || !answer.trim()) return;
		currentClarify.respond(answer.trim());
		setClarifyQueue((queue) => queue.filter((item) => item.id !== currentClarify.id));
		setClarifyDraft('');
		setActivityStatus('已收到你的选择，继续执行…');
	};

	const stop = () => {
		abortRef.current?.abort();
		abortRef.current = null;
		setApprovalQueue([]);
		setClarifyQueue([]);
		setClarifyDraft('');
		setActivityTrail([]);
		setSendingStartedAt(null);
		setSending(false);
		setPendingMessageID('');
	};

	const handleComposerKeyDown = (event: KeyboardEvent<HTMLTextAreaElement>) => {
		if (event.key === 'Enter' && !event.shiftKey && !event.nativeEvent.isComposing) {
			event.preventDefault();
			void sendMessage();
		}
	};

	const copyMessage = async (message: ChatMessage) => {
		await navigator.clipboard?.writeText(message.content);
		setCopiedID(message.id);
		window.setTimeout(() => setCopiedID((current) => current === message.id ? '' : current), 1500);
	};

	const toggleRail = () => {
		setRailCollapsed((current) => {
			const next = !current;
			try {
				window.localStorage.setItem(RAIL_COLLAPSED_KEY, next ? '1' : '0');
			} catch {
				// ignore storage errors
			}
			return next;
		});
	};

	return (
		<section className={`ai-chat-workspace${railCollapsed ? ' rail-collapsed' : ''}`} hidden={hidden} style={hidden ? { display: 'none' } : undefined}>
			{!railCollapsed && (
				<>
					<button
						type="button"
						className="ai-rail-backdrop"
						aria-hidden="true"
						tabIndex={-1}
						onClick={toggleRail}
					/>
					<aside className="ai-thread-rail" aria-label="对话记录侧栏">
						<header>
							<div><span>AI WORKSPACE</span><strong>对话记录</strong></div>
							<button type="button" className="ai-rail-icon-btn" onClick={toggleRail} title="收起对话记录" aria-label="收起对话记录"><PanelLeftClose size={16} /></button>
						</header>
						<div className="ai-thread-list" role="region" aria-label="对话列表" tabIndex={0}>
							{conversations.map((conversation) => (
								<div className={`ai-thread-row${conversation.id === activeID ? ' active' : ''}`} key={conversation.id}>
									<button type="button" className="ai-thread-select" aria-current={conversation.id === activeID ? 'true' : undefined} onClick={() => setActiveID(conversation.id)}>
										<PanelLeft size={14} />
										<span><strong>{conversation.title}</strong><small>{conversation.messages.length ? `${conversation.messages.length} 条消息` : '空白对话'} · {formatRelativeTime(conversation.updated_at)}</small></span>
									</button>
									<button type="button" className="ai-thread-delete" aria-label="删除对话" title="删除对话" onClick={() => deleteConversation(conversation.id)}>
										<Trash2 size={13} />
									</button>
								</div>
							))}
							{!conversations.length && <div className="ai-thread-empty"><Bot size={22} /><span>新对话会保存在本机</span></div>}
						</div>
					</aside>
				</>
			)}

			<div className="ai-conversation-panel">
				<header className="ai-conversation-topbar">
					<div className="ai-topbar-left">
						{railCollapsed && (
							<button type="button" className="ai-topbar-btn" onClick={toggleRail} title="展开对话记录" aria-label="展开对话记录">
								<PanelLeftOpen size={15} />
								<span>对话记录{conversations.length > 0 ? ` (${conversations.length})` : ''}</span>
							</button>
						)}
						<strong className="ai-topbar-title">{activeConversation?.title || '新对话'}</strong>
					</div>
					<div className="ai-topbar-right">
						<button type="button" className="ai-topbar-btn primary" onClick={newConversation} title="新建对话">
							<MessageSquarePlus size={15} />
							<span>新对话</span>
						</button>
					</div>
				</header>

				<div ref={messageStageRef} onScroll={handleStageScroll} className={`ai-message-stage ${activeConversation?.messages.length ? 'has-messages' : ''}`} role="region" aria-label="对话内容" tabIndex={0}>
					{!activeConversation?.messages.length ? (
						<div className="ai-welcome">
							<div className="ai-welcome-mark"><Bot size={28} /></div>
							<span>AI RESEARCH COPILOT</span>
							<h2>今天想一起研究什么？</h2>
							<p>使用当前选择的运行引擎与共享模型，围绕目标持续对话、分析证据并形成买方研究结论。</p>
							<div className="ai-starter-grid">{starterPrompts.map((prompt) => <button type="button" key={prompt} onClick={() => { setDraft(prompt); textareaRef.current?.focus(); }}>{prompt}<Send size={14} /></button>)}</div>
						</div>
					) : (
						<div className="ai-message-list">
							{activeConversation.messages.map((message) => {
								const pending = message.id === pendingMessageID;
								if (message.role === 'user') {
									return (
										<article className="ai-message user" key={message.id}>
											<div className="ai-user-bubble">
												<MessageContent content={message.content} markdown={false} />
											</div>
											<div className="ai-user-meta">
												<time>{formatMessageTime(message.created_at)}</time>
												<button type="button" className="ai-copy-message" onClick={() => void copyMessage(message)} title="复制消息">{copiedID === message.id ? <Check size={12} /> : <Copy size={12} />}</button>
											</div>
										</article>
									);
								}
								return (
									<article className={`ai-message assistant ${message.error ? 'error' : ''} ${pending ? 'pending' : ''}`} key={message.id}>
										<div className="ai-message-body">
											<header className="ai-assistant-meta">
												<span className="ai-message-avatar"><Bot size={14} /></span>
												<strong>AI 投研助手</strong>
												<time>{formatMessageTime(message.created_at)}</time>
											</header>
											<AIThinkingPanel content={message.reasoning} pending={pending} />
											{message.content && <MessageContent content={message.content} markdown={!message.error} pending={pending} />}
											{pending && <div className="ai-answering" role="status" aria-live="polite"><span className="ai-answering-bars" aria-hidden="true"><i /><i /><i /><i /></span><strong>{clarifyRequest ? '等待你的选择' : approvalRequest ? '等待授权' : 'AI 正在回答'}{elapsedSeconds > 0 ? ` · ${formatElapsedDuration(elapsedSeconds)}` : ''}</strong><small>{approvalRequest ? (approvalQueue.length > 1 ? `还有 ${approvalQueue.length} 项操作等待确认` : '执行此操作需要你的确认') : activityStatus}</small>{activityTrail.length > 1 && !approvalRequest && !clarifyRequest && <span className="ai-answering-trail">{activityTrail.slice(0, -1).join(' → ')}</span>}</div>}
											{!pending && message.content && (
												<div className="ai-assistant-footer">
													<button type="button" className="ai-copy-message" onClick={() => void copyMessage(message)}>{copiedID === message.id ? <Check size={13} /> : <Copy size={13} />}{copiedID === message.id ? '已复制' : '复制'}</button>
												</div>
											)}
										</div>
									</article>
								);
							})}
						</div>
					)}
				</div>

				<form className="ai-composer-wrap" onSubmit={(event) => void sendMessage(event)}>
					{sending && approvalRequest && <div className="ai-approval-card" role="alert"><strong>AI 请求执行外部操作{approvalQueue.length > 1 ? `（待确认 1 / ${approvalQueue.length}）` : ''}</strong><p>{approvalRequest.description || '该操作可能修改本机文件或运行命令。'}</p>{approvalRequest.command && <code>{approvalRequest.command}</code>}<div><button type="button" onClick={() => respondApproval('once')}>允许一次</button><button type="button" onClick={() => respondApproval('session')}>本次会话允许</button><button type="button" className="deny" onClick={() => respondApproval('deny')}>拒绝</button></div></div>}
					{sending && clarifyRequest && <div className="ai-clarify-card" role="alert"><strong>AI 需要你的选择{clarifyQueue.length > 1 ? `（待回答 1 / ${clarifyQueue.length}）` : ''}</strong><p>{clarifyRequest.request.question}</p>{clarifyRequest.request.choices.length > 0 && <div className="ai-clarify-choices">{clarifyRequest.request.choices.map((choice) => <button type="button" key={choice} onClick={() => answerClarify(choice)}>{choice}</button>)}</div>}<div className="ai-clarify-custom"><input value={clarifyDraft} onChange={(event) => setClarifyDraft(event.target.value)} onKeyDown={(event) => { if (event.key === 'Enter' && !event.nativeEvent.isComposing) { event.preventDefault(); answerClarify(clarifyDraft); } }} placeholder={clarifyRequest.request.choices.length ? '其他想法，直接输入…' : '输入你的回答…'} autoFocus /><button type="button" disabled={!clarifyDraft.trim()} onClick={() => answerClarify(clarifyDraft)}>发送</button></div><small>不回复的话，AI 会在等待约 5 分钟后自行继续。</small></div>}
					<div className={`ai-composer ${sending ? 'sending' : ''}`}>
						<textarea ref={textareaRef} value={draft} onChange={(event) => setDraft(event.target.value)} onKeyDown={handleComposerKeyDown} placeholder={modelState === 'missing' ? '请先配置 Agent 模型后开始对话' : modelState === 'error' ? 'Agent 运行时不可用，请检查安装或设置' : '向 Agent AI 描述任务，Enter 发送，Shift + Enter 换行（如：全面分析翱捷科技）'} disabled={!config || modelState !== 'ready'} rows={1} />
						<div className="ai-composer-bar">
							<div className="ai-conversation-tools">
								<div className={`ai-chat-permission-picker mode-${effectivePermissionMode}`} title={activePermissionOption?.description || '选择当前对话的执行权限'}>
									{effectivePermissionMode === 'full_access' ? <ShieldAlert size={13} /> : effectivePermissionMode === 'workspace_auto' ? <ShieldCheck size={13} /> : effectivePermissionMode === 'read_only' ? <Eye size={13} /> : <Shield size={13} />}
									<select aria-label="选择权限模式" value={effectivePermissionMode} onChange={(event) => updatePermissionMode(event.target.value)} disabled={sending}>
										{permissionOptions.map((option) => <option value={option.value} key={option.value} title={option.description}>{option.label}</option>)}
									</select>
								</div>
								<div className="ai-chat-reasoning-picker">
									<ReasoningControl config={config} refreshKey={JSON.stringify([llmConfig, activeLLMProfileID, refreshKey, modelListState, modelSwitchState === 'switching'])} disabled={sending || modelSwitchState === 'switching'} onSaved={() => setConversations((current) => clearAgentSessionIDs(current))} />
								</div>
								<div className={`ai-chat-model-picker ${modelListState} ${manualModelEditing ? 'manual' : ''}`} title={modelListMessage || '选择当前 AI 对话使用的模型'}>
									{llmProfiles.length > 1 && <select aria-label="选择模型配置" className="ai-chat-profile-select" value={activeLLMProfileID} onChange={(event) => void switchProfile(event.target.value)} disabled={!config || sending || modelSwitchState === 'switching'}>{llmProfiles.map((profile) => <option value={profile.id} key={profile.id}>{profile.name}</option>)}</select>}
									{manualModelEditing ? (
										<>
											<input aria-label="手动输入对话模型" autoFocus value={manualModelDraft} onChange={(event) => setManualModelDraft(event.target.value)} onKeyDown={(event) => { if (event.key === 'Enter') { event.preventDefault(); applyManualModel(); } else if (event.key === 'Escape') setManualModelEditing(false); }} placeholder="输入模型 ID" />
											<button type="button" onClick={applyManualModel} disabled={!manualModelDraft.trim()} title="应用模型"><Check size={13} /></button>
										</>
									) : (
										<>
											<select aria-label="选择对话模型" value={llmConfig?.model || ''} onChange={(event) => chooseModel(event.target.value)} disabled={!config || !llmConfig || sending || modelSwitchState === 'switching' || modelListState === 'loading'}>
												{!selectableModels.length && <option value="">{modelListState === 'loading' ? '读取模型中…' : '暂无可选模型'}</option>}
												{selectableModels.map((option) => <option value={option.id} key={option.id}>{modelOptionLabel(option)}</option>)}
												{llmConfig && <option value={manualModelOption}>手动输入其他模型…</option>}
											</select>
											{modelSwitchState === 'switching' && <LoaderCircle className="spin" size={13} />}
										</>
									)}
								</div>
								<button type="button" className={`ai-chat-model-refresh ${modelListState}`} onClick={() => void refreshModels()} disabled={!config || !llmConfig || sending || modelSwitchState === 'switching' || modelListState === 'loading'} title={modelListState === 'error' ? `模型列表获取失败：${modelListMessage}` : '刷新模型列表'} aria-label="刷新模型列表">{modelListState === 'loading' ? <LoaderCircle className="spin" size={14} /> : <RefreshCw size={14} />}</button>
								<button type="button" className="ai-chat-settings-button" onClick={onOpenSettings} title="Agent 设置" aria-label="Agent 设置"><Settings size={14} /></button>
							</div>
							<div className="ai-composer-submit">
								{sending ? <button type="button" className="stop" onClick={stop} title="停止生成"><Square size={13} />停止</button> : <button type="submit" disabled={!draft.trim() || !config || modelState !== 'ready'} title="发送消息"><Send size={14} />发送</button>}
							</div>
						</div>
					</div>
					{modelSwitchMessage && <p className={`ai-model-switch-notice ${modelSwitchState}`} role="status">{modelSwitchMessage}</p>}
					{modelState !== 'ready' && <button type="button" className="ai-configure-hint" onClick={onOpenSettings}><Settings size={14} />{modelState === 'error' ? 'Agent 运行时不可用，查看系统设置' : '尚未配置 Agent 模型，打开系统设置'}</button>}
				</form>
			</div>
		</section>
	);
}

async function requestChatModels(config: BackendConfig, llm: ChatLLMConfig, profileID = '') {
	const payload = await requestJSON<{ data: LLMModelsResult }>(config, '/api/v1/settings/llm/models', {
		method: 'POST',
		headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify({ provider: llm.provider, base_url: llm.base_url, api_mode: llm.api_mode, profile_id: profileID || undefined }),
	});
	return payload.data;
}

function modelOptionLabel(option: LLMModelOption) {
	if (option.display_name && option.display_name !== option.id) return `${option.display_name} · ${option.id}`;
	return option.id;
}

function formatElapsedDuration(seconds: number) {
	if (seconds < 60) return `${seconds}s`;
	const minutes = Math.floor(seconds / 60);
	const rem = seconds % 60;
	return `${minutes}m ${String(rem).padStart(2, '0')}s`;
}

function formatRelativeTime(value: string) {
	const elapsed = Date.now() - new Date(value).getTime();
	if (elapsed < 60_000) return '刚刚';
	if (elapsed < 3_600_000) return `${Math.floor(elapsed / 60_000)}分钟前`;
	if (elapsed < 86_400_000) return `${Math.floor(elapsed / 3_600_000)}小时前`;
	return new Date(value).toLocaleDateString('zh-CN', { month: '2-digit', day: '2-digit' });
}

function formatMessageTime(value: string) {
	return new Date(value).toLocaleTimeString('zh-CN', { hour: '2-digit', minute: '2-digit' });
}
