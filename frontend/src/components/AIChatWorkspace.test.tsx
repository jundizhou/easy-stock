// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { AIChatWorkspace } from './AIChatWorkspace';

const mockStreamAgentPrompt = vi.fn();
vi.mock('../lib/agent', () => ({
	streamAgentPrompt: (...args: unknown[]) => mockStreamAgentPrompt(...args),
}));

vi.mock('./ReasoningControl', () => ({
	ReasoningControl: () => <div data-testid="reasoning-control" />,
}));

function stubSettingsResponse(runtime: 'codex' | 'hermes') {
	const settings = {
		data: {
			agent_runtime: runtime,
			agent: { available: true, configured: true, configuration_id: 'cfg-1', runtime },
			llm: { provider: 'openai', base_url: 'https://example.com/v1', model: 'gpt-5', api_mode: 'responses' },
			llm_profiles: [],
			active_llm_profile_id: '',
		},
	};
	return vi.fn(async (input: RequestInfo | URL) => {
		const url = String(input);
		if (url.endsWith('/api/v1/settings/llm/models')) {
			return new Response(JSON.stringify({ data: { models: [{ id: 'gpt-5', display_name: 'GPT-5' }] } }), { status: 200 });
		}
		return new Response(JSON.stringify(settings), { status: 200 });
	});
}

describe('AIChatWorkspace tab persistence', () => {
	afterEach(() => {
		cleanup();
		window.localStorage.clear();
		mockStreamAgentPrompt.mockReset();
		vi.unstubAllGlobals();
	});

	it('hides visually without unmounting when hidden prop toggles', () => {
		const { container, rerender } = render(
			<AIChatWorkspace config={null} refreshKey={0} hidden={false} onOpenSettings={() => {}} />,
		);
		const section = container.querySelector('section.ai-chat-workspace') as HTMLElement | null;
		expect(section).not.toBeNull();
		expect(section?.hidden).toBe(false);
		expect(section?.style.display).toBe('');

		rerender(
			<AIChatWorkspace config={null} refreshKey={0} hidden={true} onOpenSettings={() => {}} />,
		);
		const sameSection = container.querySelector('section.ai-chat-workspace') as HTMLElement | null;
		expect(sameSection).toBe(section);
		expect(sameSection?.hidden).toBe(true);
		expect(sameSection?.style.display).toBe('none');
	});

	it('renders Codex permission presets without warning banner, forwards permissionMode, and resets new chats to default', async () => {
		vi.stubGlobal('fetch', stubSettingsResponse('codex'));
		mockStreamAgentPrompt.mockResolvedValue({ content: '已完成', agentSessionID: 'codex:1' });

		const { container } = render(
			<AIChatWorkspace
				config={{ backendUrl: 'http://127.0.0.1:20001', token: 'tok' }}
				refreshKey={0}
				onOpenSettings={() => {}}
			/>,
		);

		const select = (await screen.findByLabelText('选择权限模式')) as HTMLSelectElement;
		await waitFor(() => {
			expect(Array.from(select.options).map((o) => o.value)).toEqual(['default', 'workspace_auto', 'full_access', 'read_only']);
		});
		expect(select.value).toBe('default');
		expect(container.querySelector('.ai-permission-warning')).toBeNull();

		fireEvent.change(select, { target: { value: 'full_access' } });
		expect(select.value).toBe('full_access');
		expect(container.querySelector('.ai-chat-permission-picker.mode-full_access')).not.toBeNull();
		expect(container.querySelector('.ai-permission-warning')).toBeNull();
		expect(screen.queryByText(/当前对话已启用「完全允许」/)).toBeNull();

		const textarea = screen.getByPlaceholderText(/向 Agent AI 描述任务/);
		fireEvent.change(textarea, { target: { value: '检查项目状态' } });
		fireEvent.click(screen.getByTitle('发送消息'));

		await waitFor(() => {
			expect(mockStreamAgentPrompt).toHaveBeenCalledTimes(1);
		});
		expect(mockStreamAgentPrompt.mock.calls[0][0]).toMatchObject({
			prompt: '检查项目状态',
			permissionMode: 'full_access',
		});

		// New conversation resets to safe default approval mode.
		fireEvent.click(screen.getByTitle('新建对话'));
		await waitFor(() => {
			expect(select.value).toBe('default');
		});
		expect(container.querySelector('.ai-permission-warning')).toBeNull();
	});

	it('renders only Hermes-supported permission presets without exposing fake sandbox modes or warning banner', async () => {
		vi.stubGlobal('fetch', stubSettingsResponse('hermes'));

		const { container } = render(
			<AIChatWorkspace
				config={{ backendUrl: 'http://127.0.0.1:20001', token: 'tok' }}
				refreshKey={0}
				onOpenSettings={() => {}}
			/>,
		);

		const select = (await screen.findByLabelText('选择权限模式')) as HTMLSelectElement;
		await waitFor(() => {
			expect(Array.from(select.options).map((o) => o.value)).toEqual(['default', 'full_access']);
		});
		fireEvent.change(select, { target: { value: 'full_access' } });
		expect(select.value).toBe('full_access');
		expect(container.querySelector('.ai-chat-permission-picker.mode-full_access')).not.toBeNull();
		expect(container.querySelector('.ai-permission-warning')).toBeNull();
		expect(screen.queryByText(/当前对话已启用「完全允许」/)).toBeNull();
	});

	it('queues parallel approvals without overwriting earlier requests and removes cancelled cards', async () => {
		vi.stubGlobal('fetch', stubSettingsResponse('codex'));
		const responses: Array<{ id: string; choice: string }> = [];
		let resolveTurn!: (value: { content: string; agentSessionID: string }) => void;
		let capturedCallbacks: {
			onApproval?: (req: { requestID: string; description?: string; command?: string }, respond: (c: 'once' | 'session' | 'deny') => void) => void;
			onRequestCancel?: (id: string) => void;
		} = {};
		mockStreamAgentPrompt.mockImplementation((req: typeof capturedCallbacks) => {
			capturedCallbacks = req;
			return new Promise((resolve) => { resolveTurn = resolve; });
		});

		render(
			<AIChatWorkspace
				config={{ backendUrl: 'http://127.0.0.1:20001', token: 'tok' }}
				refreshKey={0}
				onOpenSettings={() => {}}
			/>,
		);

		const textarea = await screen.findByPlaceholderText(/向 Agent AI 描述任务/);
		await waitFor(() => expect((textarea as HTMLTextAreaElement).disabled).toBe(false));
		fireEvent.change(textarea, { target: { value: '分析 688220' } });
		fireEvent.click(screen.getByTitle('发送消息'));
		await waitFor(() => expect(mockStreamAgentPrompt).toHaveBeenCalledTimes(1));

		// Trigger 3 concurrent approval requests.
		capturedCallbacks.onApproval?.({ requestID: 'req-1', description: '查询行情', command: 'curl quote' }, (choice) => responses.push({ id: 'req-1', choice }));
		capturedCallbacks.onApproval?.({ requestID: 'req-2', description: '查询财报', command: 'curl f10' }, (choice) => responses.push({ id: 'req-2', choice }));
		capturedCallbacks.onApproval?.({ requestID: 'req-3', description: '查询公告', command: 'curl notice' }, (choice) => responses.push({ id: 'req-3', choice }));

		expect(await screen.findByText(/待确认 1 \/ 3/)).toBeTruthy();
		expect(screen.getByText('查询行情')).toBeTruthy();

		// Cancel req-2 in the background; queue shrinks cleanly.
		capturedCallbacks.onRequestCancel?.('req-2');
		expect(await screen.findByText(/待确认 1 \/ 2/)).toBeTruthy();

		// Approve req-1 -> req-3 immediately surfaces without being lost.
		fireEvent.click(screen.getByText('允许一次'));
		expect(responses).toEqual([{ id: 'req-1', choice: 'once' }]);
		expect(await screen.findByText('查询公告')).toBeTruthy();

		fireEvent.click(screen.getByText('拒绝'));
		expect(responses).toEqual([
			{ id: 'req-1', choice: 'once' },
			{ id: 'req-3', choice: 'deny' },
		]);

		resolveTurn({ content: '已完成分析', agentSessionID: 'codex:1' });
		expect(await screen.findByText('已完成分析')).toBeTruthy();
	});

	it('toggles the conversation history rail to maximize reading focus and persists preference', () => {
		const { container } = render(
			<AIChatWorkspace config={null} refreshKey={0} onOpenSettings={() => {}} />,
		);
		const workspace = container.querySelector('section.ai-chat-workspace') as HTMLElement;
		// Default jsdom viewport (1024px) collapses the history rail so main content stays wide.
		expect(workspace.classList.contains('rail-collapsed')).toBe(true);
		expect(container.querySelector('aside.ai-thread-rail')).toBeNull();

		fireEvent.click(screen.getByLabelText('展开对话记录'));
		expect(workspace.classList.contains('rail-collapsed')).toBe(false);
		expect(container.querySelector('aside.ai-thread-rail')).not.toBeNull();
		expect(window.localStorage.getItem('easy-stock.ai-rail-collapsed.v1')).toBe('0');

		fireEvent.click(screen.getByLabelText('收起对话记录'));
		expect(workspace.classList.contains('rail-collapsed')).toBe(true);
		expect(window.localStorage.getItem('easy-stock.ai-rail-collapsed.v1')).toBe('1');
	});
});
