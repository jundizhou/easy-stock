import { useRef, useState } from 'react';
import { Download, LoaderCircle } from 'lucide-react';
import type {
	ResearchVizChart,
	ResearchVizKpi,
	ResearchVizScenario,
	ResearchVizSotp,
	ResearchVizSpec,
} from '../lib/research-viz';
import './research-viz.css';

const BAR_PALETTE: Record<string, string> = {
	teal: '#0d9488',
	blue: '#2563eb',
	amber: '#d97706',
	purple: '#7c3aed',
	rose: '#e11d48',
	slate: '#475569',
};

function formatCompactNumber(value: number, signed = false): string {
	const abs = Math.abs(value);
	const formatted = abs >= 100 ? value.toFixed(0) : abs >= 10 ? value.toFixed(1) : value.toFixed(2).replace(/\.?0+$/, '');
	if (signed && value > 0) return `+${formatted}`;
	return formatted;
}

function niceAxisBounds(values: number[]): { min: number; max: number; ticks: number[] } {
	if (!values.length) return { min: 0, max: 100, ticks: [0, 33, 66, 100] };
	let minVal = Math.min(0, ...values);
	let maxVal = Math.max(0, ...values);
	if (Math.abs(maxVal - minVal) < 1e-6) {
		maxVal = minVal + 10;
	}
	const padTop = (maxVal - minVal) * 0.22;
	const padBottom = minVal < 0 ? (maxVal - minVal) * 0.18 : 0;
	const rawMax = maxVal + padTop;
	const rawMin = minVal < 0 ? minVal - padBottom : 0;
	const rawRange = rawMax - rawMin;
	const stepRough = rawRange / 3;
	const magnitude = Math.pow(10, Math.floor(Math.log10(Math.max(stepRough, 1e-6))));
	const normalized = stepRough / magnitude;
	const niceNorm = normalized <= 1 ? 1 : normalized <= 2 ? 2 : normalized <= 2.5 ? 2.5 : normalized <= 5 ? 5 : 10;
	const step = niceNorm * magnitude;
	const max = Math.ceil(rawMax / step) * step;
	const min = rawMin < 0 ? Math.floor(rawMin / step) * step : 0;
	const ticks: number[] = [];
	for (let t = min; t <= max + step * 0.01; t += step) {
		ticks.push(Math.round(t * 100) / 100);
		if (ticks.length >= 6) break;
	}
	return { min, max: max > min ? max : min + step, ticks };
}

export function ResearchKpiGrid({ items, compact = false }: { items: ResearchVizKpi[]; compact?: boolean }) {
	if (!items.length) return null;
	const cols = items.length <= 2 ? 2 : items.length === 3 ? 3 : 4;
	return (
		<div className={`rviz-kpi-grid cols-${cols}${compact ? ' compact' : ''}`} role="list" aria-label="核心估值与财务指标">
			{items.map((item, idx) => (
				<article key={`${item.label}-${idx}`} className="rviz-kpi-card" role="listitem">
					<span className="rviz-kpi-label">{item.label}</span>
					<strong className={`rviz-kpi-value tone-${item.tone || 'default'}`}>{item.value}</strong>
					{item.sub && <small className={`rviz-kpi-sub tone-${item.subTone || 'muted'}`}>{item.sub}</small>}
				</article>
			))}
		</div>
	);
}

export function ResearchSotpCard({ data, className = '' }: { data: ResearchVizSotp; className?: string }) {
	if (!data.items.length) return null;
	const maxShare = Math.max(10, ...data.items.map((item) => item.share ?? 0));
	return (
		<section className={`rviz-card rviz-sotp-card ${className}`.trim()} aria-label={data.title}>
			<header className="rviz-card-head">
				<h4>{data.title}</h4>
				{data.subtitle && <p>{data.subtitle}</p>}
			</header>
			<div className="rviz-sotp-list">
				{data.items.map((item, idx) => {
					const barWidth = item.share !== undefined
						? Math.max(5, Math.min(100, (item.share / Math.max(maxShare, 100)) * 100))
						: Math.max(12, 100 - idx * 18);
					const fill = BAR_PALETTE[item.color || 'teal'] || BAR_PALETTE.teal;
					return (
						<div key={`${item.name}-${idx}`} className="rviz-sotp-row">
							<div className="rviz-sotp-row-top">
								<strong className="rviz-sotp-name">{item.name}</strong>
								<span className="rviz-sotp-val">
									{item.value}
									{item.share !== undefined && <em>（{Math.round(item.share)}%）</em>}
								</span>
							</div>
							<div className="rviz-sotp-track" aria-hidden="true">
								<i className="rviz-sotp-fill" style={{ width: `${barWidth}%`, backgroundColor: fill }} />
							</div>
							{item.formula && <small className="rviz-sotp-formula">{item.formula}</small>}
						</div>
					);
				})}
			</div>
			{data.footer && <footer className="rviz-card-foot">{data.footer}</footer>}
		</section>
	);
}

export function ResearchComboChart({ data, className = '' }: { data: ResearchVizChart; className?: string }) {
	const [hoveredIdx, setHoveredIdx] = useState<number | null>(null);
	const points = data.points;
	if (points.length < 2) return null;

	const barValues = points.map((p) => p.bar).filter((v): v is number => v !== undefined);
	const lineValues = points.map((p) => p.line).filter((v): v is number => v !== undefined);
	const hasBars = barValues.length > 0;
	const hasLine = lineValues.length > 0;

	const maxAbsBar = hasBars ? Math.max(...barValues.map((v) => Math.abs(v))) : 0;
	const maxAbsLine = hasLine ? Math.max(...lineValues.map((v) => Math.abs(v))) : 0;
	const useSecondaryAxis = hasBars && hasLine && (
		(Boolean(data.lineUnit) && data.lineUnit !== data.unit) ||
		(maxAbsBar > 0 && maxAbsLine > 0 && (maxAbsBar / maxAbsLine > 3.5 || maxAbsLine / maxAbsBar > 3.5))
	);

	const leftBounds = niceAxisBounds(useSecondaryAxis || !hasLine ? barValues : [...barValues, ...lineValues]);
	const rightBounds = useSecondaryAxis ? niceAxisBounds(lineValues) : leftBounds;

	const width = 440;
	const height = 248;
	const padTop = 34;
	const padBottom = 34;
	const padLeft = 42;
	const padRight = useSecondaryAxis ? 46 : 18;
	const plotWidth = width - padLeft - padRight;
	const plotHeight = height - padTop - padBottom;

	const leftY = (v: number) => padTop + ((leftBounds.max - v) / (leftBounds.max - leftBounds.min)) * plotHeight;
	const rightY = (v: number) => padTop + ((rightBounds.max - v) / (rightBounds.max - rightBounds.min)) * plotHeight;
	const zeroY = leftY(0);
	const slotWidth = plotWidth / points.length;
	const barWidth = Math.max(20, Math.min(46, slotWidth * 0.52));

	const lineCoords = points
		.map((p, idx) => {
			if (p.line === undefined) return null;
			return {
				idx,
				x: padLeft + slotWidth * (idx + 0.5),
				y: rightY(p.line),
				value: p.line,
				label: p.lineLabel || `${formatCompactNumber(p.line, true)}${data.lineUnit || (useSecondaryAxis ? '' : data.unit || '')}`,
			};
		})
		.filter((item): item is NonNullable<typeof item> => item !== null);
	const lineByIdx = new Map(lineCoords.map((pt) => [pt.idx, pt]));

	const linePath = lineCoords.map((pt, i) => `${i === 0 ? 'M' : 'L'} ${pt.x.toFixed(1)} ${pt.y.toFixed(1)}`).join(' ');
	const activePoint = hoveredIdx !== null ? points[hoveredIdx] : null;
	const effectiveLineUnit = data.lineUnit || data.unit || '';

	return (
		<section className={`rviz-card rviz-chart-card ${className}`.trim()} aria-label={data.title}>
			<header className="rviz-card-head">
				<h4>{data.title}</h4>
				{data.subtitle && <p>{data.subtitle}</p>}
			</header>
			<div className="rviz-chart-readout" aria-live="polite">
				{activePoint ? (
					<>
						<strong>{activePoint.label}</strong>
						{activePoint.bar !== undefined && (
							<span className="rviz-readout-bar">
								{data.barName || '主指标'} {activePoint.barLabel || `${formatCompactNumber(activePoint.bar)}${data.unit ? ` ${data.unit}` : ''}`}
							</span>
						)}
						{activePoint.line !== undefined && (
							<span className="rviz-readout-line">
								{data.lineName || '对照指标'} {activePoint.lineLabel || `${formatCompactNumber(activePoint.line, true)}${effectiveLineUnit ? ` ${effectiveLineUnit}` : ''}`}
							</span>
						)}
					</>
				) : (
					<div className="rviz-chart-legend">
						{hasBars && <span><i className="dot bar" />{data.barName || '柱状指标'}{data.unit ? `（${data.unit}）` : ''}</span>}
						{hasLine && <span><i className="dot line" />{data.lineName || '折线指标'}{effectiveLineUnit ? `（${effectiveLineUnit}）` : ''}</span>}
					</div>
				)}
			</div>
			<div className="rviz-chart-stage" onMouseLeave={() => setHoveredIdx(null)}>
				<svg viewBox={`0 0 ${width} ${height}`} role="img" aria-label={data.title}>
					{leftBounds.ticks.map((tick, idx) => {
						const y = leftY(tick);
						const isZero = Math.abs(tick) < 1e-6;
						return (
							<g key={`lt-${idx}`}>
								<line
									x1={padLeft}
									x2={width - padRight}
									y1={y}
									y2={y}
									className={isZero ? 'rviz-grid-zero' : 'rviz-grid-line'}
								/>
								<text x={padLeft - 7} y={y + 4} textAnchor="end" className="rviz-axis-label">
									{formatCompactNumber(tick)}
								</text>
							</g>
						);
					})}

					{useSecondaryAxis && rightBounds.ticks.map((tick, idx) => {
						const y = rightY(tick);
						return (
							<text key={`rt-${idx}`} x={width - padRight + 7} y={y + 4} textAnchor="start" className="rviz-axis-label rviz-axis-right">
								{formatCompactNumber(tick, tick > 0 && rightBounds.min < 0)}
							</text>
						);
					})}

					{points.map((point, idx) => {
						const cx = padLeft + slotWidth * (idx + 0.5);
						const isHovered = hoveredIdx === idx;
						const barVal = point.bar;
						let rectY = zeroY;
						let rectH = 0;
						if (barVal !== undefined) {
							const valY = leftY(barVal);
							rectY = Math.min(zeroY, valY);
							rectH = Math.max(2, Math.abs(valY - zeroY));
						}
						const isForecast = point.highlight || /E$/i.test(point.label);
						const barFill = isForecast ? '#0d9488' : '#2563eb';
						const barText = point.barLabel || (barVal !== undefined ? formatCompactNumber(barVal) : '');
						const linePt = lineByIdx.get(idx);
						const defaultBarLabelY = barVal !== undefined && barVal >= 0
							? Math.max(14, rectY - 7)
							: Math.min(height - padBottom - 4, rectY + rectH + 12);
						// If the line point sits close to the bar top label and the bar is tall enough,
						// place the bar value neatly inside the bar top in white to eliminate any overlap.
						const barLabelInside = Boolean(
							barVal !== undefined &&
							barVal >= 0 &&
							rectH >= 28 &&
							linePt &&
							Math.abs(linePt.y - defaultBarLabelY) < 22,
						);
						const barLabelY = barLabelInside ? rectY + 15 : defaultBarLabelY;

						return (
							<g key={`${point.label}-${idx}`} onMouseEnter={() => setHoveredIdx(idx)} className="rviz-chart-col">
								<rect
									x={padLeft + slotWidth * idx + 2}
									y={padTop - 8}
									width={Math.max(4, slotWidth - 4)}
									height={plotHeight + 12}
									rx={6}
									className={`rviz-col-hit${isHovered ? ' active' : ''}`}
								/>
								{barVal !== undefined && (
									<>
										<rect
											x={cx - barWidth / 2}
											y={rectY}
											width={barWidth}
											height={rectH}
											rx={4}
											fill={barFill}
											opacity={hoveredIdx === null || isHovered ? 0.94 : 0.62}
										/>
										<text
											x={cx}
											y={barLabelY}
											textAnchor="middle"
											className={barLabelInside ? 'rviz-bar-val inside' : 'rviz-bar-val'}
										>
											{barText}
										</text>
									</>
								)}
								<text x={cx} y={height - 10} textAnchor="middle" className={`rviz-x-label${isHovered ? ' active' : ''}`}>
									{point.label}
								</text>
							</g>
						);
					})}

					{hasLine && lineCoords.length >= 2 && (
						<path d={linePath} fill="none" stroke="var(--up, #e11d48)" strokeWidth={2.4} strokeLinecap="round" strokeLinejoin="round" />
					)}
					{lineCoords.map((pt) => {
						const positive = pt.value > 0;
						const dotColor = positive ? 'var(--up, #e11d48)' : 'var(--down, #14865f)';
						const isLastOrHovered = hoveredIdx === pt.idx || pt.idx === lineCoords[lineCoords.length - 1].idx;
						const barVal = points[pt.idx]?.bar;
						let labelY = Math.max(14, pt.y - 10);
						if (barVal !== undefined && barVal >= 0) {
							const rectY = Math.min(zeroY, leftY(barVal));
							const rectH = Math.max(2, Math.abs(leftY(barVal) - zeroY));
							const barTopLabelY = Math.max(14, rectY - 7);
							const barLabelInside = rectH >= 28 && Math.abs(pt.y - barTopLabelY) < 22;
							if (barLabelInside) {
								// Bar label is safely inside the bar; keep line label cleanly above both dot and bar top.
								labelY = Math.max(12, Math.min(pt.y - 9, rectY - 8));
							} else if (Math.abs(labelY - barTopLabelY) < 15) {
								labelY = Math.min(height - padBottom - 4, pt.y + 15);
							}
						}
						return (
							<g key={`lp-${pt.idx}`} pointerEvents="none">
								<circle cx={pt.x} cy={pt.y} r={isLastOrHovered ? 4.5 : 3.5} fill="var(--theme-surface, #ffffff)" stroke={dotColor} strokeWidth={2.2} />
								{(isLastOrHovered || lineCoords.length <= 5) && (
									<text
										x={pt.x}
										y={labelY}
										textAnchor="middle"
										className={`rviz-line-val ${positive ? 'pos' : 'neg'}`}
									>
										{pt.label}
									</text>
								)}
							</g>
						);
					})}
				</svg>
			</div>
		</section>
	);
}

export function ResearchScenarioMatrix({ items }: { items: ResearchVizScenario[] }) {
	if (!items.length) return null;
	return (
		<section className="rviz-scenarios" aria-label="三情景条件化估值推演">
			{items.map((item, idx) => (
				<article key={`${item.key}-${idx}`} className={`rviz-scenario-card case-${item.key}`}>
					<header>
						<span className="rviz-scenario-label">{item.label}</span>
						{item.multiple && <em className="rviz-scenario-multiple">{item.multiple}</em>}
					</header>
					<strong className="rviz-scenario-val">{item.valuation}</strong>
					<p className="rviz-scenario-desc">{item.assumptions}</p>
					{item.trigger && <small className="rviz-scenario-trigger">{item.trigger}</small>}
				</article>
			))}
		</section>
	);
}

export function ResearchVizSkeleton() {
	return (
		<div className="rviz-skeleton" role="status" aria-live="polite">
			<div className="rviz-skeleton-head">
				<LoaderCircle size={15} className="spin" />
				<span>正在绘制买方估值与财务可视化看板…</span>
			</div>
			<div className="rviz-skeleton-kpis">
				<i /><i /><i /><i />
			</div>
			<div className="rviz-skeleton-bento">
				<i /><i />
			</div>
		</div>
	);
}

export function ResearchVizDashboard({ spec }: { spec: ResearchVizSpec }) {
	const containerRef = useRef<HTMLDivElement | null>(null);
	const [exporting, setExporting] = useState(false);

	const hasPair = Boolean(spec.sotp && spec.chart);

	const exportImage = async () => {
		if (!containerRef.current || exporting) return;
		setExporting(true);
		const targetEl = containerRef.current;
		targetEl.setAttribute('data-rviz-exporting', '1');
		try {
			const { default: html2canvas } = await import('html2canvas');
			const surfaceBg = window.getComputedStyle(document.documentElement).getPropertyValue('--theme-surface').trim() || '#ffffff';
			const canvas = await html2canvas(targetEl, {
				scale: 2,
				backgroundColor: surfaceBg,
				useCORS: true,
				onclone: (doc) => {
					const cloned = doc.querySelector('[data-rviz-exporting="1"]') as HTMLElement | null;
					if (cloned) {
						cloned.style.padding = '16px';
						cloned.style.background = surfaceBg;
					}
				},
			});
			const link = document.createElement('a');
			const baseName = (spec.title || 'easy-stock-research-dashboard').replace(/[\\/:*?"<>|\s]+/g, '-');
			link.download = `${baseName}.png`;
			link.href = canvas.toDataURL('image/png');
			link.click();
		} catch {
			// Export is a convenience action; never crash the chat message.
		} finally {
			targetEl.removeAttribute('data-rviz-exporting');
			setExporting(false);
		}
	};

	return (
		<div ref={containerRef} className="rviz-dashboard" data-testid="research-viz-dashboard">
			<header className="rviz-dashboard-head">
				<div>
					{spec.title && <h3>{spec.title}</h3>}
					{spec.subtitle && <p>{spec.subtitle}</p>}
				</div>
				<button
					type="button"
					className="rviz-export-btn"
					data-html2canvas-ignore="true"
					disabled={exporting}
					onClick={() => void exportImage()}
					title="导出研报看板为 PNG 图片"
				>
					{exporting ? <LoaderCircle size={13} className="spin" /> : <Download size={13} />}
					<span>{exporting ? '导出中…' : '导出卡片'}</span>
				</button>
			</header>
			{spec.kpis && <ResearchKpiGrid items={spec.kpis} />}
			{hasPair ? (
				<div className="rviz-bento-pair">
					<ResearchSotpCard data={spec.sotp!} />
					<ResearchComboChart data={spec.chart!} />
				</div>
			) : (
				<>
					{spec.sotp && <ResearchSotpCard data={spec.sotp} />}
					{spec.chart && <ResearchComboChart data={spec.chart} />}
				</>
			)}
			{spec.scenarios && <ResearchScenarioMatrix items={spec.scenarios} />}
		</div>
	);
}
