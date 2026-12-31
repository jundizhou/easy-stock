import { describe, expect, it } from 'vitest';
import { moduleLabels } from './TokenUsageWorkspace';

describe('Token 统计模块中文映射', () => {
	it('为所有后端用量模块提供中文名称（含个股联网补证）', () => {
		const expectedModules = [
			'ai-chat',
			'cockpit-patrol',
			'stock-analysis',
			'stock-analysis-web-supplement',
			'portfolio-inspection',
			'portfolio-optimization',
			'portfolio-expectation',
			'ladder-theme-ai',
			'review-diary',
			'review-collection',
			'review-normalization',
			'review-analysis',
			'review-summary',
			'review-validation',
			'review-legacy',
			'settings-model-test',
			'other',
			'market-overview',
			'mastery',
			'trader-model-xuezong',
		];
		for (const key of expectedModules) {
			expect(moduleLabels[key], `missing Chinese label for ${key}`).toBeTruthy();
			expect(moduleLabels[key]).toMatch(/[\u4e00-\u9fa5]/);
		}
		expect(moduleLabels['stock-analysis-web-supplement']).toBe('个股联网补证');
		expect(moduleLabels['trader-model-xuezong']).toBe('游资模型·学总看市场');
	});
});
