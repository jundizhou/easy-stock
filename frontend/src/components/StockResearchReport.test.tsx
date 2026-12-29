import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vitest';
import type { StockAIAnalysis } from '../lib/backend';
import { conditionStatusLabel, isResearchRunning, researchConditionValue, researchPlanText, safeResearchURL, type ResearchReport } from '../lib/stock-research';
import { StockResearchOptions, StockResearchProgress, StockResearchReportView } from './StockResearchReport';
import { StockResearchTradingLogic } from './StockResearchTradingLogic';

const report: ResearchReport = {
	headline:'证据不足，保留观察', thesis:{text:'主判断只是研究解释',kind:'inference',source_ids:['m-price']}, support:[],counter:[],alternatives:[],main_conflict:'缺少业务兑现证据',evidence_level:'insufficient',limitations:['缺少资料不等于没有风险'],conditions:[{id:'c1',text:'失效时停止沿用判断',metric:'close',operator:'lte',anchor_id:'ma20',threshold:10,window:'next_close',source_ids:['m-price'],status:'pending'}],invalidation_ids:['c1'],scenarios:[],decision:{status:'no_plan',mode:'non_short',horizon:'swing',new_position:'暂不形成新仓计划',existing_position:'重新核实风险',reason:'证据不足',price_plan:null},baseline_relation:'disagree',baseline_reason:'历史强势不能推断未来',snapshot_id:'snapshot-123',snapshot_version:2,prompt_version:'stock-research-v1',request:{symbol:'600519.SH',purpose:'holding',horizon:'swing',cost_price:11},model:'fixture-model',generated_at:'2026-09-08T14:00:00Z',cutoff_at:'2026-09-08T13:00:00Z',sources:[{id:'m-price',kind:'calculation',title:'计算资料',content:'价格统计',provider:'fixture',captured_at:'2026-09-08T13:00:00Z',time_status:'dated'}],anchors:[{id:'ma20',price:10,label:'20日均价',source_id:'m-price',as_of:'2026-09-08'}],questions:[],attempts:[],validation:'references_checked',validation_notes:['不是语义准确性认证'],
};
const analysis = {name:'测试股票',symbol:'600519.SH',analysis_id:'analysis-123',scorecard:{overall:60},research_report:report} as StockAIAnalysis;

describe('Evidence-led stock research',()=>{
	it('keeps a specific AI logic candidate visible when price resonance is unverified',()=>{
		const logicReport: ResearchReport = {...report, trading_logic:{business:{text:'SoC芯片设计背景',kind:'fact',source_ids:['m-price']},mainlines:[{name:'端侧AI',explanation:{text:'端侧产品提供增长预期，价格驱动尚待核实',kind:'inference',source_ids:['m-price']},evidence_level:'limited',market_status:'unverified',gaps:['缺少相关同业的同期数据']}],secondary:[],catalysts:[{text:'新品研发进展，时间尚待核实',kind:'inference',source_ids:['m-price']}],gaps:[]}};
		const markup=renderToStaticMarkup(<StockResearchTradingLogic report={logicReport}/>);
		expect(markup).toContain('主线候选');
		expect(markup).toContain('端侧AI');
		expect(markup).toContain('盘面待验证');
		expect(markup).toContain('缺少相关同业的同期数据');
		expect(markup).toContain('主营背景');
		expect(markup).toContain('查看证据 m-price');
		expect(markup).not.toContain('暂无主炒共振');
		const text=researchPlanText({...analysis,research_report:logicReport});
		expect(text).toContain('主线候选 端侧AI');
		expect(text).toContain('盘面待验证');
		expect(text).toContain('催化事件：新品研发进展');
	});
	it('explains that old reports need fresh analysis without inventing a new mainline',()=>{
		const markup=renderToStaticMarkup(<StockResearchTradingLogic report={report}/>);
		expect(markup).toContain('本报告未保存结构化近期逻辑');
		expect(markup).not.toContain('端侧AI');
	});
	it('offers continuation only for incomplete tasks with saved stages',()=>{
		const job = {id:'a',status:'degraded',stage:'completed',message:'模型响应中断',request:report.request,started_at:'',updated_at:'',resume_available:true};
		const markup = renderToStaticMarkup(<StockResearchProgress job={job} onCancel={()=>{}} onResume={()=>{}} />);
		expect(markup).toContain('继续研究');
		expect(markup).not.toContain('停止本次研究');
		for (const current of [{...job,resume_available:false},{...job,status:'running'}]) {
			expect(renderToStaticMarkup(<StockResearchProgress job={current} onCancel={()=>{}} onResume={()=>{}} />)).not.toContain('继续研究');
		}
	});
	it('shows the concrete evidence gap in the report and copied text',()=>{
		const detailed = {...analysis, research_report:{...report, evidence_level:'limited', evidence_reasons:['股权转让价格和受让方身份尚未核实']}};
		const markup = renderToStaticMarkup(<StockResearchReportView analysis={detailed}/>);
		expect(markup).toContain('证据有限的原因');
		expect(markup).toContain('股权转让价格和受让方身份尚未核实');
		expect(researchPlanText(detailed)).toContain('证据评估依据：股权转让价格和受让方身份尚未核实');
	});
	it('explains historical reports using unresolved supplement questions',()=>{
		const historical = {...analysis, research_report:{...report, questions:[{question:'缺少季度收入构成',why:'影响业绩判断',tool:'source',query:'收入构成',status:'not_found'}]}};
		expect(renderToStaticMarkup(<StockResearchReportView analysis={historical}/>)).toContain('缺少季度收入构成');
	});
	it('keeps missing evidence and no-plan decisions visible without fabricated prices',()=>{
		const markup=renderToStaticMarkup(<StockResearchReportView analysis={analysis}/>);
		expect(markup).toContain('暂不形成交易计划');
		expect(markup).toContain('未取得直接反证，不代表不存在风险');
		expect(markup).toContain('与量化基线存在分歧');
		expect(markup).toContain('成本 11.00 元');
		expect(markup).not.toContain('stock-research-prices');
		expect(markup).not.toContain('胜率');
	});
	it('uses explicit data-insufficient/manual verification labels rather than forecast success',()=>{
		expect(conditionStatusLabel('unavailable')).toBe('数据不足');
		expect(conditionStatusLabel('manual_review')).toBe('需人工核实');
		expect(conditionStatusLabel('not_met')).toBe('窗口结束未满足');
		expect(researchConditionValue(report.conditions[0])).toBe('收盘价 ≤ 10.00 元');
	});
	it('exports the original report identity, evidence references and cutoff',()=>{
		const text=researchPlanText(analysis);
		expect(text).toContain('analysis-123');
		expect(text).toContain('snapshot-123 v2');
		expect(text).toContain(report.cutoff_at);
		expect(text).toContain('[m-price]');
		expect(text).not.toContain('压力参考：0');
	});
	it('limits source links to HTTP/HTTPS',()=>{
		expect(safeResearchURL('javascript:alert(1)')).toBeUndefined();
		expect(safeResearchURL('file:///etc/passwd')).toBeUndefined();
		expect(safeResearchURL('https://example.com/source')).toBe('https://example.com/source');
	});
	it('offers purpose and holding-cost controls with stable accessible labels',()=>{
		const html=renderToStaticMarkup(<StockResearchOptions purpose="holding" horizon="swing" cost="11" onPurpose={()=>{}} onHorizon={()=>{}} onCost={()=>{}}/>);
		expect(html).toContain('aria-label="持仓成本"');
		expect(html).toContain('aria-label="研究周期"');
	});
	it('does not mark a degraded or interrupted job successful',()=>{
		for(const status of ['degraded','interrupted','failed','cancelled']){
			expect(isResearchRunning({status})).toBe(false);
			const markup=renderToStaticMarkup(<StockResearchProgress job={{id:'a',status,stage:status,message:'未完成AI研究',request:report.request,started_at:'',updated_at:''}} onCancel={()=>{}}/>);
			expect(markup).toContain('未完成AI研究');
			expect(markup).not.toContain('停止本次研究');
		}
	});
	it('renders fundamental_only and proxy_supported trading logic badges and collapsible standard disclosures',()=>{
		const richReport: ResearchReport = {
			...report,
			evidence_level: 'sufficient',
			limitations: [],
			standard_disclosures: ['新闻与公告为有限检索结果；未检索到不能推断不存在风险'],
			trading_logic: {
				business: { text: '主营京沪高铁线路运输', kind: 'fact', source_ids: ['m-price'] },
				mainlines: [
					{ name: '京沪线客运盈利稳增', logic_type: 'fundamental', explanation: { text: '三季报稳健增长', kind: 'inference', source_ids: ['m-price'] }, evidence_level: 'sufficient', market_status: 'fundamental_only', gaps: [] },
					{ name: '公路铁路板块修复', logic_type: 'theme_sector', explanation: { text: '板块温和共振', kind: 'inference', source_ids: ['m-price'] }, evidence_level: 'sufficient', market_status: 'proxy_supported', gaps: [] },
				],
				secondary: [],
				catalysts: [],
				gaps: [],
			},
		};
		const logicMarkup = renderToStaticMarkup(<StockResearchTradingLogic report={richReport} />);
		expect(logicMarkup).toContain('基本面主线');
		expect(logicMarkup).toContain('行业样本参考');
		const reportMarkup = renderToStaticMarkup(<StockResearchReportView analysis={{ ...analysis, research_report: richReport }} />);
		expect(reportMarkup).not.toContain('信息缺口与限制');
		expect(reportMarkup).toContain('数据口径与研究边界');
		expect(reportMarkup).toContain('有限检索结果');
	});
	it('offers a deep-research supplement action when gaps or title-only notices remain',()=>{
		const standardLimited: ResearchReport = {
			...report,
			analysis_level: 'standard',
			evidence_level: 'limited',
			evidence_reasons: ['中期分红实施公告正文暂未取得'],
			sources: [{ id: 's-notice', kind: 'announcement', content_status: 'title_only', title: '分红公告', content: '分红公告', provider: 'eastmoney', captured_at: '2026-09-08T13:00:00Z', time_status: 'dated' }],
		};
		const standardMarkup = renderToStaticMarkup(<StockResearchReportView analysis={{ ...analysis, research_report: standardLimited }} onDeepen={() => {}} />);
		expect(standardMarkup).toContain('升级深度补证');
		const deepLimited: ResearchReport = { ...standardLimited, analysis_level: 'deep' };
		const deepMarkup = renderToStaticMarkup(<StockResearchReportView analysis={{ ...analysis, research_report: deepLimited }} onDeepen={() => {}} />);
		expect(deepMarkup).toContain('重新拉取并重评');
		// Core thesis must appear BEFORE the limited-evidence explanation panel.
		expect(deepMarkup.indexOf('核心判断')).toBeLessThan(deepMarkup.indexOf('证据有限的原因'));
		// When a deep report has NO unfetched title-only notices or failed supplement questions,
		// do not push a misleading refetch CTA for future/annual-report disclosures.
		const deepFutureOnly: ResearchReport = {
			...report,
			analysis_level: 'deep',
			evidence_level: 'limited',
			evidence_reasons: ['存货明细与跌价准备需待年报披露核验'],
			limitations: ['存货明细与跌价准备需待年报披露核验'],
			sources: [{ id: 's-body', kind: 'announcement', content_status: 'body_excerpt', title: '三季报公告', content: '三季报正文摘要内容', provider: 'eastmoney', captured_at: '2026-09-08T13:00:00Z', time_status: 'dated' }],
			questions: [],
		};
		const futureMarkup = renderToStaticMarkup(<StockResearchReportView analysis={{ ...analysis, research_report: deepFutureOnly }} onDeepen={() => {}} />);
		expect(futureMarkup).not.toContain('重新拉取并重评');
		expect(futureMarkup.split('存货明细与跌价准备需待年报披露核验').length - 1).toBe(1);
	});
	it('renders valuation archetype, SOTP segments, quarterly inflection table, and buy-side red flags', () => {
		const buysideReport: ResearchReport = {
			...report,
			evidence_level: 'sufficient',
			limitations: [],
			valuation_snapshot: {
				current_price: 74,
				total_market_cap: 309.54e8,
				float_market_cap: 309.54e8,
				implied_shares: 418297297,
				price_per_100yi_cap: 23.91,
				revenue_ttm: 47.51e8,
				ps_ttm: 6.52,
				ev: 286.64e8,
				ev_sales_ttm: 6.03,
				pe_ttm_negative: true,
				pb: 5.16,
				net_cash: 22.90e8,
				peers: { peer_group: '行业：半导体', sample_count: 10, pb_median: 8.0 },
				archetype: {
					key: 'high_rd_growth',
					label: '高研发硬科技 / 成长拐点型',
					primary_methods: ['PS-TTM / EV/Sales', '分部估值（SOTP）'],
					rationale: '高研发投入导致静态PE失真',
					key_checkpoints: ['单季扣非转正'],
					pitfalls: ['避免静态PE误杀'],
				},
				definition: '客观计算',
			},
			valuation: {
				archetype: '高研发硬科技 / 成长拐点型',
				method: 'PS-TTM / EV/Sales + 分部估值（SOTP）',
				method_rationale: '扭亏初期宜按PS与分部毛利结构拆解估值',
				current_summary: '总市值309.54亿，PS-TTM 6.52x，EV/Sales 6.03x',
				peer_comparison: 'PB 5.16x 低于半导体样本中位数 8.00x',
				segments: [{ name: '芯片定制业务', revenue_share: '13.1%', gross_margin: '37.0%', valuation_lens: 'AI ASIC高弹性引擎', source_ids: ['m-price'] }],
				scenario_bands: [{ key: 'optimistic', label: '乐观弹性', horizon_basis: '12-24个月远期条件情景', valuation: '远期PS 7.5-8.5x / SOTP加总', implied_cap: '480-540亿元', implied_price: '115-129元', assumptions: '假设若2027营收延续30%增速且ASIC交付放量', source_ids: ['m-price'] }],
				source_ids: ['m-price'],
			},
			segments: {
				product_report_date: '2026-06-30',
				has_margin_dispersion: true,
				products: [
					{ symbol: '688220.SH', classification: 'product', report_date: '2026-06-30', name: '蜂窝基带芯片', revenue: 18.2e8, revenue_ratio: 68.0, gross_margin: 21.5 },
					{ symbol: '688220.SH', classification: 'product', report_date: '2026-06-30', name: '芯片定制业务', revenue: 8.6e8, revenue_ratio: 32.0, gross_margin: 37.0 },
				],
			},
			financial_signals: {
				latest_report_date: '2026-09-30',
				quarterly: [
					{ quarter: '2026Q3', report_date: '2026-09-30', revenue: 13.63e8, revenue_yoy: 34.5, net_profit: 2.08e8, deducted_net_profit: 1.44e8, research_ratio: 21.6, cumulative_gross_margin: 30.8 },
					{ quarter: '2026Q2', report_date: '2026-06-30', revenue: 11.20e8, revenue_yoy: 22.0, net_profit: -0.42e8, deducted_net_profit: -0.68e8, research_ratio: 24.8, cumulative_gross_margin: 28.4 },
				],
				signals: ['2026Q3单季扣非归母净利转正至1.44亿元（盈利拐点信号）'],
				definition: '单季拆分',
			},
			red_flags: [{ title: '存货同比+70%的跌价风险', category: 'financial', severity: 'high', detail: '期末存货26.13亿，占滚动营收55%', verification_metric: '年报存货跌价计提小于2亿且去化顺畅', source_ids: ['m-price'] }],
		};
		const html = renderToStaticMarkup(<StockResearchReportView analysis={{ ...analysis, research_report: buysideReport }} />);
		expect(html).toContain('PS-TTM / EV/Sales + 分部估值（SOTP）');
		expect(html).toContain('亏损/不适用');
		expect(html).toContain('6.52x');
		expect(html).toContain('6.03x');
		expect(html).toContain('芯片定制业务');
		expect(html).toContain('AI ASIC高弹性引擎');
		expect(html).toContain('rviz-sotp-card');
		expect(html).toContain('rviz-chart-card');
		expect(html).toContain('单季营收 vs 单季扣非净利');
		expect(html).toContain('2026Q3');
		expect(html).toContain('1.44 亿');
		expect(html).toContain('存货同比+70%的跌价风险');
		expect(html).toContain('年报存货跌价计提小于2亿且去化顺畅');
		expect(html).toContain('每100亿市值约合 23.91 元/股');
		expect(html).toContain('115-129元');
		expect(html).toContain('对应市值 480-540亿元');
		expect(html).toContain('12-24个月远期条件情景');
		const exported = researchPlanText({ ...analysis, research_report: buysideReport });
		expect(exported).toContain('估值方法（高研发硬科技 / 成长拐点型）');
		expect(exported).toContain('条件参考价 115-129元');
		expect(exported).toContain('隐含市值 480-540亿元');
		expect(exported).toContain('买方排雷 [high] 存货同比+70%的跌价风险');
	});
});
