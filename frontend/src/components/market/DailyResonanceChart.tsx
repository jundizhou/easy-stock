import { Activity } from 'lucide-react';
import { useMemo, useState } from 'react';
import type { DailyResonanceChartPoint } from '../../lib/intraday-resonance';
import { formatSignedPct, formatVR } from '../../lib/intraday-resonance';

type Props = {
	points: DailyResonanceChartPoint[];
	targetName: string;
	benchmarkName: string;
	showMA5: boolean;
};

export function DailyResonanceChart({ points, targetName, benchmarkName, showMA5 }: Props) {
	const [hoverIndex, setHoverIndex] = useState<number | null>(null);

	const layout = useMemo(() => {
		const width = 920;
		const priceTop = 18;
		const priceHeight = 178;
		const gap = 26;
		const vrTop = priceTop + priceHeight + gap;
		const vrHeight = 76;
		const bottom = 26;
		const height = vrTop + vrHeight + bottom;
		const left = 58;
		const right = 20;
		const plotW = width - left - right;

		let minPct = 0;
		let maxPct = 0;
		let maxVR = 2.0;
		for (const pt of points) {
			minPct = Math.min(minPct, pt.target_cum_return, pt.benchmark_cum_return);
			maxPct = Math.max(maxPct, pt.target_cum_return, pt.benchmark_cum_return);
			if (showMA5) {
				minPct = Math.min(minPct, pt.target_ma5_return, pt.benchmark_ma5_return);
				maxPct = Math.max(maxPct, pt.target_ma5_return, pt.benchmark_ma5_return);
			}
			maxVR = Math.max(maxVR, pt.target_vr, pt.benchmark_vr);
		}
		const padPct = Math.max((maxPct - minPct) * 0.14, 0.8);
		minPct -= padPct;
		maxPct += padPct;
		maxVR = Math.min(6, Math.max(2.2, Math.ceil(maxVR * 1.15 * 2) / 2));

		return { width, height, left, right, plotW, priceTop, priceHeight, vrTop, vrHeight, minPct, maxPct, maxVR };
	}, [points, showMA5]);

	if (!points.length) {
		return (
			<div className="resonance-chart-empty">
				<Activity size={20} />
				<strong>暂无可绘制的区间日K序列</strong>
			</div>
		);
	}

	const { width, height, left, right, plotW, priceTop, priceHeight, vrTop, vrHeight, minPct, maxPct, maxVR } = layout;
	const x = (i: number) => (points.length === 1 ? left + plotW / 2 : left + (i / (points.length - 1)) * plotW);
	const yPct = (v: number) => priceTop + ((maxPct - v) / Math.max(1e-6, maxPct - minPct)) * priceHeight;
	const yVR = (v: number) => {
		const clamped = Math.min(maxVR, Math.max(0, v));
		return vrTop + ((maxVR - clamped) / maxVR) * vrHeight;
	};

	const linePoints = (getter: (pt: DailyResonanceChartPoint) => number) =>
		points.map((pt, i) => `${x(i).toFixed(1)},${yPct(getter(pt)).toFixed(1)}`).join(' ');

	const vrLinePoints = (getter: (pt: DailyResonanceChartPoint) => number) =>
		points.map((pt, i) => `${x(i).toFixed(1)},${yVR(getter(pt)).toFixed(1)}`).join(' ');

	const priceTicks = [maxPct, (maxPct + minPct) / 2, minPct];
	const activeIdx = hoverIndex != null && hoverIndex < points.length ? hoverIndex : points.length - 1;
	const activePt = points[activeIdx];
	const spread = activePt.target_cum_return - activePt.benchmark_cum_return;

	const xTicks = (() => {
		const n = points.length;
		if (n <= 5) return points.map((_, i) => i);
		const set = new Set<number>([0, Math.round((n - 1) / 4), Math.round((n - 1) / 2), Math.round(((n - 1) * 3) / 4), n - 1]);
		return [...set].sort((a, b) => a - b);
	})();

	const barWidth = Math.max(2, Math.min(10, (plotW / Math.max(1, points.length)) * 0.52));
	const vrBaseY = yVR(1.0);
	const vrBottomY = vrTop + vrHeight;

	return (
		<div className="resonance-chart-shell">
			<div className="resonance-chart-readout" aria-live="polite">
				<span className="resonance-chart-clock">{activePt.date}</span>
				<span className="resonance-legend-item target">
					<i />
					{targetName}
					<strong className={tone(activePt.target_cum_return)}>{formatSignedPct(activePt.target_cum_return)}</strong>
					<small>
						当日 {formatSignedPct(activePt.target_daily_change)} · 量比 {formatVR(activePt.target_vr)}
					</small>
				</span>
				<span className="resonance-legend-item benchmark">
					<i />
					{benchmarkName}
					<strong className={tone(activePt.benchmark_cum_return)}>{formatSignedPct(activePt.benchmark_cum_return)}</strong>
					<small>
						当日 {formatSignedPct(activePt.benchmark_daily_change)} · 量比 {formatVR(activePt.benchmark_vr)}
					</small>
				</span>
				<span className="resonance-chart-spread">
					区间超额 <b className={tone(spread)}>{formatSignedPct(spread)}</b>
				</span>
			</div>

			<svg
				viewBox={`0 0 ${width} ${height}`}
				role="img"
				aria-label={`${targetName} 与 ${benchmarkName} 日K区间累计涨跌幅及20日均量比叠加图`}
				onMouseLeave={() => setHoverIndex(null)}
			>
				{/* Price pane horizontal grid & zero line */}
				{priceTicks.map((tick, idx) => (
					<g key={`dpt-${idx}`}>
						<line x1={left} x2={width - right} y1={yPct(tick)} y2={yPct(tick)} className="res-grid" />
						<text x={left - 8} y={yPct(tick) + 3.5} textAnchor="end" className="res-axis-label">
							{tick > 0 ? '+' : ''}
							{tick.toFixed(1)}%
						</text>
					</g>
				))}
				{minPct < 0 && maxPct > 0 && (
					<line x1={left} x2={width - right} y1={yPct(0)} y2={yPct(0)} className="res-zero" />
				)}

				{/* Optional 5-day moving average cumulative path */}
				{showMA5 && (
					<>
						<polyline points={linePoints((pt) => pt.benchmark_ma5_return)} className="res-line-benchmark-vwap" />
						<polyline points={linePoints((pt) => pt.target_ma5_return)} className="res-line-target-vwap" />
					</>
				)}

				{/* Primary cumulative return lines */}
				<polyline points={linePoints((pt) => pt.benchmark_cum_return)} className="res-line-benchmark" />
				<polyline points={linePoints((pt) => pt.target_cum_return)} className="res-line-target" />

				{/* Impulse day markers on benchmark curve */}
				{points.map((pt, i) => {
					if (!pt.impulse_dir) return null;
					const cx = x(i);
					const cy = yPct(pt.benchmark_cum_return);
					const cls = `res-impulse-dot ${pt.impulse_dir} ${pt.impulse_followed ? 'followed' : 'missed'}`;
					return (
						<circle key={`dimp-${pt.date}`} cx={cx} cy={cy} r={4.4} className={cls}>
							<title>
								{pt.date} 基准{pt.impulse_dir === 'up' ? '大阳' : '大阴'}异动（{formatSignedPct(pt.benchmark_daily_change)}）·{' '}
								{pt.impulse_followed ? '目标已跟进' : '目标未跟进'}
							</title>
						</circle>
					);
				})}

				{/* Divider label for lower 20d volume-ratio pane */}
				<text x={left} y={vrTop - 7} className="res-pane-title">
					日K 20日均量比（虚线 = 1.0x 过去20日均额基准）
				</text>
				<line x1={left} x2={width - right} y1={vrBottomY} y2={vrBottomY} className="res-grid" />
				<line x1={left} x2={width - right} y1={vrBaseY} y2={vrBaseY} className="res-vr-baseline" />
				<text x={left - 8} y={vrTop + 8} textAnchor="end" className="res-axis-label">
					{maxVR.toFixed(1)}x
				</text>
				<text x={left - 8} y={vrBaseY + 3.5} textAnchor="end" className="res-axis-label">
					1.0x
				</text>

				{/* Target daily VR bars */}
				{points.map((pt, i) => {
					const topY = yVR(pt.target_vr);
					const h = Math.max(1, vrBottomY - topY);
					const elevated = pt.target_vr >= 1.5;
					return (
						<rect
							key={`dvr-${pt.date}`}
							x={x(i) - barWidth / 2}
							y={topY}
							width={barWidth}
							height={h}
							className={`res-vr-bar ${elevated ? 'elevated' : ''}`}
						/>
					);
				})}

				{/* Benchmark daily VR overlay line */}
				<polyline points={vrLinePoints((pt) => pt.benchmark_vr)} className="res-line-vr-benchmark" />

				{/* Active hover vertical crosshair + dots */}
				<line x1={x(activeIdx)} x2={x(activeIdx)} y1={priceTop} y2={vrBottomY} className="res-crosshair" />
				<circle cx={x(activeIdx)} cy={yPct(activePt.target_cum_return)} r={4} className="res-dot-target" />
				<circle cx={x(activeIdx)} cy={yPct(activePt.benchmark_cum_return)} r={4} className="res-dot-benchmark" />

				{/* Invisible hit targets for hover scrubbing */}
				{points.map((pt, i) => {
					const step = plotW / Math.max(1, points.length - 1);
					return (
						<rect
							key={`dhit-${pt.date}`}
							x={Math.max(left, x(i) - step / 2)}
							y={priceTop}
							width={Math.max(6, step)}
							height={vrBottomY - priceTop}
							fill="transparent"
							onMouseEnter={() => setHoverIndex(i)}
						/>
					);
				})}

				{/* X-axis dates */}
				{xTicks.map((idx) => (
					<text
						key={`dxt-${idx}`}
						x={x(idx)}
						y={height - 6}
						textAnchor={idx === 0 ? 'start' : idx === points.length - 1 ? 'end' : 'middle'}
						className="res-axis-label"
					>
						{points[idx].date.slice(5)}
					</text>
				))}
			</svg>
		</div>
	);
}

function tone(value: number) {
	return value > 0 ? 'up' : value < 0 ? 'down' : 'flat';
}
