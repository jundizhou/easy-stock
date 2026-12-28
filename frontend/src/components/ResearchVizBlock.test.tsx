// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it } from 'vitest';
import { parseResearchVizSpec } from '../lib/research-viz';
import { MessageContent } from './MarkdownContent';

describe('parseResearchVizSpec', () => {
	it('parses full buy-side dashboard JSON including trailing commas and comments', () => {
		const raw = `{
			// top title
			"title": "芯原股份（688521.SH）买方估值看板",
			"subtitle": "2026-12-28 快照 · PS + SOTP",
			"kpis": [
				{ "label": "当前参考价 / 市值", "value": "~88.0 元", "sub": "市值 ~463亿 | 距高点 -76%", "tone": "default", "subTone": "negative" },
				{ "label": "2026Q3 在手订单", "value": "185.7 亿", "sub": "▲ +266% | 现金流 +11.3亿", "tone": "positive" },
				{ "label": "12M 买方基准目标价", "value": "110–118 元", "sub": "▲ 空间 +25% ~ +34%", "tone": "primary" },
				{ "label": "2027E 隐含动态估值", "value": "5.3x PS", "sub": "EV/Sales 4.9x | 27E 经调转正", },
			],
			"sotp": {
				"title": "2027E SOTP 基准估值拆解（594 亿）",
				"subtitle": "按业务毛利结构分层定价",
				"items": [
					{ "name": "1. 芯片量产服务", "value": "270 亿", "share": 45, "formula": "27E 营收 60.0亿 × 4.5x PS", "color": "teal" },
					{ "name": "2. 半导体 IP 授权", "value": "173 亿", "share": 29, "formula": "27E 营收 10.5亿 × 16.5x PS", "color": "blue" },
				],
			},
			"chart": {
				"title": "营收飙升 vs 利润滞后（2024A–2027E，亿元）",
				"unit": "亿元",
				"barName": "营业收入",
				"lineName": "归母净利",
				"points": [
					{ "label": "2024A", "bar": 23.2, "line": -6.0 },
					{ "label": "2025A", "bar": 31.5, "line": -3.2 },
					{ "label": "2026E", "bar": 48.0, "line": -1.1 },
					{ "label": "2027E", "bar": 88.0, "line": 2.0, "highlight": true },
				],
			},
			"scenarios": [
				{ "key": "bear", "label": "保守情景", "valuation": "70–78 元", "multiple": "4.0x PS", "assumptions": "量产毛利承压" },
				{ "key": "base", "label": "基准情景", "valuation": "110–118 元", "multiple": "5.3x PS", "assumptions": "订单稳步转化" },
				{ "key": "bull", "label": "乐观情景", "valuation": "145–160 元", "multiple": "7.2x PS", "assumptions": "IP 授权超预期" },
			],
		}`;
		const spec = parseResearchVizSpec(raw);
		expect(spec).not.toBeNull();
		expect(spec?.kpis).toHaveLength(4);
		expect(spec?.kpis?.[1].subTone).toBe('positive');
		expect(spec?.sotp?.items).toHaveLength(2);
		expect(spec?.chart?.points).toHaveLength(4);
		expect(spec?.scenarios).toHaveLength(3);
	});

	it('supports blocks-array schema and returns null for malformed/empty input', () => {
		const spec = parseResearchVizSpec(JSON.stringify({
			blocks: [
				{ type: 'kpi_grid', items: [{ label: 'PS-TTM', value: '6.5x' }] },
			],
		}));
		expect(spec?.kpis).toEqual([{ label: 'PS-TTM', value: '6.5x', sub: undefined, tone: 'default', subTone: 'muted' }]);
		expect(parseResearchVizSpec('not valid json')).toBeNull();
		expect(parseResearchVizSpec('{}')).toBeNull();
	});
});

describe('MessageContent research-viz integration', () => {
	afterEach(() => {
		cleanup();
	});

	it('renders institutional visual dashboard cards from fenced research-viz block and updates hover readout', () => {
		const md = [
			'```research-viz',
			JSON.stringify({
				title: '翱捷科技（688220.SH）买方估值看板',
				subtitle: 'PS-TTM + SOTP 视角',
				kpis: [
					{ label: '当前参考价', value: '90.25 元', sub: '市值 385亿', tone: 'default' },
					{ label: '净现金安全垫', value: '22.9 亿', sub: '▲ 现金充裕', tone: 'positive' },
				],
				sotp: {
					title: 'SOTP 基准估值拆解（440 亿）',
					items: [
						{ name: '蜂窝基带芯片', value: '210 亿', share: 48, formula: '35亿 × 6.0x PS', color: 'teal' },
						{ name: 'ASIC 定制芯片', value: '155 亿', share: 35, formula: '15.5亿 × 10.0x PS', color: 'blue' },
					],
				},
				chart: {
					title: '营收 vs 扣非净利（亿元）',
					unit: '亿元',
					barName: '营收',
					lineName: '扣非净利',
					points: [
						{ label: '2025A', bar: 44.0, line: -3.6 },
						{ label: '2026E', bar: 56.0, line: -0.8 },
						{ label: '2027E', bar: 72.5, line: 2.4, highlight: true },
					],
				},
				scenarios: [
					{ key: 'bear', label: '保守情景', valuation: '72–80 元', assumptions: '基带价格竞争加剧' },
					{ key: 'base', label: '基准情景', valuation: '105–115 元', assumptions: '单季扣非转正' },
				],
			}),
			'```',
			'',
			'## 核心判断',
			'正文分析继续展示。',
		].join('\n');

		const { container } = render(<MessageContent content={md} markdown />);
		expect(screen.getByTestId('research-viz-dashboard')).toBeTruthy();
		expect(screen.getByText('翱捷科技（688220.SH）买方估值看板')).toBeTruthy();
		expect(screen.getByText('90.25 元')).toBeTruthy();
		expect(screen.getByText('22.9 亿')).toBeTruthy();
		expect(screen.getByText('SOTP 基准估值拆解（440 亿）')).toBeTruthy();
		expect(screen.getByText('营收 vs 扣非净利（亿元）')).toBeTruthy();
		expect(screen.getByText('正文分析继续展示。')).toBeTruthy();
		expect(container.querySelectorAll('.rviz-bento-pair > .rviz-card')).toHaveLength(2);
		expect(container.querySelectorAll('svg .rviz-chart-col')).toHaveLength(3);

		// Hovering a chart column reveals the point readout cleanly.
		const cols = container.querySelectorAll('svg .rviz-chart-col');
		fireEvent.mouseEnter(cols[2]);
		expect(screen.getByText(/营收 72\.5 亿元/)).toBeTruthy();
		expect(screen.getByText(/扣非净利 \+2\.4 亿元/)).toBeTruthy();
	});

	it('keeps bar and line value labels vertically separated without overlap across dual-axis points', () => {
		const md = [
			'```research-viz',
			JSON.stringify({
				chart: {
					title: '营收增长 vs 利润拐点（亿元）',
					unit: '亿元',
					barName: '营业收入',
					lineName: '归母净利润',
					points: [
						{ label: '2024A', bar: 33.9, line: -6.9 },
						{ label: '2025A', bar: 38.2, line: -3.9 },
						{ label: '2026E', bar: 49.5, line: 4.6 },
						{ label: '2027E', bar: 60.9, line: 8.0, highlight: true },
					],
				},
			}),
			'```',
		].join('\n');
		const { container } = render(<MessageContent content={md} markdown />);
		const barTexts = Array.from(container.querySelectorAll('svg text.rviz-bar-val'));
		const lineTexts = Array.from(container.querySelectorAll('svg text.rviz-line-val'));
		expect(barTexts).toHaveLength(4);
		expect(lineTexts).toHaveLength(4);
		for (let i = 0; i < 4; i += 1) {
			const by = Number(barTexts[i].getAttribute('y'));
			const ly = Number(lineTexts[i].getAttribute('y'));
			expect(Math.abs(by - ly)).toBeGreaterThanOrEqual(14);
		}

		// When a line dot lands directly on top of a tall bar, bar label moves inside the bar.
		const tightMd = [
			'```research-viz',
			JSON.stringify({
				chart: {
					title: '同高重合测试',
					unit: '亿元',
					points: [
						{ label: '2025A', bar: 30, line: 3 },
						{ label: '2026E', bar: 78, line: 7.8, highlight: true },
					],
				},
			}),
			'```',
		].join('\n');
		const tight = render(<MessageContent content={tightMd} markdown />);
		expect(tight.container.querySelectorAll('svg text.rviz-bar-val.inside').length).toBeGreaterThan(0);
	});

	it('renders streaming skeleton while research-viz block is incomplete and falls back cleanly after completion', () => {
		const partial = '```research-viz\n{"title":"正在生成","kpis":[{"label":"市值"';
		const { rerender } = render(<MessageContent content={partial} markdown pending />);
		expect(screen.getByText(/正在绘制买方估值与财务可视化看板/)).toBeTruthy();

		rerender(<MessageContent content={partial} markdown pending={false} />);
		expect(screen.getByText(/研报可视化数据未能自动解析/)).toBeTruthy();
	});
});
