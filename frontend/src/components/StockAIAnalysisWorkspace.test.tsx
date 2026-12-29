import { describe, expect, it } from 'vitest';
import { renderToStaticMarkup } from 'react-dom/server';
import { Newspaper } from 'lucide-react';
import { ActionPlanPanel, NewsAnalysisPanel } from './StockAIAnalysisWorkspace';
import type { StockAIAnalysis, StockAINewsAnalysis } from '../lib/backend';

function newsFixture(): StockAINewsAnalysis {
	return {
		available: true,
		window_days: 30,
		article_count: 2,
		source_count: 1,
		tone: '中性',
		summary: '近30日检到2条个股新闻，来自1个来源，关键词未指向明确催化或风险。',
		catalysts: [],
		risks: [],
		keywords: ['样本题材'],
		analysis_source: 'local-rules',
		articles: [{
			id: 'news-1',
			title: '样本新闻标题',
			content: '样本新闻摘要正文，用于核验展开区是否复用同一段内容。',
			url: 'https://example.com/news/1',
			published_at: '2026-10-16T09:30:00+08:00',
			tags: ['样本标签'],
			meta: { source: 'eastmoney', fetched_at: '2026-10-16T09:31:00+08:00', latency_ms: 12, stale: false },
		}],
	};
}

function panelMarkup(item: StockAINewsAnalysis) {
	return renderToStaticMarkup(<NewsAnalysisPanel eyebrow="个股资讯" title="近期个股新闻分析" item={item} icon={<Newspaper size={19} />} />);
}

describe('个股与题材新闻面板', () => {
	const markup = panelMarkup(newsFixture());

	it('收起态是原地展开的按钮行，不提供直接跳外站的入口', () => {
		expect(markup).toContain('stock-ai-news-head');
		expect(markup).toContain('aria-expanded="false"');
		expect(markup).toContain('样本新闻标题');
		expect(markup).not.toContain('查看原文');
		expect(markup).not.toContain('https://example.com/news/1');
	});

	it('收起态仍给出来源、时间与摘要，便于判断是否值得展开', () => {
		expect(markup).toContain('东方财富');
		expect(markup).toContain('10/16');
		expect(markup).toContain('样本新闻摘要正文');
		expect(markup).toContain('样本题材');
	});

	it('没有匹配新闻时不渲染列表行', () => {
		const empty = panelMarkup({ ...newsFixture(), article_count: 0, articles: [] });
		expect(empty).toContain('暂无匹配新闻');
		expect(empty).not.toContain('stock-ai-news-head');
	});
});

describe('价格决策面板展示细节', () => {
	it('隐藏0%置信度、汉化周期标签并对重复的已有仓位文案去重', () => {
		const duplicateText = '成本77元、现价72.1元，继续持有观察并以年报核验存货。';
		const analysis = {
			symbol: '688220.SH',
			name: '翱捷科技',
			action_plan: {
				decision_mode: 'non_short',
				decision_label: '条件化研究',
				decision_confidence: 0,
				horizon: 'medium',
				rationale: '左侧修复定位',
				pricing_source: 'validated-anchors',
				current_action: duplicateText,
				entry: { label: '条件介入参考', price_low: 72.1, price_high: 72.1, price_text: '72.10 元', reason: '最近收盘参考', action: '等待右侧确认' },
				hold: { label: '已有仓位观察', price_low: 67.99, price_high: 72.1, price_text: '高于 67.99 元仍需核实其他条件', reason: duplicateText, action: duplicateText },
				take_profit: { label: '技术压力参考', price_low: 92.03, price_high: 92.03, price_text: '92.03 元', reason: '120日均价（历史K线技术位，非基本面估值目标）', action: '到达后重新评估' },
				stop_loss: { label: '结构失效参考', price_low: 0, price_high: 67.99, price_text: '≤ 67.99 元', reason: '20日样本最低', action: '触发失效退出' },
				entry_conditions: [],
				hold_conditions: [duplicateText],
				avoid_conditions: [],
				invalidation: '',
				position_hint: '仅为研究条件，未指定账户仓位',
			},
			research_report: {
				headline: '拐点成立',
				thesis: { text: '主判断', kind: 'inference', source_ids: ['m-price'] },
				support: [], counter: [], alternatives: [],
				main_conflict: '存货待核验',
				evidence_level: 'sufficient',
				limitations: [],
				conditions: [], invalidation_ids: [], scenarios: [],
				decision: {
					status: 'conditional', mode: 'non_short', horizon: 'medium',
					new_position: '等待右侧确认', existing_position: duplicateText, reason: '左侧修复',
					price_plan: { entry_anchor: 'last_close', stop_anchor: 'range_low', target_anchor: 'ma120', reason: '技术参考', source_ids: ['m-price'] },
				},
				baseline_relation: 'disagree', baseline_reason: '周期不同',
				snapshot_id: 'snap-1', snapshot_version: 1, prompt_version: 'v1',
				request: { symbol: '688220.SH', purpose: 'holding', horizon: 'medium', cost_price: 77, analysis_level: 'deep' },
				model: 'test-model', generated_at: '2026-12-29T11:39:50Z', cutoff_at: '2026-12-29T11:30:00Z',
				sources: [], anchors: [], questions: [], attempts: [], validation: 'references_checked', validation_notes: [],
			},
		} as unknown as StockAIAnalysis;
		const html = renderToStaticMarkup(<ActionPlanPanel analysis={analysis} />);
		expect(html).not.toContain('置信度 0%');
		expect(html).toContain('证据较充分');
		expect(html).toContain('中期趋势');
		expect(html).not.toContain('>medium<');
		expect(html).toContain('技术压力参考');
		// duplicateText appears once in panel header <h3> and once in hold card reason, NOT twice inside the hold card.
		expect(html.split(duplicateText).length - 1).toBe(2);
	});
});
