// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { afterEach, expect, it, vi } from 'vitest';
import { requestJSON, type ReviewPost } from '../lib/backend';
import { ReviewDiary } from './ReviewDiary';

vi.mock('../lib/backend', async (importOriginal) => ({ ...await importOriginal<typeof import('../lib/backend')>(), requestJSON: vi.fn() }));
vi.mock('./ReviewSchedulePanel', () => ({ ReviewSchedulePanel: () => null }));

afterEach(cleanup);

it('subscribes to an X handle, filters by ticker, and opens an imported post outside the recent list', async () => {
	const post: ReviewPost = {
		id: 'x-old', source: 'x', external_id: '1228393702244134912', author_id: 'x-author', author_name: 'Market Desk (@market)', title: 'An older X post',
		original_url: 'https://x.com/market/status/1228393702244134912', digest: 'Tracking rates', content_text: 'Rates and demand.',
		published_at: '2020-02-14T19:00:55Z', fetched_at: '2026-08-04T08:00:00Z', related_themes: [], related_stocks: [], ai_key_points: [],
		read: false, favorite: false,
	};
	vi.mocked(requestJSON).mockImplementation(async (_config, path) => {
		if (path === '/api/v1/settings') return { data: { review_automation: { profiles: [{ id: 'x-personal', source: 'x', name: 'X 配置', enabled: true }] } } };
		if (path === '/api/v1/reviews/import') return { data: post };
		if (path.startsWith('/api/v1/reviews/posts?')) return { data: [], total: 0 };
		if (path.startsWith('/api/v1/reviews/daily-summary/history?')) return { data: [], total: 0 };
		if (path.startsWith('/api/v1/reviews/daily-summary')) return { data: null };
		return { data: [] };
	});
	render(<ReviewDiary config={{ backendUrl: 'http://localhost', token: '' }} refreshKey={0} onOpenNotificationSettings={() => {}} />);
	const platformTabs = within(screen.getByRole('navigation', { name: '复盘内容平台' }));
	fireEvent.click(platformTabs.getByRole('button', { name: 'X' }));
	await screen.findByRole('option', { name: 'X 配置' });
	fireEvent.change(screen.getByPlaceholderText('输入 @账号或 X 主页链接'), { target: { value: '@market' } });
	fireEvent.click(screen.getByRole('button', { name: '添加订阅' }));
	await waitFor(() => expect(vi.mocked(requestJSON).mock.calls.some(([, path, options]) => path === '/api/v1/reviews/subscriptions'
		&& options?.method === 'POST' && JSON.parse(String(options.body)).homepage_url === '@market')).toBe(true));

	fireEvent.change(screen.getByPlaceholderText('搜索关键词、股票代码或题材'), { target: { value: 'NVDA' } });
	fireEvent.click(screen.getByRole('button', { name: '搜索' }));
	await waitFor(() => expect(vi.mocked(requestJSON).mock.calls.some(([, path]) => path.startsWith('/api/v1/reviews/posts?') && path.includes('source=x&q=NVDA'))).toBe(true));

	fireEvent.change(screen.getByLabelText('文章链接'), { target: { value: post.original_url } });
	fireEvent.click(screen.getByRole('button', { name: '导入文章' }));
	await screen.findByRole('heading', { name: post.title });
	expect(screen.getByRole('link', { name: '查看原文' }).getAttribute('href')).toBe(post.original_url);
});

it('refreshes a failed X subscription and hides the unset sync date', async () => {
	const message = '没有读到 X 帖子，请确认账号或帖子可访问，并检查 X 登录状态';
	const subscription = { id: 'x-profile', source: 'x', name: '@market', last_sync_at: '0001-01-01T00:00:00Z', last_status: 'pending', last_error: '' };
	vi.mocked(requestJSON).mockImplementation(async (_config, path) => {
		if (path === '/api/v1/reviews/subscriptions/x-profile/sync') {
			subscription.last_status = 'error';
			subscription.last_error = message;
			throw new Error(message);
		}
		if (path === '/api/v1/reviews/subscriptions') return { data: [{ ...subscription }] };
		if (path === '/api/v1/settings') return { data: {} };
		if (path.startsWith('/api/v1/reviews/daily-summary/history?')) return { data: [], total: 0 };
		if (path.startsWith('/api/v1/reviews/daily-summary')) return { data: null };
		return { data: [], total: 0 };
	});
	render(<ReviewDiary config={{ backendUrl: 'http://localhost', token: '' }} refreshKey={0} onOpenNotificationSettings={() => {}} />);
	await screen.findByText('@market');
	expect(screen.getByText(/等待首次同步/)).toBeTruthy();
	fireEvent.click(screen.getByTitle('立即同步该主页'));
	await screen.findByText(/尚未成功同步/);
	expect(screen.getAllByText(message).length).toBeGreaterThan(0);
	expect(screen.queryByText(/上次 01\/01/)).toBeNull();
});
