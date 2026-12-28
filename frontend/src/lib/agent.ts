import type { BackendConfig } from './backend';
import type { ChatPermissionMode } from './chat';
import { logRuntimeEvent, runtimeErrorDetails } from './runtime-log';

export type AgentStreamResult = {
	content: string;
	reasoning?: string;
	agentSessionID: string;
};

export type AgentUsage = {
	prompt_tokens: number;
	completion_tokens: number;
	total_tokens: number;
	model: string;
};

export type AgentClarifyRequest = {
	question: string;
	choices: string[];
	requestID: string;
};

type AgentBatchClarifyQuestion = {
	qid: string;
	question: string;
	choices?: string[];
	multi_select?: boolean;
};

export type AgentApprovalRequest = {
	requestID: string;
	patternKey?: string;
	description?: string;
	command?: string;
};

export type AgentStreamRequest = {
	config: BackendConfig;
	prompt: string;
 configurationID?: string;
	analysisID?: string;
	agentSessionID?: string;
	permissionMode?: ChatPermissionMode;
	idleTimeoutMs?: number;
	seedMessages?: Array<{ role: 'user' | 'assistant'; content: string }>;
	onDelta?: (content: string) => void;
	onReasoning?: (content: string) => void;
	onSession?: (sessionID: string) => void;
	onStatus?: (status: { kind: string; text?: string }) => void;
	module?: string;
	onUsage?: (usage: AgentUsage) => void;
	onApproval?: (approval: AgentApprovalRequest, respond: (choice: 'once' | 'session' | 'deny') => void) => void;
	onClarify?: (request: AgentClarifyRequest, respond: (answer: string) => void) => void;
	onRequestCancel?: (requestID: string) => void;
	signal?: AbortSignal;
};

type RPCFrame = {
	id?: string | number;
	method?: string;
	params?: Record<string, unknown>;
	result?: Record<string, unknown>;
	error?: { code?: number; message?: string };
};

const HANDSHAKE_TIMEOUT_MS = 20_000;
const DEFAULT_IDLE_TIMEOUT_MS = 180_000;
const HERMES_KAOMOJI_SPINNER_RE = /^[^a-zA-Z0-9\u4e00-\u9fff]+\s+(?:pondering|contemplating|musing|cogitating|ruminating|deliberating|mulling|reflecting|processing|reasoning|analyzing|computing|synthesizing|formulating|brainstorming)\.{0,3}$/i;

export function buildAgentWebSocketURL(config: BackendConfig, configurationID?: string) {
	const url = new URL('/api/v1/ai/ws', config.backendUrl);
	url.protocol = url.protocol === 'https:' ? 'wss:' : 'ws:';
	if (config.token) url.searchParams.set('token', config.token);
	if (configurationID) url.searchParams.set('configuration_id', configurationID);
	return url.toString();
}

export function streamAgentPrompt(request: AgentStreamRequest): Promise<AgentStreamResult> {
	return new Promise((resolve, reject) => {
		let socket: WebSocket;
		let settled = false;
		let ready = false;
		let setupRequestID = '';
		let setupMethod: 'session.create' | 'session.resume' = request.agentSessionID ? 'session.resume' : 'session.create';
		let submitRequestID = '';
		let liveSessionID = '';
		let storedSessionID = request.agentSessionID || '';
		let nextID = 1;
		let streamed = '';
		const reasoningBlocks: string[] = [];
		let nextReasoningBlock = true;
		let timeout: ReturnType<typeof setTimeout> | undefined;
		let idleTimer: ReturnType<typeof setTimeout> | undefined;
		let turnSubmitted = false;
		const idleTimeoutMs = typeof request.idleTimeoutMs === 'number' && request.idleTimeoutMs > 0
			? request.idleTimeoutMs
			: DEFAULT_IDLE_TIMEOUT_MS;
		const pendingUserRequests = new Set<string>();
		let batchClarify: { frameID: string | number; requestKey: string; questions: AgentBatchClarifyQuestion[]; answers: Record<string, string>; index: number } | undefined;

		const clearIdleTimer = () => {
			if (idleTimer) {
				clearTimeout(idleTimer);
				idleTimer = undefined;
			}
		};
		const armIdleWatchdog = () => {
			clearIdleTimer();
			if (!turnSubmitted || settled || pendingUserRequests.size > 0) return;
			idleTimer = setTimeout(() => {
				if (settled) return;
				if (socket.readyState === WebSocket.OPEN && liveSessionID) {
					send('session.interrupt', { session_id: liveSessionID });
				}
				const seconds = Math.max(1, Math.round(idleTimeoutMs / 1000));
				finish(new Error(`Agent 长时间无响应（已超过 ${seconds} 秒无进展），已自动中止，请重试或切换权限模式。`));
			}, idleTimeoutMs);
		};
		const trackUserRequest = (requestKey: string) => {
			pendingUserRequests.add(requestKey);
			clearIdleTimer();
		};
		const settleUserRequest = (requestKey: string) => {
			if (!pendingUserRequests.delete(requestKey)) return false;
			if (pendingUserRequests.size === 0) armIdleWatchdog();
			return true;
		};
		const cleanup = () => {
			if (timeout) clearTimeout(timeout);
			clearIdleTimer();
			request.signal?.removeEventListener('abort', abort);
		};
		const finish = (error?: unknown, content = '') => {
			if (settled) return;
			settled = true;
			cleanup();
			if (socket.readyState === WebSocket.OPEN || socket.readyState === WebSocket.CONNECTING) socket.close();
			if (error) {
				if (!(error instanceof Error) || error.name !== 'AbortError') {
					logRuntimeEvent('error', 'ai-chat', { event: 'websocket_failure', error: runtimeErrorDetails(error) });
				}
				reject(error);
			}
			else resolve({ content, agentSessionID: storedSessionID, ...(reasoningBlocks.length ? { reasoning: reasoningBlocks.join('\n\n') } : {}) });
		};
		const armTimeout = (message: string) => {
			if (timeout) clearTimeout(timeout);
			timeout = setTimeout(() => finish(new Error(message)), HANDSHAKE_TIMEOUT_MS);
		};
		const send = (method: string, params: Record<string, unknown>) => {
			const id = `agent-${nextID++}`;
			socket.send(JSON.stringify({ jsonrpc: '2.0', id, method, params }));
			return id;
		};
		const updateReasoning = (text: string, complete = false) => {
			if (!text) return;
			const last = reasoningBlocks.length - 1;
			const current = reasoningBlocks[last] || '';
			if (complete) {
				// message.complete contains only the LAST model round's reasoning.
				// Reconcile its snapshot without duplicating streamed text or losing earlier rounds.
				const snapshot = text.trim();
				if (!snapshot || current.trim().startsWith(snapshot)) return;
				if (current && snapshot.startsWith(current.trim())) reasoningBlocks[last] = text;
				else reasoningBlocks.push(text);
			} else if (nextReasoningBlock || last < 0) {
				reasoningBlocks.push(text);
			} else {
				reasoningBlocks[last] += text;
			}
			nextReasoningBlock = false;
			request.onReasoning?.(reasoningBlocks.join('\n\n'));
		};
		const respondApproval = (sessionID: string, choice: 'once' | 'session' | 'deny') => {
			if (socket.readyState !== WebSocket.OPEN) return;
			send('approval.respond', { session_id: sessionID, choice: choice === 'once' ? 'once' : choice });
		};
		const respondClarify = (requestID: string, answer: string) => {
			if (socket.readyState !== WebSocket.OPEN) return;
			send('clarify.respond', { request_id: requestID, answer });
		};
		const respondServerRequest = (requestID: string | number, result: Record<string, unknown>) => {
			if (socket.readyState !== WebSocket.OPEN) return;
			socket.send(JSON.stringify({ jsonrpc: '2.0', id: requestID, result }));
		};
		const respondServerRequestError = (requestID: string | number, code: number, message: string) => {
			if (socket.readyState !== WebSocket.OPEN) return;
			socket.send(JSON.stringify({ jsonrpc: '2.0', id: requestID, error: { code, message } }));
		};
		const presentBatchClarifyQuestion = () => {
			if (!batchClarify) return;
			const question = batchClarify.questions[batchClarify.index];
			if (!question) {
				settleUserRequest(batchClarify.requestKey);
				respondServerRequest(batchClarify.frameID, { answers: batchClarify.answers });
				batchClarify = undefined;
				return;
			}
			const frameID = batchClarify.frameID;
			const requestKey = batchClarify.requestKey;
			request.onClarify?.({
				question: question.question,
				choices: question.choices || [],
				requestID: `${requestKey}:${question.qid}`,
			}, (answer) => {
				if (!batchClarify || batchClarify.frameID !== frameID) return;
				batchClarify.answers[question.qid] = answer;
				batchClarify.index += 1;
				presentBatchClarifyQuestion();
			});
		};
		const submitPrompt = () => {
			turnSubmitted = true;
			submitRequestID = send('prompt.submit', { session_id: liveSessionID, text: request.prompt, ...(request.analysisID ? { analysis_id: request.analysisID } : {}) });
			armIdleWatchdog();
		};
		const setupSession = (method = setupMethod) => {
			setupMethod = method;
			const permissionParams = request.permissionMode ? { permission_mode: request.permissionMode } : {};
			setupRequestID = method === 'session.resume'
				? send(method, { session_id: request.agentSessionID, ...permissionParams })
				: send(method, {
					...(request.seedMessages?.length ? { messages: request.seedMessages } : {}),
					...permissionParams,
				});
			armTimeout(method === 'session.resume' ? '恢复 Agent 对话超时' : '创建 Agent 对话超时');
		};
		function abort() {
			if (socket.readyState === WebSocket.OPEN && liveSessionID) {
				send('session.interrupt', { session_id: liveSessionID });
			}
			const error = new Error('AI 对话已停止');
			error.name = 'AbortError';
			finish(error);
		}

		try {
			socket = new WebSocket(buildAgentWebSocketURL(request.config, request.configurationID));
		} catch (error) {
			logRuntimeEvent('error', 'ai-chat', { event: 'websocket_open_failure', error: runtimeErrorDetails(error) });
			reject(error);
			return;
		}
		request.signal?.addEventListener('abort', abort, { once: true });
		if (request.signal?.aborted) {
			abort();
			return;
		}
		armTimeout('连接 Agent 运行时超时');

		socket.onmessage = (event) => {
			if (settled) return;
			let frame: RPCFrame;
			try {
				frame = JSON.parse(String(event.data)) as RPCFrame;
			} catch {
				return;
			}
			const type = eventType(frame);
			if (type === 'gateway.ready' && !ready) {
				ready = true;
				setupSession();
				return;
			}
			if (frame.id === setupRequestID) {
				if (frame.error) {
					if (setupMethod === 'session.resume' && frame.error.code === 4007) {
						setupSession('session.create');
						return;
					}
					finish(new Error(frame.error.message || 'Agent 会话初始化失败'));
					return;
				}
				liveSessionID = stringValue(frame.result?.session_id);
				storedSessionID = stringValue(frame.result?.stored_session_id)
					|| stringValue(frame.result?.resumed)
					|| storedSessionID
					|| liveSessionID;
				if (!liveSessionID) {
					finish(new Error('Agent 未返回会话 ID'));
					return;
				}
				if (timeout) clearTimeout(timeout);
				request.onSession?.(storedSessionID);
				submitPrompt();
				return;
			}
			if (frame.id === submitRequestID && frame.error) {
				finish(new Error(frame.error.message || 'Agent 提交提示词失败'));
				return;
			}
			if (frame.method === 'approval' && hasRPCID(frame.id)) {
				const frameID = frame.id;
				const requestKey = String(frameID);
				const params = frame.params || {};
				trackUserRequest(requestKey);
				request.onApproval?.({
					requestID: requestKey,
					patternKey: stringValue(params.pattern_key),
					description: formatApprovalDescription(params),
					command: stringValue(params.command),
				}, (choice) => {
					if (!settleUserRequest(requestKey)) return;
					respondServerRequest(frameID, { choice });
				});
				return;
			}
			if (frame.method === 'clarify' && hasRPCID(frame.id)) {
				const frameID = frame.id;
				const requestKey = String(frameID);
				const params = frame.params || {};
				const questions = Array.isArray(params.questions)
					? params.questions.filter((item): item is AgentBatchClarifyQuestion => Boolean(item && typeof item === 'object' && stringValue((item as Record<string, unknown>).qid)))
					: [];
				trackUserRequest(requestKey);
				if (questions.length > 0) {
					batchClarify = { frameID, requestKey, questions, answers: {}, index: 0 };
					presentBatchClarifyQuestion();
				} else {
					const choices = Array.isArray(params.choices) ? params.choices.map((choice) => stringValue(choice)).filter(Boolean) : [];
					request.onClarify?.({ question: stringValue(params.question), choices, requestID: requestKey }, (answer) => {
						if (!settleUserRequest(requestKey)) return;
						respondServerRequest(frameID, { answer });
					});
				}
				return;
			}
			// Fail fast on unsupported server->client JSON-RPC requests (e.g. Hermes 1.0.8
			// secret/sudo/setup_beat/vault/preview/tour prompts) instead of blocking 45-300s.
			if (frame.method && frame.method !== 'event' && hasRPCID(frame.id)) {
				respondServerRequestError(frame.id, -32601, '当前对话界面不支持此交互请求');
				return;
			}
			if (type === 'request.cancel') {
				const cancelledID = eventText(frame, 'id');
				if (cancelledID) {
					settleUserRequest(cancelledID);
					if (batchClarify && batchClarify.requestKey === cancelledID) {
						batchClarify = undefined;
					}
					request.onRequestCancel?.(cancelledID);
				}
				return;
			}
			if (type === 'reasoning.delta') {
				armIdleWatchdog();
				updateReasoning(eventText(frame, 'text') || eventText(frame, 'delta'));
				request.onStatus?.({ kind: 'reasoning', text: '正在思考…' });
				return;
			}
			if (type === 'thinking.delta' || type === 'reasoning.available') {
				armIdleWatchdog();
				// Agent 0.21 uses thinking.delta for spinner/wait notices and
				// reasoning.available for assistant-text previews, not reasoning tokens.
				const rawText = eventText(frame, 'text');
				const normalizedText = !rawText
					? '等待模型回复…'
					: HERMES_KAOMOJI_SPINNER_RE.test(rawText.trim())
						? '模型正在深度思考…'
						: rawText;
				request.onStatus?.({ kind: 'process', text: normalizedText });
				return;
			}
			if (type === 'tool.start' || type === 'tool.complete') {
				armIdleWatchdog();
				nextReasoningBlock = true;
				const toolName = eventText(frame, 'name');
				const toolContext = eventText(frame, 'context');
				request.onStatus?.({
					kind: 'process',
					text: type === 'tool.start'
						? formatToolStartStatus(toolName, toolContext)
						: toolName ? `${toolName} 调用完成，继续处理…` : '工具调用完成，继续处理…',
				});
				return;
			}
			if (type === 'tool.progress' || type === 'tool.generating') {
				armIdleWatchdog();
				const detail = eventText(frame, 'preview') || eventText(frame, 'text');
				const toolName = eventText(frame, 'name');
				request.onStatus?.({
					kind: 'process',
					text: detail || (toolName ? `正在准备调用 ${toolName}…` : '正在处理工具…'),
				});
				return;
			}
			if (type === 'message.start' || type === 'session.usage') {
				armIdleWatchdog();
				return;
			}
			if (type === 'message.delta') {
				armIdleWatchdog();
				nextReasoningBlock = true;
				streamed += eventText(frame, 'delta') || eventText(frame, 'text');
				request.onDelta?.(streamed);
				request.onStatus?.({ kind: 'answer', text: '正在生成回复…' });
				return;
			}
			if (type === 'approval.request') {
				const params = frame.params || {};
				const payload = (params.payload && typeof params.payload === 'object' ? params.payload : {}) as Record<string, unknown>;
				const sessionID = stringValue(params.session_id) || liveSessionID;
				const requestKey = stringValue(payload.request_id) || `approval-${nextID++}`;
				trackUserRequest(requestKey);
				request.onApproval?.({
					requestID: requestKey,
					patternKey: stringValue(payload.pattern_key),
					description: formatApprovalDescription(payload),
					command: stringValue(payload.command),
				}, (choice) => {
					if (!settleUserRequest(requestKey)) return;
					respondApproval(sessionID, choice);
				});
				return;
			}
			if (type === 'clarify.request') {
				const payload = (frame.params?.payload && typeof frame.params.payload === 'object' ? frame.params.payload : {}) as Record<string, unknown>;
				const requestID = stringValue(payload.request_id);
				if (!requestID) return;
				const choices = Array.isArray(payload.choices)
					? payload.choices.map((choice) => stringValue(choice)).filter(Boolean)
					: [];
				trackUserRequest(requestID);
				request.onClarify?.({ question: stringValue(payload.question), choices, requestID }, (answer) => {
					if (!settleUserRequest(requestID)) return;
					respondClarify(requestID, answer);
				});
				return;
			}
			if (type === 'status.update') {
				armIdleWatchdog();
				const payload = (frame.params?.payload && typeof frame.params.payload === 'object' ? frame.params.payload : frame.params) as Record<string, unknown>;
				request.onStatus?.({ kind: stringValue(payload.kind) || 'status', text: stringValue(payload.text) });
				return;
			}
			if (type === 'message.complete') {
				updateReasoning(eventText(frame, 'reasoning'), true);
				const rawUsage = (frame.params?.payload && typeof frame.params.payload === 'object' ? frame.params.payload : frame.params) as Record<string, unknown>;
				const usage = (rawUsage.usage && typeof rawUsage.usage === 'object' ? rawUsage.usage : rawUsage) as Record<string, unknown>;
				const prompt_tokens = firstPositiveNumber(usage.prompt_tokens, usage.input_tokens, usage.input, usage.prompt);
				const completion_tokens = firstPositiveNumber(usage.completion_tokens, usage.output_tokens, usage.output, usage.completion);
				const total_tokens = firstPositiveNumber(usage.total_tokens, usage.total) || (prompt_tokens + completion_tokens);
				if (total_tokens > 0) request.onUsage?.({ prompt_tokens, completion_tokens, total_tokens, model: stringValue(usage.model) });
				const status = eventText(frame, 'status');
				const content = (eventText(frame, 'content') || eventText(frame, 'text') || streamed).trim();
				if (status === 'error' || status === 'failed') {
					finish(new Error(content || eventText(frame, 'error').trim() || 'Agent 执行失败'));
					return;
				}
				if (!content) {
					finish(new Error('Agent 没有返回有效内容'));
					return;
				}
				request.onDelta?.(content);
				finish(undefined, content);
				return;
			}
			if (type === 'error' || type === 'gateway.error' || type === 'message.error' || type === 'session.error' || type === 'run.error') {
				finish(new Error(eventText(frame, 'message') || 'Agent 执行失败'));
			}
		};
		socket.onerror = () => finish(new Error('无法连接 Agent 对话运行时，请检查桌面运行时和模型设置。'));
		socket.onclose = () => {
			if (!settled) finish(new Error('Agent 对话连接已断开'));
		};
	});
}

function eventType(frame: RPCFrame) {
	if (frame.method === 'event') return stringValue(frame.params?.type);
	return frame.method || '';
}

function eventText(frame: RPCFrame, key: string) {
	const direct = stringValue(frame.params?.[key]);
	if (direct) return direct;
	const payload = frame.params?.payload;
	if (!payload || typeof payload !== 'object') return '';
	return stringValue((payload as Record<string, unknown>)[key]);
}

function hasRPCID(value: unknown): value is string | number {
	return (typeof value === 'string' && value.length > 0) || (typeof value === 'number' && Number.isFinite(value));
}

function formatApprovalDescription(params: Record<string, unknown>) {
	const direct = stringValue(params.description).trim();
	if (direct) return direct;
	const parts: string[] = [];
	const kind = stringValue(params.kind);
	if (kind === 'access' && stringValue(params.path)) {
		parts.push(`请求访问目录：${stringValue(params.path)}`);
	} else if (kind === 'network' && stringValue(params.host)) {
		parts.push(`请求联网访问：${stringValue(params.host)}`);
	} else if (stringValue(params.tool_name)) {
		parts.push(`请求执行工具：${stringValue(params.tool_name)}`);
	}
	const risk = stringValue(params.risk).trim();
	if (risk) parts.push(risk);
	return parts.join('\n');
}

function formatToolStartStatus(name: string, context: string) {
	const cleanContext = context.replace(/\s+/g, ' ').trim();
	const compact = cleanContext.length > 56 ? `${cleanContext.slice(0, 56)}…` : cleanContext;
	if (!name) return compact ? `正在调用工具：${compact}` : '正在调用工具…';
	if (name === 'web_search') return compact ? `正在联网检索：${compact}` : '正在调用 web_search…';
	if (name === 'execute_code') return compact ? `正在运行脚本：${compact}` : '正在调用 execute_code…';
	if (name === 'terminal') return compact ? `正在执行命令：${compact}` : '正在调用 terminal…';
	return compact ? `正在调用 ${name}：${compact}` : `正在调用 ${name}…`;
}

function stringValue(value: unknown) {
	return typeof value === 'string' ? value : '';
}

function firstPositiveNumber(...values: unknown[]) {
	for (const value of values) {
		const parsed = Number(value);
		if (Number.isFinite(parsed) && parsed > 0) return parsed;
	}
	return 0;
}
