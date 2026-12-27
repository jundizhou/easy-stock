export type ChatRole = 'user' | 'assistant';

export type ChatPermissionMode = 'default' | 'read_only' | 'workspace_auto' | 'full_access';

export type ChatPermissionOption = {
	value: ChatPermissionMode;
	label: string;
	description: string;
	danger?: boolean;
};

export type ChatMessage = {
	id: string;
	role: ChatRole;
	content: string;
	reasoning?: string;
	created_at: string;
	error?: boolean;
};

export type ChatConversation = {
	analysis_id?: string;
	id: string;
	title: string;
	permission_mode?: ChatPermissionMode;
	agent_session_id?: string;
	hermes_session_id?: string;
	hermes_model_key?: string;
	agent_model_key?: string;
	messages: ChatMessage[];
	created_at: string;
	updated_at: string;
};

export type ChatModelConfig = {
	provider: string;
	base_url: string;
	model: string;
	api_mode: string;
};

const MAX_STORED_CONVERSATIONS = 30;
const MAX_STORED_MESSAGES = 100;

export function createChatID(prefix = 'chat') {
	const random = globalThis.crypto?.randomUUID?.() || `${Date.now()}-${Math.random().toString(16).slice(2)}`;
	return `${prefix}-${random}`;
}

const VALID_PERMISSION_MODES: ReadonlySet<ChatPermissionMode> = new Set([
	'default',
	'read_only',
	'workspace_auto',
	'full_access',
]);

export function isChatPermissionMode(value: unknown): value is ChatPermissionMode {
	return typeof value === 'string' && VALID_PERMISSION_MODES.has(value as ChatPermissionMode);
}

export function normalizeChatPermissionMode(value: unknown): ChatPermissionMode {
	return isChatPermissionMode(value) ? value : 'default';
}

export function effectiveChatPermissionMode(mode: ChatPermissionMode | undefined, runtime = 'hermes'): ChatPermissionMode {
	const normalized = normalizeChatPermissionMode(mode);
	if (runtime === 'codex') return normalized;
	// Hermes does not provide an OS-level directory sandbox; never silently
	// escalate workspace_auto into full_access when switching runtimes.
	return normalized === 'full_access' ? 'full_access' : 'default';
}

export function chatPermissionOptions(runtime = 'hermes'): ChatPermissionOption[] {
	if (runtime === 'codex') {
		return [
			{
				value: 'default',
				label: '默认审批',
				description: '工作区可写，执行命令与修改文件前按需弹窗确认',
			},
			{
				value: 'workspace_auto',
				label: '工作区自动',
				description: '工作区内免确认自动执行，超出工作区仍受沙箱限制',
			},
			{
				value: 'full_access',
				label: '完全允许',
				description: '免审批且放开沙箱限制（支持联网与跨目录），请谨慎使用',
				danger: true,
			},
			{
				value: 'read_only',
				label: '只读模式',
				description: '只读沙箱，仅分析与查阅资料，不修改本机文件',
			},
		];
	}
	return [
		{
			value: 'default',
			label: '默认审批',
			description: '执行高危命令或脚本前弹窗确认',
		},
		{
			value: 'full_access',
			label: '完全允许',
			description: '当前会话免审批执行命令与工具（保留内置高危底线），请谨慎使用',
			danger: true,
		},
	];
}

export function createChatConversation(now = new Date().toISOString()): ChatConversation {
	return {
		id: createChatID('conversation'),
		title: '新对话',
		permission_mode: 'default',
		messages: [],
		created_at: now,
		updated_at: now,
	};
}

export function deriveChatTitle(content: string) {
	const normalized = content.replace(/\s+/g, ' ').trim();
	if (!normalized) return '新对话';
	const runes = Array.from(normalized);
	return runes.length > 24 ? `${runes.slice(0, 24).join('')}…` : normalized;
}

export function parseStoredConversations(raw: string | null): ChatConversation[] {
	if (!raw) return [];
	try {
		const parsed: unknown = JSON.parse(raw);
		if (!Array.isArray(parsed)) return [];
		return parsed
			.filter(isConversation)
			.map((conversation) => {
                const { hermes_session_id, hermes_model_key, ...current } = conversation;
                let legacyKey: string | undefined;
                if (hermes_model_key) {
                    try { legacyKey = JSON.stringify({ ...JSON.parse(hermes_model_key), runtime: 'hermes' }); } catch { /* Unrecognized bindings are reseeded from visible history. */ }
                }
                return { ...current,
                    ...(isChatPermissionMode(current.permission_mode) ? { permission_mode: current.permission_mode } : { permission_mode: undefined }),
                    agent_session_id: current.agent_session_id || hermes_session_id,
                    agent_model_key: current.agent_model_key || legacyKey,
                    messages: current.messages.slice(-MAX_STORED_MESSAGES) };
            })
			.sort((a, b) => b.updated_at.localeCompare(a.updated_at))
			.slice(0, MAX_STORED_CONVERSATIONS);
	} catch {
		return [];
	}
}

export function storeableConversations(conversations: ChatConversation[]) {
	return conversations
		.map((conversation) => ({ ...conversation, messages: conversation.messages.slice(-MAX_STORED_MESSAGES) }))
		.sort((a, b) => b.updated_at.localeCompare(a.updated_at))
		.slice(0, MAX_STORED_CONVERSATIONS);
}

export function chatModelKey(config: ChatModelConfig, profileID = '', runtime = 'hermes') {
	return JSON.stringify({
		profile_id: profileID.trim(),
		runtime,
		provider: config.provider.trim().toLowerCase(),
		base_url: config.base_url.trim().replace(/\/+$/, ''),
		model: config.model.trim(),
		api_mode: config.api_mode.trim().toLowerCase(),
	});
}

export function resumableAgentSessionID(conversation: ChatConversation, modelKey: string) {
	try {
        const previous = JSON.parse(conversation.agent_model_key || '{}');
        const current = JSON.parse(modelKey);
        return Object.keys(current).every((key) => previous[key] === current[key]) ? conversation.agent_session_id : undefined;
    } catch { return undefined; }
}

export function clearAgentSessionIDs(conversations: ChatConversation[]): ChatConversation[] {
	return conversations.map((conversation) => {
		if (!conversation.agent_session_id && !conversation.agent_model_key) return conversation;
		const { agent_session_id: _agentSessionID, agent_model_key: _agentModelKey, ...next } = conversation;
		return next;
	});
}

function isConversation(value: unknown): value is ChatConversation {
	if (!value || typeof value !== 'object') return false;
	const item = value as Partial<ChatConversation>;
	return typeof item.id === 'string'
		&& (item.analysis_id === undefined || typeof item.analysis_id === 'string')
		&& typeof item.title === 'string'
		&& typeof item.created_at === 'string'
		&& typeof item.updated_at === 'string'
		&& (item.permission_mode === undefined || typeof item.permission_mode === 'string')
		&& (item.agent_session_id === undefined || typeof item.agent_session_id === 'string')
		&& (item.agent_model_key === undefined || typeof item.agent_model_key === 'string')
		&& Array.isArray(item.messages)
		&& item.messages.every(isMessage);
}

function isMessage(value: unknown): value is ChatMessage {
	if (!value || typeof value !== 'object') return false;
	const item = value as Partial<ChatMessage>;
	return typeof item.id === 'string'
		&& (item.role === 'user' || item.role === 'assistant')
		&& typeof item.content === 'string'
		&& (item.reasoning === undefined || typeof item.reasoning === 'string')
		&& typeof item.created_at === 'string'
		&& (item.error === undefined || typeof item.error === 'boolean');
}
