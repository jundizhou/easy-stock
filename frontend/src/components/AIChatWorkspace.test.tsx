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

	it('renders Codex permission presets, shows Full Access warning, forwards permissionMode, and resets new chats to default', async () => {
		vi.stubGlobal('fetch', stubSettingsResponse('codex'));
		mockStreamAgentPrompt.mockResolvedValue({ content: '已完成', agentSessionID: 'codex:1' });

		render(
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
		expect(screen.queryByText(/当前对话已启用「完全允许」/)).toBeNull();

		fireEvent.change(select, { target: { value: 'full_access' } });
		expect(select.value).toBe('full_access');
		expect(screen.getByText(/Codex 将免审批并放开沙箱限制/)).toBeTruthy();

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
		expect(screen.queryByText(/当前对话已启用「完全允许」/)).toBeNull();
	});

	it('renders only Hermes-supported permission presets without exposing fake sandbox modes', async () => {
		vi.stubGlobal('fetch', stubSettingsResponse('hermes'));

		render(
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
		expect(screen.getByText(/Hermes 将免审批执行命令与工具/)).toBeTruthy();
	});
});
