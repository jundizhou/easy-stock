import type { PortfolioInspectionReport } from './backend';

export const portfolioScoringVersion = 'portfolio-ai-score-v5';
export const targetPortfolioOptimizationScore = 70;
export const minimumPortfolioOptimizationScore = 65;

export function verifiedOptimizationScore(conclusion?: PortfolioInspectionReport['conclusion']): number | undefined {
 if (!conclusion?.score_available || typeof conclusion.total_score !== 'number' || conclusion.dimensions?.length!==4) return undefined;
 const weights: Record<string,number>={holding_logic:35,portfolio_structure:25,risk_capacity:25,strategy_fit:15};
 const seen=new Set<string>();let total=0;
 for (const d of conclusion.dimensions) {
  if (!weights[d.key] || seen.has(d.key) || !Number.isInteger(d.score) || d.score===null || d.score===undefined || d.score<0 || d.score>100) return undefined;
  seen.add(d.key);total+=d.score*weights[d.key]/100;
 }
 const score=Math.round(total);
 return score===conclusion.total_score ? score : undefined;
}

export function qualifiedOptimizationScore(conclusion: PortfolioInspectionReport['conclusion'], original?: PortfolioInspectionReport['conclusion']) {
 const score=verifiedOptimizationScore(conclusion);
 if(score===undefined || score<minimumPortfolioOptimizationScore) return false;
 if(score>=targetPortfolioOptimizationScore) return true;
 const before=verifiedOptimizationScore(original);
 return before!==undefined && score-before>=5 && conclusion.dimensions!.every((d) => d.score!==null && d.score!==undefined && d.score>=50);
}

export function optimizationCandidateSource(source: string) {
 if (source.startsWith('industry_startup:')) return `行业初启 · ${source.slice('industry_startup:'.length)}`;
 if (source === 'user_industry_startup') return '用户候选 · 行业初启筛选';
 if (source.startsWith('recent_research:') || source === 'recent_research') return '24小时内个股研究';
 if (source.startsWith('industry_momentum:')) return `行业动量 · ${source.slice('industry_momentum:'.length)}`;
 if (source === 'catalog_liquidity_diversity') return '市场目录 · 流动性与行业覆盖';
 if (source === 'catalog_liquidity') return '市场目录 · 流动性筛选';
 if (source === 'user_catalog') return '用户指定候选';
 if (source === 'user_input_unverified') return '用户指定候选 · 目录待确认';
 return '候选目录';
}
export function optimizationLiquiditySource(source?: string) {
 if (!source) return '成交数据尚未核验';
 const kind = source.endsWith(':realtime') ? '实时行情' : '日线数据';
 const provider = source.split(':')[0];
 const label = ({sina:'新浪',eastmoney:'东方财富'} as Record<string,string>)[provider];
 return `${label ? `${label} · ` : ''}${kind}`;
}

// Only same-rubric, independently recomputed scores describe this improvement.
export function portfolioScoreImprovement(original: PortfolioInspectionReport, target: PortfolioInspectionReport): number | undefined {
 if (original.algorithm_version !== portfolioScoringVersion || target.algorithm_version !== portfolioScoringVersion) return undefined;
 const before = verifiedOptimizationScore(original.conclusion), after = verifiedOptimizationScore(target.conclusion);
 return before === undefined || after === undefined ? undefined : after - before;
}

// Blind review uses A/B aliases during LLM inference to prevent confirmation
// bias. Translate standalone A/B references into user-readable portfolio labels
// at display time without mutating stored data or corrupting stock terms like
// A股, B股, A+H, A/B, ATR, AI, PB, B端, ToB, or A类.
export function formatOptimizationBlindLabels(text?: string, assessmentOrder?: string): string {
 if (!text) return '';
 if (assessmentOrder !== 'target_first' && assessmentOrder !== 'original_first') return text;
 const labelA = assessmentOrder === 'target_first' ? '建议组合' : '原组合';
 const labelB = assessmentOrder === 'target_first' ? '原组合' : '建议组合';
 const mapped = text.replace(/(组合|配置|方案)\s*([AB])(?!\s*股|[A-Za-z0-9_.+\-/类级端轮版型])/g, (_, _prefix: string, letter: string) => (letter === 'A' ? labelA : labelB));
 return mapped.replace(/(?<![A-Za-z0-9_.+\-/])([AB])(?!\s*股|[A-Za-z0-9_.+\-/类级端轮版型])/g, (_, letter: string) => (letter === 'A' ? labelA : labelB));
}

const diagnosticLimitationMarkers = [
 '已启用局部纠错',
 '纯代码筛选',
 '完整权重补丁',
 '模型股票列表提前闭合',
 '模型股票行引用结尾',
 '模型修复沿用已声明列格式',
 '恢复时校验规则',
];

export function partitionOptimizationLimitations(limitations?: string[]): { investment: string[]; diagnostics: string[] } {
 const investment: string[] = [];
 const diagnostics: string[] = [];
 for (const item of limitations || []) {
  const trimmed = item.trim();
  if (!trimmed) continue;
  if (diagnosticLimitationMarkers.some((marker) => trimmed.includes(marker))) {
   diagnostics.push(trimmed);
  } else {
   investment.push(trimmed);
  }
 }
 return { investment, diagnostics };
}
