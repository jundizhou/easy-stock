import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vitest';
import type { PortfolioInspectionReport, PortfolioOptimizationJob, PortfolioOptimizationPlan } from '../lib/backend';
import { formatOptimizationBlindLabels, partitionOptimizationLimitations, portfolioScoringVersion } from '../lib/portfolio-optimization';
import { PortfolioAIReportView } from './PortfolioAIReport';
import { OptimizationPlan, OptimizationPrimaryResult } from './PortfolioOptimizationReport';

function report(score: number): PortfolioInspectionReport {
 return {
  id: 'score-fixture', algorithm_version: portfolioScoringVersion, generated_at: '2026-10-09T10:04:48Z',
  profile: { label: '均衡' }, request: { horizon: 'swing', holdings: [{ symbol: '600001.SH', name: '测试持仓', weight_percent: 80 }] },
  holdings: [], metrics: { total_position_percent: 80, cash_percent: 20 },
  conclusion: {
   score_available: true, total_score: score, risk_level: '中', executive_summary: '巡检结论',
   dimensions: ['holding_logic','portfolio_structure','risk_capacity','strategy_fit'].map((key,i) => ({key,label:key,score,weight:[35,25,25,15][i],reason:'评分依据',evidence_refs:[]})),
  },
 } as unknown as PortfolioInspectionReport;
}

function fixture(inspection = 66, original = 59, target = 75) {
 const plan: PortfolioOptimizationPlan = {
  name: '评分对比', status: 'conditional', target: report(target).request!.holdings,
  checks: {valid:true,total_position_percent:80,cash_percent:20,sold_percent:0,bought_percent:0,retained_percent:80,replacement_ratio_percent:0,maximum_replacement_ratio_percent:70,change_budget_mode:'replacement_share',errors:[]},
  allocations: [], improvements: [], original_comparison: report(original), target_comparison: report(target), assessment_order: 'original_first',
  assessment: {accepted:true,reason:'优化结论',original_issue:'集中风险',tradeoffs:[],residual_risks:[],evidence_refs:[]},
 };
 const job = {source_report:report(inspection),results:[],plans:[plan]} as unknown as PortfolioOptimizationJob;
 return {job,plan};
}

function render({job,plan}: ReturnType<typeof fixture>) {
 return renderToStaticMarkup(<PortfolioAIReportView report={job.source_report} onNew={() => {}} onRefresh={() => {}} onOpenStockAnalysis={() => {}}
  afterSummary={<OptimizationPlan job={job} plan={plan} selected={false} applyBusy={false} onApply={() => {}} onOpenStockAnalysis={() => {}}/>}/>);
}

describe('portfolio optimization score provenance', () => {
 it('distinguishes the inspection score from the paired review and its improvement', () => {
  const data=fixture();
  const before=JSON.stringify(data);
  const html=render(data);
  expect(html).toContain('<span>巡检综合评分</span><strong>66<small>/ 100</small>');
  expect(html).toContain('巡检综合评分：66 分；原持仓优化复评分：59 分');
  expect(html).toContain('59<small>优化复评分</small>');
  expect(html).toContain('75<small>优化复评分</small>');
  expect(html).toContain('本次优化复评 59 → 75 分 · 本次优化改善 +16 分');
  expect(html).not.toContain('本次优化改善 +9 分');
  expect(html.indexOf('评分来源说明')).toBeLessThan(html.indexOf('原持仓与建议持仓对比'));
  expect(html.indexOf('原持仓与建议持仓对比')).toBeLessThan(html.indexOf('查看评分对比与调仓依据'));
  expect(JSON.stringify(data)).toBe(before);
 });
 it('does not turn a missing inspection score into a new improvement baseline', () => {
  const data=fixture();data.job.source_report.conclusion.score_available=false;
  const html=render(data);
  expect(html).toContain('巡检综合评分：暂无有效评分');
  expect(html).toContain('本次优化改善 +16 分');
 });
 it('keeps the review provenance even when both evaluations agree', () => {
  const html=render(fixture(66,66,75));
  expect(html).toContain('巡检综合评分：66 分；原持仓优化复评分：66 分');
  expect(html).toContain('本次优化改善 +9 分');
 });
 it('preserves a valid zero in the review comparison', () => {
  const html=render(fixture(66,0,75));
  expect(html).toContain('原持仓优化复评分：0 分');
  expect(html).toContain('0<small>优化复评分</small>');
  expect(html).toContain('本次优化改善 +75 分');
 });
 it('does not promote failed, pending or unverifiable reviews into score cards', () => {
  for (const update of [
   (p:PortfolioOptimizationPlan) => {p.status='invalid_review';},
   (p:PortfolioOptimizationPlan) => {p.status='pending_review';},
   (p:PortfolioOptimizationPlan) => {p.assessment=undefined;},
   (p:PortfolioOptimizationPlan) => {p.original_comparison.conclusion.score_available=false;},
   (p:PortfolioOptimizationPlan) => {p.target_comparison.conclusion.total_score=99;},
   (p:PortfolioOptimizationPlan) => {p.original_comparison.algorithm_version='portfolio-ai-score-v3';},
  ]) {
   const data=fixture();update(data.plan);const html=render(data);
   expect(html).not.toContain('portfolio-comparison-score');
   expect(html).not.toContain('本次优化改善');
  }
 });
});


describe('backend optimization applicability', () => {
 it('shows a newer accepted prompt version without a frontend version list', () => {
  const {job}=fixture();job.selected_plan=0;job.model_prompt_version='portfolio-optimization-prompts-v36';job.result_status={viewable:true,applicable:true,reasons:[]};
  const html=renderToStaticMarkup(<OptimizationPrimaryResult job={job} applyBusy={false} onApply={() => {}} onApplyToPlan={() => {}} onOpenStockAnalysis={() => {}}/>);
  expect(html).toContain('持仓优化结果');expect(html).toContain('应用到原方案');expect(html).not.toContain('本次未生成调整方案');
 });
 it('keeps old selected plans viewable while application is unavailable', () => {
  const {job}=fixture();job.selected_plan=0;job.model_prompt_version='old';job.result_status={viewable:true,applicable:false,reasons:['历史方案仍可查看']};
  const html=renderToStaticMarkup(<OptimizationPrimaryResult job={job} applyBusy={false} onApply={() => {}} onOpenStockAnalysis={() => {}}/>);
  expect(html).toContain('持仓优化结果');expect(html).toContain('历史方案仍可查看');expect(html).not.toContain('应用到原方案');expect(html).not.toContain('本次未生成调整方案');
 });
 it('fails closed for application when an older backend omits status', () => {
  const {job}=fixture();job.selected_plan=0;
  const html=renderToStaticMarkup(<OptimizationPrimaryResult job={job} applyBusy={false} onApply={() => {}} onOpenStockAnalysis={() => {}}/>);
  expect(html).toContain('持仓优化结果');expect(html).not.toContain('使用该方案发起新巡检');
 });
 it('distinguishes review_invalid from unchanged outcomes and falls back when source_report.request is absent', () => {
  const {job, plan} = fixture();
  job.source_report = { ...job.source_report, request: undefined, holdings: [{ holding: { symbol: '600001.SH', name: '测试持仓', weight_percent: 80 } }] } as unknown as PortfolioInspectionReport;
  const planHtml = renderToStaticMarkup(<OptimizationPlan job={job} plan={plan} selected={false} applyBusy={false} onApply={() => {}} onOpenStockAnalysis={() => {}}/>);
  expect(planHtml).toContain('测试持仓');

  const invalidJob = { ...job, status: 'succeeded', outcome: 'review_invalid', outcome_reason: '复评引用未通过', selected_plan: undefined } as unknown as PortfolioOptimizationJob;
  const invalidHtml = renderToStaticMarkup(<OptimizationPrimaryResult job={invalidJob} applyBusy={false} onApply={() => {}} onOpenStockAnalysis={() => {}}/>);
  expect(invalidHtml).toContain('复评无效');
  expect(invalidHtml).toContain('独立复评无效，原持仓未调整');

  const unchangedJob = { ...job, status: 'succeeded', outcome: 'unchanged', selected_plan: undefined } as unknown as PortfolioOptimizationJob;
  const unchangedHtml = renderToStaticMarkup(<OptimizationPrimaryResult job={unchangedJob} applyBusy={false} onApply={() => {}} onOpenStockAnalysis={() => {}}/>);
  expect(unchangedHtml).toContain('评估完成 · 未调整');
 });
});

describe('portfolio optimization readability helpers', () => {
 it('translates blind review A/B aliases without corrupting stock domain terms', () => {
  expect(formatOptimizationBlindLabels('A分散更优且无经营反证，相比B降低集中风险', 'target_first'))
   .toBe('建议组合分散更优且无经营反证，相比原组合降低集中风险');
  expect(formatOptimizationBlindLabels('方案A牺牲部分弹性，组合B保留原结构', 'original_first'))
   .toBe('原组合牺牲部分弹性，建议组合保留原结构');
  expect(formatOptimizationBlindLabels('A在A股消费板块的B端业务与A+H、ATR、PB、AI、B2B及A类份额均优于B', 'target_first'))
   .toBe('建议组合在A股消费板块的B端业务与A+H、ATR、PB、AI、B2B及A类份额均优于原组合');
  expect(formatOptimizationBlindLabels('A/B盲评结论保留，A 股估值合理', 'target_first'))
   .toBe('A/B盲评结论保留，A 股估值合理');
  expect(formatOptimizationBlindLabels('A分散更优', undefined)).toBe('A分散更优');
 });

 it('renders translated blind review copy in OptimizationPlan without mutating input data', () => {
  const data = fixture();
  data.plan.assessment_order = 'target_first';
  data.plan.assessment = {
   accepted: true,
   preferred_configuration: 'a',
   reason: 'A分散更优，A股核心标的权重高于B',
   original_issue: 'B集中度偏高',
   tradeoffs: ['A牺牲部分短期弹性'],
   residual_risks: ['A的ATR波动仍需跟踪'],
   evidence_refs: [],
  };
  const before = JSON.stringify(data);
  const html = render(data);
  expect(html).toContain('建议组合分散更优，A股核心标的权重高于原组合');
  expect(html).toContain('原组合集中度偏高');
  expect(html).toContain('建议组合牺牲部分短期弹性');
  expect(html).toContain('建议组合的ATR波动仍需跟踪');
  expect(html).toContain('独立盲评已映射为「原组合」与「建议组合」（本轮盲评顺序：建议组合在先）');
  expect(JSON.stringify(data)).toBe(before);
 });

 it('separates engineering telemetry lines from investment limitations', () => {
  const result = partitionOptimizationLimitations([
   '建议仅为目标比例，不生成实际成交股数',
   '已启用局部纠错：每个操作最多4次，同一错误连续3次停止；成功条目独立保存',
   '纯代码筛选：最多检查80只股票',
   '600519.SH候选研究失败，已排除',
  ]);
  expect(result.investment).toEqual([
   '建议仅为目标比例，不生成实际成交股数',
   '600519.SH候选研究失败，已排除',
  ]);
  expect(result.diagnostics).toEqual([
   '已启用局部纠错：每个操作最多4次，同一错误连续3次停止；成功条目独立保存',
   '纯代码筛选：最多检查80只股票',
  ]);
 });
});
