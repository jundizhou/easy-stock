export type VizTone = 'default' | 'primary' | 'positive' | 'negative' | 'warning' | 'muted';
export type VizAccentColor = 'teal' | 'blue' | 'amber' | 'purple' | 'rose' | 'slate';

export type ResearchVizKpi = {
	label: string;
	value: string;
	sub?: string;
	tone?: VizTone;
	subTone?: VizTone;
};

export type ResearchVizSotpItem = {
	name: string;
	value: string;
	share?: number;
	formula?: string;
	color?: VizAccentColor;
};

export type ResearchVizSotp = {
	title: string;
	subtitle?: string;
	footer?: string;
	items: ResearchVizSotpItem[];
};

export type ResearchVizChartPoint = {
	label: string;
	bar?: number;
	line?: number;
	barLabel?: string;
	lineLabel?: string;
	highlight?: boolean;
};

export type ResearchVizChart = {
	title: string;
	subtitle?: string;
	unit?: string;
	lineUnit?: string;
	barName?: string;
	lineName?: string;
	points: ResearchVizChartPoint[];
};

export type ResearchVizScenario = {
	key: 'bear' | 'base' | 'bull';
	label: string;
	valuation: string;
	multiple?: string;
	assumptions: string;
	trigger?: string;
};

export type ResearchVizSpec = {
	title?: string;
	subtitle?: string;
	kpis?: ResearchVizKpi[];
	sotp?: ResearchVizSotp;
	chart?: ResearchVizChart;
	scenarios?: ResearchVizScenario[];
};

const VALID_TONES = new Set<VizTone>(['default', 'primary', 'positive', 'negative', 'warning', 'muted']);
const VALID_COLORS: VizAccentColor[] = ['teal', 'blue', 'amber', 'purple', 'rose', 'slate'];

function cleanString(value: unknown, maxLen = 200): string {
	if (typeof value === 'number' && Number.isFinite(value)) return String(value);
	if (typeof value !== 'string') return '';
	const trimmed = value.trim();
	return trimmed.length > maxLen ? `${trimmed.slice(0, maxLen)}…` : trimmed;
}

function parseLooseNumber(value: unknown): number | undefined {
	if (typeof value === 'number' && Number.isFinite(value)) return value;
	if (typeof value !== 'string') return undefined;
	const cleaned = value.replace(/,/g, '').trim();
	const match = cleaned.match(/[+-]?\d+(?:\.\d+)?/);
	if (!match) return undefined;
	const parsed = Number(match[0]);
	return Number.isFinite(parsed) ? parsed : undefined;
}

function normalizeTone(value: unknown, fallback: VizTone = 'default'): VizTone {
	const raw = cleanString(value, 24).toLowerCase();
	if (VALID_TONES.has(raw as VizTone)) return raw as VizTone;
	if (raw === 'green' || raw === 'up' || raw === 'teal' || raw === 'bull') return 'positive';
	if (raw === 'red' || raw === 'down' || raw === 'danger' || raw === 'bear') return 'negative';
	if (raw === 'blue' || raw === 'accent' || raw === 'info') return 'primary';
	if (raw === 'amber' || raw === 'orange' || raw === 'yellow') return 'warning';
	if (raw === 'gray' || raw === 'grey' || raw === 'subtle') return 'muted';
	return fallback;
}

function normalizeColor(value: unknown, index: number): VizAccentColor {
	const raw = cleanString(value, 24).toLowerCase();
	if ((VALID_COLORS as string[]).includes(raw)) return raw as VizAccentColor;
	if (raw === 'green' || raw === 'emerald') return 'teal';
	if (raw === 'orange' || raw === 'yellow' || raw === 'gold') return 'amber';
	if (raw === 'red' || raw === 'pink') return 'rose';
	if (raw === 'indigo' || raw === 'violet') return 'purple';
	return VALID_COLORS[index % VALID_COLORS.length];
}

/**
 * Strips single-line // comments (outside string literals) and trailing commas
 * so slightly imperfect LLM JSON still parses cleanly without throwing.
 */
function sanitizeLooseJSON(raw: string): string {
	let text = raw.trim();
	if (text.startsWith('```')) {
		text = text.replace(/^```[a-zA-Z0-9_-]*\s*/, '').replace(/\s*```$/, '').trim();
	}
	const firstBrace = text.indexOf('{');
	const lastBrace = text.lastIndexOf('}');
	if (firstBrace >= 0 && lastBrace > firstBrace) {
		text = text.slice(firstBrace, lastBrace + 1);
	}
	// Strip // comments outside double-quoted strings.
	let out = '';
	let inString = false;
	let escaped = false;
	for (let i = 0; i < text.length; i += 1) {
		const ch = text[i];
		if (inString) {
			out += ch;
			if (escaped) {
				escaped = false;
			} else if (ch === '\\') {
				escaped = true;
			} else if (ch === '"') {
				inString = false;
			}
			continue;
		}
		if (ch === '"') {
			inString = true;
			out += ch;
			continue;
		}
		if (ch === '/' && text[i + 1] === '/') {
			while (i < text.length && text[i] !== '\n') i += 1;
			if (i < text.length) out += '\n';
			continue;
		}
		if (ch === '/' && text[i + 1] === '*') {
			i += 2;
			while (i < text.length && !(text[i] === '*' && text[i + 1] === '/')) i += 1;
			i += 1;
			continue;
		}
		out += ch;
	}
	// Remove trailing commas before closing } or ].
	return out.replace(/,\s*([}\]])/g, '$1').trim();
}

function normalizeKpis(raw: unknown): ResearchVizKpi[] | undefined {
	if (!Array.isArray(raw)) return undefined;
	const items: ResearchVizKpi[] = [];
	for (const entry of raw) {
		if (!entry || typeof entry !== 'object') continue;
		const row = entry as Record<string, unknown>;
		const label = cleanString(row.label ?? row.title ?? row.name, 60);
		const value = cleanString(row.value ?? row.metric, 48);
		if (!label || !value) continue;
		const sub = cleanString(row.sub ?? row.subtitle ?? row.delta ?? row.hint, 100) || undefined;
		const defaultSubTone: VizTone = sub?.startsWith('▲') || sub?.startsWith('+')
			? 'positive'
			: sub?.startsWith('▼')
				? 'negative'
				: 'muted';
		items.push({
			label,
			value,
			sub,
			tone: normalizeTone(row.tone ?? row.color, 'default'),
			subTone: normalizeTone(row.subTone ?? row.sub_tone ?? row.deltaTone, defaultSubTone),
		});
		if (items.length >= 6) break;
	}
	return items.length > 0 ? items : undefined;
}

function normalizeSotp(raw: unknown): ResearchVizSotp | undefined {
	if (!raw || typeof raw !== 'object') return undefined;
	const obj = raw as Record<string, unknown>;
	const rawItems = Array.isArray(obj.items) ? obj.items : Array.isArray(obj.segments) ? obj.segments : null;
	if (!rawItems || rawItems.length === 0) return undefined;
	const items: ResearchVizSotpItem[] = [];
	for (let i = 0; i < rawItems.length; i += 1) {
		const entry = rawItems[i];
		if (!entry || typeof entry !== 'object') continue;
		const row = entry as Record<string, unknown>;
		const name = cleanString(row.name ?? row.label ?? row.segment, 80);
		const value = cleanString(row.value ?? row.valuation ?? row.amount, 48);
		if (!name || !value) continue;
		const share = parseLooseNumber(row.share ?? row.percent ?? row.ratio ?? row.pct);
		items.push({
			name,
			value,
			share: share !== undefined ? Math.max(0, Math.min(100, share)) : undefined,
			formula: cleanString(row.formula ?? row.detail ?? row.note ?? row.notes, 160) || undefined,
			color: normalizeColor(row.color ?? row.accent, items.length),
		});
		if (items.length >= 8) break;
	}
	if (items.length === 0) return undefined;

	// If shares were omitted, infer proportional bar widths from numeric values.
	if (items.every((item) => item.share === undefined)) {
		const nums = items.map((item) => Math.max(0, parseLooseNumber(item.value) ?? 0));
		const total = nums.reduce((sum, n) => sum + n, 0);
		if (total > 0) {
			items.forEach((item, idx) => {
				item.share = Math.round((nums[idx] / total) * 100);
			});
		}
	}

	return {
		title: cleanString(obj.title ?? '分部估值拆解（SOTP）', 100) || '分部估值拆解（SOTP）',
		subtitle: cleanString(obj.subtitle ?? obj.description, 140) || undefined,
		footer: cleanString(obj.footer ?? obj.note, 160) || undefined,
		items,
	};
}

function normalizeChart(raw: unknown): ResearchVizChart | undefined {
	if (!raw || typeof raw !== 'object') return undefined;
	const obj = raw as Record<string, unknown>;
	const rawPoints = Array.isArray(obj.points) ? obj.points : Array.isArray(obj.data) ? obj.data : null;
	if (!rawPoints || rawPoints.length < 2) return undefined;
	const points: ResearchVizChartPoint[] = [];
	for (const entry of rawPoints) {
		if (!entry || typeof entry !== 'object') continue;
		const row = entry as Record<string, unknown>;
		const label = cleanString(row.label ?? row.period ?? row.x ?? row.name, 24);
		if (!label) continue;
		const bar = parseLooseNumber(row.bar ?? row.revenue ?? row.value ?? row.primary);
		const line = parseLooseNumber(row.line ?? row.profit ?? row.secondary);
		if (bar === undefined && line === undefined) continue;
		points.push({
			label,
			bar,
			line,
			barLabel: cleanString(row.barLabel ?? row.bar_label, 24) || undefined,
			lineLabel: cleanString(row.lineLabel ?? row.line_label, 24) || undefined,
			highlight: Boolean(row.highlight || row.accent),
		});
		if (points.length >= 12) break;
	}
	if (points.length < 2) return undefined;
	return {
		title: cleanString(obj.title ?? '核心财务趋势', 100) || '核心财务趋势',
		subtitle: cleanString(obj.subtitle ?? obj.description, 140) || undefined,
		unit: cleanString(obj.unit ?? obj.barUnit ?? obj.bar_unit, 20) || undefined,
		lineUnit: cleanString(obj.lineUnit ?? obj.line_unit, 20) || undefined,
		barName: cleanString(obj.barName ?? obj.bar_name ?? obj.primaryName, 36) || undefined,
		lineName: cleanString(obj.lineName ?? obj.line_name ?? obj.secondaryName, 36) || undefined,
		points,
	};
}

function normalizeScenarios(raw: unknown): ResearchVizScenario[] | undefined {
	if (!Array.isArray(raw)) return undefined;
	const items: ResearchVizScenario[] = [];
	for (const entry of raw) {
		if (!entry || typeof entry !== 'object') continue;
		const row = entry as Record<string, unknown>;
		const rawKey = cleanString(row.key ?? row.type ?? row.case, 24).toLowerCase();
		const label = cleanString(row.label ?? row.name ?? row.title, 48);
		let key: 'bear' | 'base' | 'bull' = 'base';
		if (rawKey === 'bear' || rawKey === 'conservative' || rawKey === 'pessimistic' || /保守|悲观|下限/.test(label)) {
			key = 'bear';
		} else if (rawKey === 'bull' || rawKey === 'optimistic' || rawKey === 'upside' || /乐观|弹性|上限/.test(label)) {
			key = 'bull';
		}
		const valuation = cleanString(row.valuation ?? row.target ?? row.value ?? row.range, 60);
		const assumptions = cleanString(row.assumptions ?? row.logic ?? row.description, 200);
		if (!valuation || !assumptions) continue;
		items.push({
			key,
			label: label || (key === 'bear' ? '保守情景' : key === 'bull' ? '乐观情景' : '基准情景'),
			valuation,
			multiple: cleanString(row.multiple ?? row.anchor, 40) || undefined,
			assumptions,
			trigger: cleanString(row.trigger ?? row.verify ?? row.condition ?? row.invalidation, 140) || undefined,
		});
		if (items.length >= 4) break;
	}
	return items.length > 0 ? items : undefined;
}

export function parseResearchVizSpec(raw: string): ResearchVizSpec | null {
	const sanitized = sanitizeLooseJSON(raw);
	if (!sanitized || !sanitized.startsWith('{')) return null;

	let parsed: unknown;
	try {
		parsed = JSON.parse(sanitized);
	} catch {
		return null;
	}
	if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) return null;
	const root = parsed as Record<string, unknown>;

	const spec: ResearchVizSpec = {
		title: cleanString(root.title, 100) || undefined,
		subtitle: cleanString(root.subtitle, 160) || undefined,
		kpis: normalizeKpis(root.kpis ?? root.kpi_grid ?? root.metrics),
		sotp: normalizeSotp(root.sotp ?? root.sotp_breakdown ?? root.breakdown),
		chart: normalizeChart(root.chart ?? root.combo_chart ?? root.trend),
		scenarios: normalizeScenarios(root.scenarios ?? root.scenario_cards ?? root.valuation_scenarios),
	};

	// Support explicit { blocks: [...] } structure as well.
	if (Array.isArray(root.blocks)) {
		for (const block of root.blocks) {
			if (!block || typeof block !== 'object') continue;
			const b = block as Record<string, unknown>;
			const type = cleanString(b.type, 32).toLowerCase();
			if ((type === 'kpi_grid' || type === 'kpis') && !spec.kpis) {
				spec.kpis = normalizeKpis(b.items ?? b.kpis);
			} else if ((type === 'sotp_breakdown' || type === 'sotp') && !spec.sotp) {
				spec.sotp = normalizeSotp(b);
			} else if ((type === 'combo_chart' || type === 'chart') && !spec.chart) {
				spec.chart = normalizeChart(b);
			} else if ((type === 'scenario_cards' || type === 'scenarios') && !spec.scenarios) {
				spec.scenarios = normalizeScenarios(b.items ?? b.scenarios);
			}
		}
	}

	// Support single-block top-level { type: "..." }
	if (!spec.kpis && !spec.sotp && !spec.chart && !spec.scenarios && typeof root.type === 'string') {
		const type = root.type.toLowerCase();
		if (type === 'kpi_grid' || type === 'kpis') spec.kpis = normalizeKpis(root.items ?? root.kpis);
		if (type === 'sotp_breakdown' || type === 'sotp') spec.sotp = normalizeSotp(root);
		if (type === 'combo_chart' || type === 'chart') spec.chart = normalizeChart(root);
		if (type === 'scenario_cards' || type === 'scenarios') spec.scenarios = normalizeScenarios(root.items ?? root.scenarios);
	}

	if (!spec.kpis && !spec.sotp && !spec.chart && !spec.scenarios) return null;
	return spec;
}
