// @vitest-environment jsdom
import { act, cleanup, render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { BackendRequestError, requestJSON } from './backend';
import { researchPollRetryDelayMs, useStockResearch } from './use-stock-research';

vi.mock('./backend', async (importOriginal) => ({
	...await importOriginal<typeof import('./backend')>(),
	requestJSON: vi.fn(),
}));

const config = { backendUrl: 'http://127.0.0.1:20001', token: 'tok' };

function ResearchPollHarness({ jobID }: { jobID: string }) {
	const state = useStockResearch(config);
	return (
		<div>
			<button type="button" onClick={() => state.open(jobID)}>open</button>
			<div data-testid="status">{state.job?.status || 'none'}</div>
			<div data-testid="error">{state.error}</div>
		</div>
	);
}

describe('useStockResearch polling resilience', () => {
	beforeEach(() => {
		vi.useFakeTimers();
		window.localStorage.clear();
		vi.mocked(requestJSON).mockReset();
	});

	afterEach(() => {
		cleanup();
		vi.useRealTimers();
	});

	it('uses bounded exponential backoff for transient poll failures', () => {
		expect(researchPollRetryDelayMs(1)).toBe(3000);
		expect(researchPollRetryDelayMs(2)).toBe(6000);
		expect(researchPollRetryDelayMs(3)).toBe(12000);
		expect(researchPollRetryDelayMs(4)).toBe(15000);
		expect(researchPollRetryDelayMs(10)).toBe(15000);
	});

	it('keeps polling past 5 transient failures and recovers once backend responds', async () => {
		let pollAttempts = 0;
		vi.mocked(requestJSON).mockImplementation(async (_cfg, path) => {
			if (path === '/api/v1/instruments/research') return { data: [] };
			if (path === '/api/v1/instruments/research/job-1') {
				pollAttempts += 1;
				if (pollAttempts <= 6) {
					throw new BackendRequestError('gateway timeout', 504);
				}
				return {
					data: {
						id: 'job-1',
						status: 'succeeded',
						stage: 'done',
						message: 'ok',
						updated_at: '2026-12-24T12:00:00Z',
					},
				};
			}
			throw new Error(`unexpected path: ${path}`);
		});

		render(<ResearchPollHarness jobID="job-1" />);
		await act(async () => {
			screen.getByText('open').click();
			await Promise.resolve();
		});

		// Advance through all 6 transient failures (3s + 6s + 12s + 15s + 15s + 15s) to reach attempt #7.
		for (const delay of [3000, 6000, 12000, 15000, 15000, 15000]) {
			await act(async () => {
				await vi.advanceTimersByTimeAsync(delay);
			});
		}

		expect(pollAttempts).toBe(7);
		expect(screen.getByTestId('status').textContent).toBe('succeeded');
		expect(screen.getByTestId('error').textContent).toBe('');
	});

	it('stops polling immediately on permanent 404 errors', async () => {
		let pollAttempts = 0;
		vi.mocked(requestJSON).mockImplementation(async (_cfg, path) => {
			if (path === '/api/v1/instruments/research') return { data: [] };
			if (path === '/api/v1/instruments/research/job-missing') {
				pollAttempts += 1;
				throw new BackendRequestError('研究任务不存在', 404);
			}
			throw new Error(`unexpected path: ${path}`);
		});

		render(<ResearchPollHarness jobID="job-missing" />);
		await act(async () => {
			screen.getByText('open').click();
			await Promise.resolve();
		});
		await act(async () => {
			await vi.advanceTimersByTimeAsync(60_000);
		});

		expect(pollAttempts).toBe(1);
		expect(screen.getByTestId('error').textContent).toBe('研究任务不存在');
	});
});
