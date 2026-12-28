// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { BackendConfig } from '../../lib/backend';
import { IntradayResonanceView } from './IntradayResonanceView';

const config: BackendConfig = { backendUrl: 'http://127.0.0.1:20081', token: 'test-token' };

function makeComparePayload(benchmarkSymbol: string, benchmarkName: string) {
	return {
		data: {
			target: {
				symbol: '600519.SH',
				name: '贵州茅台',
				instrument_type: 'stock',
				pre_close: 1500,
				latest_price: 1530,
				change_percent: 2.0,
				amount: 5_000_000_000,
				cum_volume_ratio: 1.82,
				industry: '白酒',
			},
			benchmark: {
				symbol: benchmarkSymbol,
				name: benchmarkName,
				instrument_type: benchmarkSymbol === '000300.SH' ? 'index' : 'stock',
				pre_close: 130,
				latest_price: 133,
				change_percent: 2.31,
				amount: 3_000_000_000,
				cum_volume_ratio: 1.9,
				industry: '白酒',
			},
			trade_date: '2026-12-28',
			as_of: '14:15',
			effective_minutes: 195,
			confidence: 'high',
			session_score: 84,
			recent_30m_score: 91,
			regime_delta: 7,
			regime_change: '温和增强（近30分钟 +7）',
			signed_corr: 0.86,
			dimensions: {
				price_sync: 88,
				elasticity_asymmetry: 81,
				lead_lag_score: 85,
				volume_ratio_sync: 80,
			},
			opening: {
				target_gap_percent: 0.35,
				benchmark_gap_percent: 0.28,
				aligned: true,
				note: '集合竞价同步高开',
			},
			lead_lag: {
				lag_minutes: 1,
				zero_corr: 0.81,
				best_corr: 0.87,
				role: '滞后 1 分钟跟风',
				role_key: 'lag',
				curve: [-5, -4, -3, -2, -1, 0, 1, 2, 3, 4, 5].map((lag) => ({ lag_minutes: lag, corr: lag === 1 ? 0.87 : 0.4 })),
			},
			asymmetry: {
				beta: 1.24,
				r2: 0.76,
				upside_capture: 1.38,
				downside_capture: 0.72,
				label: '跟涨抗跌',
			},
			volume: {
				target_cum_vr: 1.82,
				benchmark_cum_vr: 1.65,
				recent_5m_vr_target: 2.4,
				recent_5m_vr_benchmark: 2.1,
				directed_sync: 0.79,
				surge_response_rate: 0.8,
				divergence_count: 0,
				history_baseline_days: 4,
				status: '量价同步放大',
			},
			impulses: {
				benchmark_count: 2,
				followed_count: 2,
				volume_confirmed_count: 2,
				avg_lag_minutes: 1,
				summary: '基准今日 2 次显著脉冲，个股跟进 2 次（2 次放量共振，平均滞后 1.0 分钟）',
				events: [
					{
						time: '10:15',
						direction: 'up',
						benchmark_change: 1.15,
						target_change: 1.42,
						target_vr_5m: 2.35,
						lag_minutes: 1,
						followed: true,
						volume_confirmed: true,
					},
				],
			},
			limit_status: {
				target_sealed: false,
				benchmark_sealed: false,
			},
			tags: ['强共振跟随', '滞后 1 分钟跟风', '量价同步放大', '跟涨抗跌'],
			summary: `贵州茅台 对 ${benchmarkName} 当日全天跟随度 84 分（近30分钟 91 分）。`,
			chart: [
				{
					time: '09:30',
					target_change: 0.35,
					benchmark_change: 0.28,
					target_vwap_change: 0.35,
					benchmark_vwap_change: 0.28,
					target_vr_5m: 1.2,
					benchmark_vr_5m: 1.1,
					target_amount: 100_000_000,
					benchmark_amount: 90_000_000,
				},
				{
					time: '10:15',
					target_change: 1.85,
					benchmark_change: 1.62,
					target_vwap_change: 1.1,
					benchmark_vwap_change: 0.95,
					target_vr_5m: 2.35,
					benchmark_vr_5m: 2.1,
					target_amount: 240_000_000,
					benchmark_amount: 210_000_000,
					impulse_dir: 'up',
					impulse_followed: true,
				},
			],
			meta: { source: 'eastmoney:intraday-trends', fetched_at: '2026-12-28T14:15:00+08:00', latency_ms: 42, stale: false },
		},
		meta: { source: 'eastmoney:intraday-trends', fetched_at: '2026-12-28T14:15:00+08:00', latency_ms: 42, stale: false },
	};
}

const scanPayload = {
	data: {
		target: {
			symbol: '600519.SH',
			name: '贵州茅台',
			instrument_type: 'stock',
			pre_close: 1500,
			latest_price: 1530,
			change_percent: 2.0,
			amount: 5_000_000_000,
			cum_volume_ratio: 1.82,
		},
		trade_date: '2026-12-28',
		as_of: '14:15',
		scope: 'market',
		scan_mode: 'intraday_matrix',
		market_orthogonal: true,
		fast_only: false,
		universe_count: 4200,
		candidate_count: 26,
		refined_count: 26,
		matrix_minutes: 68,
		compute_ms: 4,
		total_ms: 1850,
		items: [
			{
				symbol: '000688.SH',
				name: '科创50',
				instrument_type: 'index',
				latest_price: 1212.07,
				change_percent: -1.83,
				amount: 892_000_000,
				cum_volume_ratio: 1.35,
				recent_5m_vr: 1.5,
				session_score: 89,
				recent_30m_score: 92,
				regime_delta: 3,
				signed_corr: 0.91,
				coarse_score: 0,
				refined: true,
				role: '同步共振',
				role_key: 'sync',
				lag_minutes: 0,
				asymmetry_label: '同涨同跌',
				volume_status: '量价同步放大',
				dimensions: { price_sync: 92, elasticity_asymmetry: 86, lead_lag_score: 90, volume_ratio_sync: 86 },
				tags: ['强共振跟随', '同步共振'],
			},
			{
				symbol: '000858.SZ',
				name: '五粮液',
				instrument_type: 'stock',
				industry: '白酒',
				shared_themes: ['白酒'],
				latest_price: 133,
				change_percent: 2.31,
				amount: 3_000_000_000,
				cum_volume_ratio: 1.9,
				recent_5m_vr: 2.1,
				session_score: 86,
				recent_30m_score: 91,
				regime_delta: 5,
				signed_corr: 0.88,
				excess_price_corr: 0.72,
				coarse_score: 0.85,
				refined: true,
				role: '同步共振',
				role_key: 'sync',
				lag_minutes: 0,
				asymmetry_label: '同涨同跌',
				volume_status: '量价同步放大',
				dimensions: { price_sync: 89, elasticity_asymmetry: 83, lead_lag_score: 88, volume_ratio_sync: 82 },
				tags: ['强共振跟随', '同步共振'],
			},
		],
		seesaw_items: [
			{
				symbol: '000568.SZ',
				name: '泸州老窖',
				industry: '白酒',
				latest_price: 117,
				change_percent: -2.5,
				amount: 2_000_000_000,
				cum_volume_ratio: 2.0,
				recent_5m_vr: 2.2,
				session_score: 10,
				recent_30m_score: 8,
				regime_delta: -2,
				signed_corr: -0.68,
				coarse_score: -0.65,
				refined: true,
				role: '反向跷跷板',
				role_key: 'seesaw',
				lag_minutes: 0,
				asymmetry_label: '反向波动',
				volume_status: '资金反向背离',
				dimensions: { price_sync: 8, elasticity_asymmetry: 12, lead_lag_score: 10, volume_ratio_sync: 10 },
				tags: ['反向跷跷板'],
			},
		],
		meta: { source: 'eastmoney:intraday-trends', fetched_at: '2026-12-28T14:15:00+08:00', latency_ms: 1850, stale: false },
	},
	meta: { source: 'eastmoney:intraday-trends', fetched_at: '2026-12-28T14:15:00+08:00', latency_ms: 1850, stale: false },
};

afterEach(() => {
	cleanup();
	vi.restoreAllMocks();
	window.localStorage.clear();
});

describe('IntradayResonanceView', () => {
	it('renders 4D comparison, switches benchmark from auto-resonance list, filters seesaw, and builds AI prompt', async () => {
		const fetchMock = vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
			const url = String(input);
			if (url.includes('/api/v1/market/resonance/status')) {
				return new Response(JSON.stringify({
					data: { trade_date: '2026-12-28', stock_count: 5120, minute_count: 68, last_clock: '14:15', ready_for_scan: true },
				}));
			}
			if (url.includes('/api/v1/market/resonance/scan')) {
				return new Response(JSON.stringify(scanPayload));
			}
			if (url.includes('/api/v1/market/resonance/compare')) {
				const isWly = url.includes('benchmark=000858.SZ');
				return new Response(JSON.stringify(makeComparePayload(isWly ? '000858.SZ' : '000300.SH', isWly ? '五粮液' : '沪深300')));
			}
			return new Response(JSON.stringify({ data: [] }));
		});

		const onAskAI = vi.fn();
		render(<IntradayResonanceView config={config} refreshKey={0} onAskAI={onAskAI} />);

		await waitFor(() => {
			expect(screen.getByText('贵州茅台 vs 沪深300')).toBeTruthy();
			expect(screen.getByText('五粮液')).toBeTruthy();
		});

		expect(screen.getByText(/全市场矩阵已采样 68 分钟/)).toBeTruthy();
		expect(screen.getByRole('img', { name: /当日分时价格及5分钟同位量比叠加图/ })).toBeTruthy();

		// Clicking a resonant candidate switches the right-side 1v1 benchmark comparison.
		fireEvent.click(screen.getByText('五粮液'));
		await waitFor(() => {
			expect(screen.getByText('贵州茅台 vs 五粮液')).toBeTruthy();
		});

		// Switching role filter to index displays only major indices in the ranking.
		fireEvent.click(screen.getByText('指数 1'));
		const rankPanel = screen.getByLabelText('自动共振选股榜');
		expect(within(rankPanel).queryByText('五粮液')).toBeNull();
		expect(within(rankPanel).getByText('科创50')).toBeTruthy();

		// Switching role filter to seesaw displays the negative-divergence candidate.
		fireEvent.click(screen.getByText('跷跷板 1'));
		expect(screen.getByText('泸州老窖')).toBeTruthy();

		// Asking AI sends structured 4D + resonance scan prompt.
		fireEvent.click(screen.getByRole('button', { name: /交给 AI 解读/ }));
		expect(onAskAI).toHaveBeenCalledTimes(1);
		const prompt = onAskAI.mock.calls[0][0] as string;
		expect(prompt).toContain('当日盘中共振对比');
		expect(prompt).toContain('四维拆解');
		expect(prompt).toContain('自动共振榜');
		expect(prompt).toContain('[指数] 科创50');
		expect(fetchMock).toHaveBeenCalled();
	});
});
