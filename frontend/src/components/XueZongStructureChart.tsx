import { useMemo, useState } from 'react';
import type { ChartBar, ChartSeries, CycleSnapshot } from '../lib/trader-models';

function stateLabel(state: number) {
	switch (state) {
		case 3: return '极强(+3)';
		case 2: return '强(+2)';
		case 1: return '偏强(+1)';
		case -1: return '偏弱(-1)';
		case -2: return '弱(-2)';
		case -3: return '极弱(-3)';
		default: return '边界(0)';
	}
}

function stateBgFill(state: number) {
	switch (state) {
		case 3: return 'rgba(227, 59, 70, 0.16)';
		case 2: return 'rgba(227, 59, 70, 0.07)';
		case -2: return 'rgba(20, 134, 95, 0.07)';
		case -3: return 'rgba(20, 134, 95, 0.16)';
		default: return 'transparent';
	}
}

function buildPolyline(bars: ChartBar[], getter: (bar: ChartBar) => number | undefined, xOf: (i: number) => number, yOf: (v: number) => number) {
	const segments: string[] = [];
	let cur: string[] = [];
	bars.forEach((bar, i) => {
		const v = getter(bar);
		if (typeof v === 'number' && Number.isFinite(v)) {
			cur.push(`${xOf(i).toFixed(1)},${yOf(v).toFixed(1)}`);
		} else if (cur.length > 0) {
			if (cur.length >= 2) segments.push(cur.join(' '));
			cur = [];
		}
	});
	if (cur.length >= 2) segments.push(cur.join(' '));
	return segments;
}

export function XueZongStructureChart({
	series,
	activeCycle,
	quickCycles,
	onSelectCycle,
	loading,
}: {
	series: ChartSeries | undefined;
	activeCycle: CycleSnapshot | undefined;
	quickCycles: CycleSnapshot[];
	onSelectCycle: (cycleId: string) => void;
	loading?: boolean;
}) {
	const [hoverIdx, setHoverIdx] = useState<number | null>(null);
	const bars = series?.bars || [];

	const geometry = useMemo(() => {
		if (!bars.length) return null;
		const width = 820;
		const priceTop = 18;
		const priceBottom = 228;
		const macdTop = 250;
		const macdBottom = 342;
		const axisBottom = 362;
		const rightAxis = 62;
		const plotLeft = 8;
		const plotWidth = width - rightAxis - plotLeft;

		let minP = Infinity;
		let maxP = -Infinity;
		let maxMacd = 0.001;
		for (const b of bars) {
			if (b.low < minP) minP = b.low;
			if (b.high > maxP) maxP = b.high;
			if (typeof b.ma20 === 'number') {
				minP = Math.min(minP, b.ma20);
				maxP = Math.max(maxP, b.ma20);
			}
			if (typeof b.ma55 === 'number') {
				minP = Math.min(minP, b.ma55);
				maxP = Math.max(maxP, b.ma55);
			}
			if (typeof b.ma233 === 'number') {
				minP = Math.min(minP, b.ma233);
				maxP = Math.max(maxP, b.ma233);
			}
			maxMacd = Math.max(maxMacd, Math.abs(b.dif), Math.abs(b.dea), Math.abs(b.hist));
		}
		const pad = Math.max((maxP - minP) * 0.06, minP * 0.002, 0.01);
		minP -= pad;
		maxP += pad;
		const priceRange = Math.max(maxP - minP, 0.01);

		const step = plotWidth / Math.max(bars.length, 1);
		const bodyWidth = Math.max(2, Math.min(7.5, step * 0.62));
		const xOf = (i: number) => plotLeft + i * step + step / 2;
		const yPrice = (v: number) => priceBottom - ((v - minP) / priceRange) * (priceBottom - priceTop);
		const macdMid = (macdTop + macdBottom) / 2;
		const macdHalf = (macdBottom - macdTop) / 2 - 6;
		const yMacd = (v: number) => macdMid - (v / maxMacd) * macdHalf;

		const priceTicks = Array.from({ length: 5 }, (_, i) => maxP - (priceRange * i) / 4);
		const xTicks = bars.length <= 4
			? bars.map((_, i) => i)
			: [0, Math.floor(bars.length * 0.25), Math.floor(bars.length * 0.5), Math.floor(bars.length * 0.75), bars.length - 1];

		return {
			width,
			height: axisBottom,
			priceTop,
			priceBottom,
			macdTop,
			macdBottom,
			macdMid,
			plotLeft,
			plotWidth,
			step,
			bodyWidth,
			xOf,
			yPrice,
			yMacd,
			priceTicks,
			xTicks: [...new Set(xTicks)],
			ma20Lines: buildPolyline(bars, (b) => b.ma20, xOf, yPrice),
			ma55Lines: buildPolyline(bars, (b) => b.ma55, xOf, yPrice),
			ma233Lines: buildPolyline(bars, (b) => b.ma233, xOf, yPrice),
			bollUpLines: buildPolyline(bars, (b) => b.boll_upper, xOf, yPrice),
			bollLowLines: buildPolyline(bars, (b) => b.boll_lower, xOf, yPrice),
			difLine: bars.map((b, i) => `${xOf(i).toFixed(1)},${yMacd(b.dif).toFixed(1)}`).join(' '),
			deaLine: bars.map((b, i) => `${xOf(i).toFixed(1)},${yMacd(b.dea).toFixed(1)}`).join(' '),
		};
	}, [bars]);

	const activeBar = bars.length ? bars[hoverIdx !== null && hoverIdx < bars.length ? hoverIdx : bars.length - 1] : null;

	return (
		<section className="xz-card" aria-label="多周期结构图">
			<div className="xz-card-header">
				<div>
					<h3 className="xz-card-title">
						{series ? `${series.cycle_label} 结构图` : '结构图'}
						{activeCycle && (
							<span className={`xz-state-pill ${stateClass(activeCycle.confirmed.state)}`}>
								确认态：{activeCycle.confirmed.label}
							</span>
						)}
						{activeCycle?.intraday_forming && (
							<span className={`xz-state-pill ${stateClass(activeCycle.live.state)}`}>
								盘中态：{activeCycle.live.label}
							</span>
						)}
					</h3>
				</div>
				<div className="xz-cycle-chips" role="group" aria-label="快速切换周期">
					{quickCycles.map((cycle) => (
						<button
							type="button"
							key={cycle.id}
							className={`xz-cycle-chip ${series?.cycle_id === cycle.id ? 'active' : ''}`}
							onClick={() => onSelectCycle(cycle.id)}
							title={`${cycle.label} · 确认态 ${cycle.confirmed.label}`}
						>
							<span className={`dot ${stateClass(cycle.confirmed.state)}`} />
							{cycle.label}
						</button>
					))}
				</div>
			</div>

			<div className="xz-chart-legend">
				<span className="xz-legend-item"><i className="xz-legend-swatch" style={{ background: '#0ea5e9' }} />MA20(中轨)</span>
				<span className="xz-legend-item"><i className="xz-legend-swatch" style={{ background: '#d97706' }} />MA55(一防线)</span>
				<span className="xz-legend-item"><i className="xz-legend-swatch" style={{ background: '#7c3aed' }} />MA233(跨级线)</span>
				<span className="xz-legend-item"><i className="xz-legend-swatch" style={{ background: '#e33b46' }} />DIF</span>
				<span className="xz-legend-item"><i className="xz-legend-swatch" style={{ background: '#2563eb' }} />DEA</span>
				{activeCycle?.n2_protection && (
					<span style={{ color: 'var(--theme-blue)', fontWeight: 600 }}>{activeCycle.n2_protection}</span>
				)}
			</div>

			{!geometry ? (
				<div className="xz-loading-box">{loading ? '正在加载多周期K线…' : '当前周期暂无足够K线样本'}</div>
			) : (
				<div className="xz-chart-shell">
					{activeBar && (
						<div className="xz-chart-hud">
							<span>时间 <strong>{activeBar.time}{activeBar.forming ? ' (盘中未收盘)' : ''}</strong></span>
							<span>开 <strong>{activeBar.open.toFixed(2)}</strong></span>
							<span>高 <strong>{activeBar.high.toFixed(2)}</strong></span>
							<span>低 <strong>{activeBar.low.toFixed(2)}</strong></span>
							<span>收 <strong>{activeBar.close.toFixed(2)}</strong></span>
							{typeof activeBar.ma20 === 'number' && <span>MA20 <strong>{activeBar.ma20.toFixed(2)}</strong></span>}
							{typeof activeBar.ma55 === 'number' && <span>MA55 <strong>{activeBar.ma55.toFixed(2)}</strong></span>}
							<span>DIF <strong>{activeBar.dif.toFixed(2)}</strong></span>
							<span>DEA <strong>{activeBar.dea.toFixed(2)}</strong></span>
							<span>六态 <strong>{stateLabel(activeBar.macd_state)}</strong></span>
						</div>
					)}
					<svg
						className="xz-chart-svg"
						viewBox={`0 0 ${geometry.width} ${geometry.height}`}
						role="img"
						aria-label={`${series?.cycle_label || ''} K线、均线与六态MACD结构图`}
						onMouseLeave={() => setHoverIdx(null)}
						onMouseMove={(event) => {
							const rect = event.currentTarget.getBoundingClientRect();
							if (!rect.width) return;
							const svgX = ((event.clientX - rect.left) / rect.width) * geometry.width;
							const rawIndex = Math.floor((svgX - geometry.plotLeft) / geometry.step);
							if (rawIndex >= 0 && rawIndex < bars.length) {
								setHoverIdx(rawIndex);
							}
						}}
					>
						{/* Six-state translucent background stripes on MACD panel */}
						{bars.map((b, i) => {
							const fill = stateBgFill(b.macd_state);
							if (fill === 'transparent') return null;
							return (
								<rect
									key={`bg-${i}`}
									x={geometry.plotLeft + i * geometry.step}
									y={geometry.macdTop}
									width={Math.max(geometry.step, 1)}
									height={geometry.macdBottom - geometry.macdTop}
									fill={fill}
								/>
							);
						})}

						{/* Price horizontal grid & right axis ticks */}
						{geometry.priceTicks.map((tick) => {
							const y = geometry.yPrice(tick);
							return (
								<g key={tick}>
									<line
										x1={geometry.plotLeft}
										x2={geometry.plotLeft + geometry.plotWidth}
										y1={y}
										y2={y}
										stroke="var(--theme-line-soft)"
										strokeDasharray="3 3"
									/>
									<text
										x={geometry.width - 4}
										y={y + 3.5}
										textAnchor="end"
										fontSize="10"
										fill="var(--theme-muted)"
									>
										{tick.toFixed(1)}
									</text>
								</g>
							);
						})}

						{/* Panel divider & MACD zero axis */}
						<line
							x1={geometry.plotLeft}
							x2={geometry.plotLeft + geometry.plotWidth}
							y1={geometry.macdTop - 10}
							y2={geometry.macdTop - 10}
							stroke="var(--theme-line)"
						/>
						<line
							x1={geometry.plotLeft}
							x2={geometry.plotLeft + geometry.plotWidth}
							y1={geometry.macdMid}
							y2={geometry.macdMid}
							stroke="var(--theme-line)"
							strokeDasharray="2 2"
						/>
						<text x={geometry.width - 4} y={geometry.macdMid + 3} textAnchor="end" fontSize="9.5" fill="var(--theme-muted)">0</text>
						<text x={geometry.plotLeft + 4} y={geometry.macdTop + 10} fontSize="9.5" fill="var(--theme-muted)">MACD(12,26,9) · 六态背景</text>

						{/* Subtle BOLL bands */}
						{geometry.bollUpLines.map((pts, idx) => (
							<polyline key={`bu-${idx}`} fill="none" stroke="#0ea5e9" strokeOpacity="0.24" strokeDasharray="3 3" strokeWidth="1" points={pts} />
						))}
						{geometry.bollLowLines.map((pts, idx) => (
							<polyline key={`bl-${idx}`} fill="none" stroke="#0ea5e9" strokeOpacity="0.24" strokeDasharray="3 3" strokeWidth="1" points={pts} />
						))}

						{/* Candlesticks */}
						{bars.map((bar, i) => {
							const x = geometry.xOf(i);
							const up = bar.close >= bar.open;
							const color = up ? '#e33b46' : '#14865f';
							const top = geometry.yPrice(Math.max(bar.open, bar.close));
							const bot = geometry.yPrice(Math.min(bar.open, bar.close));
							const histY = geometry.yMacd(bar.hist);
							return (
								<g key={`${bar.time}-${i}`} opacity={bar.forming ? 0.78 : 1}>
									<line x1={x} x2={x} y1={geometry.yPrice(bar.high)} y2={geometry.yPrice(bar.low)} stroke={color} strokeWidth="1" />
									<rect
										x={x - geometry.bodyWidth / 2}
										y={top}
										width={geometry.bodyWidth}
										height={Math.max(bot - top, 1.5)}
										fill={up ? color : color}
										stroke={bar.forming ? '#d97706' : 'none'}
										strokeWidth={bar.forming ? 0.8 : 0}
									/>
									{/* MACD histogram bar */}
									<rect
										x={x - Math.max(1, geometry.bodyWidth * 0.42)}
										y={Math.min(histY, geometry.macdMid)}
										width={Math.max(1.5, geometry.bodyWidth * 0.84)}
										height={Math.max(Math.abs(histY - geometry.macdMid), 0.8)}
										fill={bar.hist >= 0 ? 'rgba(227, 59, 70, 0.55)' : 'rgba(20, 134, 95, 0.55)'}
									/>
								</g>
							);
						})}

						{/* Moving averages */}
						{geometry.ma233Lines.map((pts, idx) => (
							<polyline key={`ma233-${idx}`} fill="none" stroke="#7c3aed" strokeWidth="1.4" points={pts} />
						))}
						{geometry.ma55Lines.map((pts, idx) => (
							<polyline key={`ma55-${idx}`} fill="none" stroke="#d97706" strokeWidth="1.6" points={pts} />
						))}
						{geometry.ma20Lines.map((pts, idx) => (
							<polyline key={`ma20-${idx}`} fill="none" stroke="#0ea5e9" strokeWidth="1.5" points={pts} />
						))}

						{/* DIF / DEA lines */}
						{bars.length >= 2 && (
							<>
								<polyline fill="none" stroke="#2563eb" strokeWidth="1.25" points={geometry.deaLine} />
								<polyline fill="none" stroke="#e33b46" strokeWidth="1.35" points={geometry.difLine} />
							</>
						)}

						{/* Structural event markers */}
						{(series?.markers || []).map((marker, idx) => {
							if (marker.bar_index < 0 || marker.bar_index >= bars.length) return null;
							const x = geometry.xOf(marker.bar_index);
							const bar = bars[marker.bar_index];
							const isTop = marker.tone === 'down' || marker.kind === 'div_top';
							const y = isTop ? Math.max(geometry.priceTop + 10, geometry.yPrice(bar.high) - 10) : Math.min(geometry.priceBottom - 4, geometry.yPrice(bar.low) + 14);
							const fill = marker.tone === 'up' ? '#e33b46' : marker.tone === 'down' ? '#14865f' : '#b9770e';
							return (
								<g key={`${marker.kind}-${marker.bar_index}-${idx}`}>
									<rect x={x - 16} y={y - 9} width={32} height={13} rx={3} fill={fill} opacity="0.92" />
									<text x={x} y={y + 0.5} textAnchor="middle" fontSize="8.5" fontWeight="700" fill="#ffffff">{marker.label}</text>
								</g>
							);
						})}

						{/* Hover crosshair */}
						{hoverIdx !== null && hoverIdx < bars.length && (
							<line
								x1={geometry.xOf(hoverIdx)}
								x2={geometry.xOf(hoverIdx)}
								y1={geometry.priceTop}
								y2={geometry.macdBottom}
								stroke="var(--theme-blue)"
								strokeDasharray="3 3"
								strokeWidth="1"
							/>
						)}

						{/* X-axis timestamps */}
						{geometry.xTicks.map((idx) => (
							<text
								key={idx}
								x={geometry.xOf(idx)}
								y={geometry.height - 4}
								textAnchor={idx === 0 ? 'start' : idx === bars.length - 1 ? 'end' : 'middle'}
								fontSize="9.5"
								fill="var(--theme-muted)"
							>
								{bars[idx]?.time.slice(5)}
							</text>
						))}
					</svg>
				</div>
			)}
		</section>
	);
}

export function stateClass(state: number) {
	switch (state) {
		case 3: return 's3';
		case 2: return 's2';
		case 1: return 's1';
		case -1: return 'sm1';
		case -2: return 'sm2';
		case -3: return 'sm3';
		default: return 's0';
	}
}
