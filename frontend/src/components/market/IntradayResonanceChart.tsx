import { Activity } from 'lucide-react';
import { useMemo, useState } from 'react';
import type { ResonanceChartPoint } from '../../lib/intraday-resonance';
import { formatSignedPct, formatVR } from '../../lib/intraday-resonance';

type Props = {
	points: ResonanceChartPoint[];
	targetName: string;
	benchmarkName: string;
	showVWAP: boolean;
};

export function IntradayResonanceChart({ points, targetName, benchmarkName, showVWAP }: Props) {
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
			minPct = Math.min(minPct, pt.target_change, pt.benchmark_change);
			maxPct = Math.max(maxPct, pt.target_change, pt.benchmark_change);
			if (showVWAP) {
				minPct = Math.min(minPct, pt.target_vwap_change, pt.benchmark_vwap_change);
				maxPct = Math.max(maxPct, pt.target_vwap_change, pt.benchmark_vwap_change);
			}
			maxVR = Math.max(maxVR, pt.target_vr_5m, pt.benchmark_vr_5m);
		}
		const padPct = Math.max((maxPct - minPct) * 0.14, 0.35);
		minPct -= padPct;
		maxPct += padPct;
		maxVR = Math.min(8, Math.max(2.2, Math.ceil(maxVR * 1.15 * 2) / 2));

		return { width, height, left, right, plotW, priceTop, priceHeight, vrTop, vrHeight, minPct, maxPct, maxVR };
	}, [points, showVWAP]);

	if (!points.length) {
		return (
			<div className="resonance-chart-empty">
				<Activity size={20} />
				<strong>暂无可绘制的当日分时序列</strong>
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

	const linePoints = (getter: (pt: ResonanceChartPoint) => number) =>
		points.map((pt, i) => `${x(i).toFixed(1)},${yPct(getter(pt)).toFixed(1)}`).join(' ');

	const vrLinePoints = (getter: (pt: ResonanceChartPoint) => number) =>
		points.map((pt, i) => `${x(i).toFixed(1)},${yVR(getter(pt)).toFixed(1)}`).join(' ');

	const priceTicks = [maxPct, (maxPct + minPct) / 2, minPct];
	const activeIdx = hoverIndex != null && hoverIndex < points.length ? hoverIndex : points.length - 1;
	const activePt = points[activeIdx];
	const spread = activePt.target_change - activePt.benchmark_change;

	// Build x-axis clock ticks (start, midday break if present, 1/3, 2/3, end).
	const xTicks = (() => {
		const n = points.length;
		if (n <= 4) return points.map((_, i) => i);
		const set = new Set<number>([0, Math.round((n - 1) / 4), Math.round((n - 1) / 2), Math.round(((n - 1) * 3) / 4), n - 1]);
		return [...set].sort((a, b) => a - b);
	})();

	const barWidth = Math.max(1.5, Math.min(5, (plotW / Math.max(1, points.length)) * 0.55));
	const vrBaseY = yVR(1.0);
	const vrBottomY = vrTop + vrHeight;

	return (
		<div className="resonance-chart-shell">
			<div className="resonance-chart-readout" aria-live="polite">
				<span className="resonance-chart-clock">{activePt.time}</span>
				<span className="resonance-legend-item target">
					<i />
					{targetName}
					<strong className={tone(activePt.target_change)}>{formatSignedPct(activePt.target_change)}</strong>
					<small>5m量比 {formatVR(activePt.target_vr_5m)}</small>
				</span>
				<span className="resonance-legend-item benchmark">
					<i />
					{benchmarkName}
					<strong className={tone(activePt.benchmark_change)}>{formatSignedPct(activePt.benchmark_change)}</strong>
					<small>5m量比 {formatVR(activePt.benchmark_vr_5m)}</small>
				</span>
				<span className="resonance-chart-spread">
					超额剪刀差 <b className={tone(spread)}>{formatSignedPct(spread)}</b>
				</span>
			</div>

			<svg
				viewBox={`0 0 ${width} ${height}`}
				role="img"
				aria-label={`${targetName} 与 ${benchmarkName} 当日分时价格及5分钟同位量比叠加图`}
				onMouseLeave={() => setHoverIndex(null)}
			>
				{/* Price pane horizontal grid & zero line */}
				{priceTicks.map((tick, idx) => (
					<g key={`pt-${idx}`}>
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

				{/* Optional VWAP dashed reference lines */}
				{showVWAP && (
					<>
						<polyline points={linePoints((pt) => pt.benchmark_vwap_change)} className="res-line-benchmark-vwap" />
						<polyline points={linePoints((pt) => pt.target_vwap_change)} className="res-line-target-vwap" />
					</>
				)}

				{/* Primary price lines */}
				<polyline points={linePoints((pt) => pt.benchmark_change)} className="res-line-benchmark" />
				<polyline points={linePoints((pt) => pt.target_change)} className="res-line-target" />

				{/* Impulse markers on benchmark curve */}
				{points.map((pt, i) => {
					if (!pt.impulse_dir) return null;
					const cx = x(i);
					const cy = yPct(pt.benchmark_change);
					const cls = `res-impulse-dot ${pt.impulse_dir} ${pt.impulse_followed ? 'followed' : 'missed'}`;
					return (
						<circle key={`imp-${pt.time}`} cx={cx} cy={cy} r={4.2} className={cls}>
							<title>
								{pt.time} 基准{pt.impulse_dir === 'up' ? '急拉' : '急杀'}脉冲 · {pt.impulse_followed ? '个股已跟进' : '个股未跟进'}
							</title>
						</circle>
					);
				})}

				{/* Divider label for lower 5m volume-ratio pane */}
				<text x={left} y={vrTop - 7} className="res-pane-title">
					5 分钟同位脉冲量比（虚线 = 1.0x 历史同位均值）
				</text>
				<line x1={left} x2={width - right} y1={vrBottomY} y2={vrBottomY} className="res-grid" />
				<line x1={left} x2={width - right} y1={vrBaseY} y2={vrBaseY} className="res-vr-baseline" />
				<text x={left - 8} y={vrTop + 8} textAnchor="end" className="res-axis-label">
					{maxVR.toFixed(1)}x
				</text>
				<text x={left - 8} y={vrBaseY + 3.5} textAnchor="end" className="res-axis-label">
					1.0x
				</text>

				{/* Target 5m VR bars */}
				{points.map((pt, i) => {
					const topY = yVR(pt.target_vr_5m);
					const h = Math.max(1, vrBottomY - topY);
					const elevated = pt.target_vr_5m >= 1.5;
					return (
						<rect
							key={`vr-${pt.time}`}
							x={x(i) - barWidth / 2}
							y={topY}
							width={barWidth}
							height={h}
							className={`res-vr-bar ${elevated ? 'elevated' : ''}`}
						/>
					);
				})}

				{/* Benchmark 5m VR overlay line */}
				<polyline points={vrLinePoints((pt) => pt.benchmark_vr_5m)} className="res-line-vr-benchmark" />

				{/* Active hover vertical crosshair + dots */}
				<line x1={x(activeIdx)} x2={x(activeIdx)} y1={priceTop} y2={vrBottomY} className="res-crosshair" />
				<circle cx={x(activeIdx)} cy={yPct(activePt.target_change)} r={4} className="res-dot-target" />
				<circle cx={x(activeIdx)} cy={yPct(activePt.benchmark_change)} r={4} className="res-dot-benchmark" />

				{/* Invisible hit targets for crisp hover/keyboard scrubbing */}
				{points.map((pt, i) => {
					const step = plotW / Math.max(1, points.length - 1);
					return (
						<rect
							key={`hit-${pt.time}`}
							x={Math.max(left, x(i) - step / 2)}
							y={priceTop}
							width={Math.max(4, step)}
							height={vrBottomY - priceTop}
							fill="transparent"
							onMouseEnter={() => setHoverIndex(i)}
						/>
					);
				})}

				{/* X-axis timestamps */}
				{xTicks.map((idx) => (
					<text
						key={`xt-${idx}`}
						x={x(idx)}
						y={height - 6}
						textAnchor={idx === 0 ? 'start' : idx === points.length - 1 ? 'end' : 'middle'}
						className="res-axis-label"
					>
						{points[idx].time}
					</text>
				))}
			</svg>
		</div>
	);
}

function tone(value: number) {
	return value > 0 ? 'up' : value < 0 ? 'down' : 'flat';
}
