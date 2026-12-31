// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { BackendConfig } from '../lib/backend';
import type { XueZongMarketAnalysis } from '../lib/trader-models';
import { TraderModelsWorkspace } from './TraderModelsWorkspace';

const sampleAnalysis: XueZongMarketAnalysis = {
	symbol: '000001.SH',
	name: '上证指数',
	role: '全市场主基准',
	supported_indexes: [
		{ symbol: '000001.SH', name: '上证指数', role: '全市场主基准' },
		{ symbol: '399006.SZ', name: '创业板指', role: '成长弹性基准' },
	],
	generated_at: '2026-12-31T15:05:00+08:00',
	session_phase: '盘后',
	latest_price: 3385.2,
	daily_change_pct: 0.68,
	group1: [
		{
			id: '15m',
			label: '15F',
			group: 'group1',
			order: 1,
			source_period: '15',
			synthetic: false,
			available: true,
			bar_count: 120,
			close: 3385.2,
			change_pct: 0.25,
			last_bar_time: '2026-12-31 15:00',
			intraday_forming: false,
			confirmed: { state: 2, label: '强(+2)', dif: 4.12, dea: 2.85, hist: 2.54, streak: 6, prev_state: 3, prev_label: '极强(+3)', bar_time: '2026-12-31 15:00' },
			live: { state: 2, label: '强(+2)', dif: 4.12, dea: 2.85, hist: 2.54, streak: 6, prev_state: 3, prev_label: '极强(+3)', bar_time: '2026-12-31 15:00' },
			ma20: { value: 3370.1, available: true, distance_pct: 0.45, position: 'above', consecutive_above: 7, consecutive_below: 0, effective_break_down: false, effective_break_up: true, pullback_count: 1, break_note: '连收线上7根（站稳线上）' },
			ma55: { value: 3352.4, available: true, distance_pct: 0.98, position: 'above', consecutive_above: 15, consecutive_below: 0, effective_break_down: false, effective_break_up: true, pullback_count: 1, dea_confirmed: true },
			ma233: { value: 3310.0, available: false, distance_pct: 0, position: 'unknown', consecutive_above: 0, consecutive_below: 0, effective_break_down: false, effective_break_up: false, pullback_count: 0 },
			boll_upper: 3400.0,
			boll_lower: 3340.0,
			first_touch: { direction: 'support', status: 'armed', label: '待首触MA55（支撑有效）', level: 3352.4 },
			n2_protection: '受 日线(+3极强) 保护：本周期MA55(3352.40)为首触支撑锚，禁止逆势做空',
			divergence: { kind: 'top', label: '顶背离', protection_status: 'protected', protection_label: '受保护暂无效', protection_reason: '日线处于+3极强保护' },
			trend_segment: 'main_up',
			trend_label: '主涨段',
			reject_cross: 'none',
			action_hint: '强态运行，以中轨为持仓维护线',
		},
	],
	group2: [
		{
			id: '30m',
			label: '30F',
			group: 'group2',
			order: 2,
			source_period: '30',
			synthetic: false,
			available: true,
			bar_count: 120,
			close: 3385.2,
			change_pct: 0.3,
			last_bar_time: '2026-12-31 15:00',
			intraday_forming: false,
			confirmed: { state: 3, label: '极强(+3)', dif: 1.5, dea: -0.4, hist: 3.8, streak: 3, prev_state: 1, prev_label: '中性偏强(+1)', bar_time: '2026-12-31 15:00' },
			live: { state: 3, label: '极强(+3)', dif: 1.5, dea: -0.4, hist: 3.8, streak: 3, prev_state: 1, prev_label: '中性偏强(+1)', bar_time: '2026-12-31 15:00' },
			ma20: { value: 3366.0, available: true, distance_pct: 0.57, position: 'above', consecutive_above: 5, consecutive_below: 0, effective_break_down: false, effective_break_up: true, pullback_count: 0 },
			ma55: { value: 3348.0, available: true, distance_pct: 1.11, position: 'above', consecutive_above: 9, consecutive_below: 0, effective_break_down: false, effective_break_up: true, pullback_count: 0 },
			ma233: { value: 0, available: false, distance_pct: 0, position: 'unknown', consecutive_above: 0, consecutive_below: 0, effective_break_down: false, effective_break_up: false, pullback_count: 0 },
			boll_upper: 3398.0,
			boll_lower: 3334.0,
			first_touch: { direction: 'support', status: 'armed', label: '待首触MA55（支撑有效）', level: 3348.0 },
			divergence: { kind: 'none', label: '无明显背离', protection_status: 'none', protection_label: '' },
			trend_segment: 'main_up',
			trend_label: '主涨段',
			reject_cross: 'none',
			action_hint: '极强不做空；顺势持有并跟踪中轨维护',
		},
	],
	confluences: [
		{
			kind: 'support',
			label: '联合支撑带',
			center: 3350.2,
			low: 3348.0,
			high: 3352.4,
			distance_pct: -1.03,
			strength: 2,
			contributors: [
				{ cycle_id: '15m', cycle_label: '15F', group: 'group1', line: 'MA55', value: 3352.4 },
				{ cycle_id: '30m', cycle_label: '30F', group: 'group2', line: 'MA55', value: 3348.0 },
			],
		},
	],
	transmissions: [
		{
			group: '第一组',
			kind: 'protection',
			title: '日线 极强(+3)保护 → 锁定 15F MA55 首触支撑',
			detail: '日线处于极强状态，按 N+2 规则保护 15F 级别多头结构',
			severity: 'positive',
		},
	],
	discipline: {
		dominant_group: 'group1',
		dominant_group_label: '第一组（3F → 15F → 60F → 日 → 周 → 月 → 季）',
		dominant_reason: '第一组 15F/60F/日线结构更清晰',
		recommended_op_cycle: '15m',
		recommended_op_label: '15F',
		bias: 'bullish_protected',
		bias_label: '多头极强保护',
		hard_guardrail: '铁律禁空：日线存在极强(+3)保护，严禁逆势做空',
		position_posture: '顺势偏积极',
		if_then_rules: ['【维持条件】如果 15F 收盘维持在 MA20(3370.10) 上方，则维持当前节奏'],
		watch_triggers: ['15F：待首触MA55（3352.40）'],
		risk_warnings: ['15F 出现顶背离（受保护暂无效）'],
	},
	breadth: {
		available: true,
		temperature: 68,
		sample_count: 4800,
		up_count: 3200,
		down_count: 1500,
		up_percent: 66.7,
		median_change_pct: 0.72,
		emotion_score: 71,
		emotion_phase: '发酵/主升',
		limit_up_count: 72,
		limit_down_count: 4,
		max_board_height: 6,
		total_amount_billion: 15280,
		filter_conclusion: '宽度与情绪共振偏多：多周期多头结构可正常执行',
		data_gap_note: '已接入本地宽度与情绪',
	},
	chart: {
		cycle_id: '15m',
		cycle_label: '15F',
		group: 'group1',
		intraday_forming: false,
		bars: [
			{ time: '2026-12-31 14:45', open: 3375, high: 3382, low: 3373, close: 3380, volume: 1000, amount: 1e8, ma20: 3369, ma55: 3351, dif: 3.8, dea: 2.6, hist: 2.4, macd_state: 2 },
			{ time: '2026-12-31 15:00', open: 3380, high: 3388, low: 3379, close: 3385.2, volume: 1200, amount: 1.2e8, ma20: 3370.1, ma55: 3352.4, dif: 4.12, dea: 2.85, hist: 2.54, macd_state: 2 },
		],
		markers: [{ bar_index: 1, time: '2026-12-31 15:00', price: 3379, kind: 'first_touch_up', label: '首触55', tone: 'up' }],
	},
	disclaimer: '仅供盘面结构研究参考，不构成任何投资建议。',
};

const testConfig: BackendConfig = {
	backendUrl: 'http://127.0.0.1:20000',
	token: 'test-token',
};

afterEach(() => {
	cleanup();
	vi.restoreAllMocks();
});

describe('游资模型工作台 · 学总看市场', () => {
	it('渲染学总看市场子页签、双组结构矩阵并支持按需生成 AI 九步推演', async () => {
		const fetchMock = vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
			const url = typeof input === 'string' ? input : input.toString();
			if (url.includes('/api/v1/trader-models/xuezong/ai')) {
				return new Response(
					JSON.stringify({
						data: {
							symbol: '000001.SH',
							name: '上证指数',
							generated_at: '2026-12-31T15:10:00+08:00',
							model: 'test-llm',
							headline: '日线极强保护叠加宽度共振，回踩15F中轨观察承接',
							cycle_positioning: '第一组主导，日线极强。',
							core_conflict: '短线乖离与极强保护的节奏博弈。',
							breadth_synthesis: '全市场红盘66.7%，宽度配合。',
							scenarios: [
								{
									name: '强情景',
									trigger: '如果15F站稳3385上方',
									expectation: '则延续主涨段推进',
									confirmation: '60F收盘不破MA20',
									invalidation: '15F连收4根跌破3370',
									posture: '顺势持有',
									key_levels: ['3370', '3385'],
								},
							],
							execution_rules: ['极强期禁止逆势做空'],
							data_gaps: ['不含两融杠杆细项'],
							disclaimer: '仅供研究参考',
						},
					}),
					{ status: 200, headers: { 'Content-Type': 'application/json' } },
				);
			}
			return new Response(JSON.stringify({ data: sampleAnalysis }), {
				status: 200,
				headers: { 'Content-Type': 'application/json' },
			});
		});

		render(<TraderModelsWorkspace config={testConfig} refreshKey={0} />);

		expect(screen.getByRole('tab', { name: /学总看市场/ }).getAttribute('aria-selected')).toBe('true');

		await waitFor(() => {
			expect(screen.getByText(/铁律禁空：日线存在极强/)).toBeTruthy();
		});
		expect(screen.getByText(/联合支撑带 3348\.0–3352\.4/)).toBeTruthy();
		expect(screen.getByText(/顶背离·受保护暂无效/)).toBeTruthy();
		expect(screen.getByText(/15280 亿/)).toBeTruthy();

		// Trigger on-demand AI 9-step playbook
		fireEvent.click(screen.getByRole('button', { name: /AI 九步推演/ }));
		await waitFor(() => {
			expect(screen.getByText(/日线极强保护叠加宽度共振/)).toBeTruthy();
		});
		expect(screen.getByText('强情景')).toBeTruthy();
		expect(fetchMock).toHaveBeenCalled();
	});
});
