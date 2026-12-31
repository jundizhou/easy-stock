package tradermodel

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"easy-stock/backend/internal/foundation"
)

const DefaultDisclaimer = "本模块严格按照技术结构规则与公开行情自动计算，仅供盘面结构研究参考，不构成任何投资建议、收益承诺或个股推荐。"

// AnalyzeInput supplies the native multi-period bars and optional breadth overlay for XueZong analysis.
type AnalyzeInput struct {
	Symbol      string
	Name        string
	ChartPeriod string // one of the 14 cycle IDs; defaults to dominant/15m
	Now         time.Time
	NativeBars  map[string][]foundation.KLine // keys: "1", "5", "15", "30", "60", "day", "week", "month"
	Breadth     BreadthOverlay
	Warnings    []string
}

type computedCycle struct {
	spec       CycleSpec
	bars       []ResampledBar
	dif        []float64
	dea        []float64
	hist       []float64
	states     []int
	ma20       []float64
	ma55       []float64
	ma233      []float64
	bollUp     []float64
	bollLow    []float64
	forming    bool
	confirmIdx int
	snapshot   CycleSnapshot
	markers    []ChartMarker
}

// AnalyzeXueZong executes the complete deterministic 14-cycle XueZong structural engine.
func AnalyzeXueZong(in AnalyzeInput) XueZongMarketAnalysis {
	now := in.Now
	if now.IsZero() {
		now = time.Now()
	}
	nowCN := now.In(foundation.AStockLocation)

	bench := LookupBenchmark(in.Symbol)
	name := strings.TrimSpace(in.Name)
	if name == "" {
		name = bench.Name
	}

	out := XueZongMarketAnalysis{
		Symbol:       in.Symbol,
		Name:         name,
		Role:         bench.Role,
		Supported:    SupportedIndexes,
		GeneratedAt:  nowCN,
		SessionPhase: sessionPhaseCN(nowCN),
		Breadth:      in.Breadth,
		Warnings:     append([]string(nil), in.Warnings...),
		Disclaimer:   DefaultDisclaimer,
	}

	g1Computed := make([]*computedCycle, len(Group1Specs))
	for i, spec := range Group1Specs {
		g1Computed[i] = computeSingleCycle(spec, buildCycleBars(spec, in.NativeBars), nowCN)
	}
	g2Computed := make([]*computedCycle, len(Group2Specs))
	for i, spec := range Group2Specs {
		g2Computed[i] = computeSingleCycle(spec, buildCycleBars(spec, in.NativeBars), nowCN)
	}

	// Cross-cycle linkages strictly within each parallel group (never mixing Group 1 and Group 2).
	linkGroupCycles(g1Computed)
	linkGroupCycles(g2Computed)

	out.Group1 = make([]CycleSnapshot, len(g1Computed))
	for i, c := range g1Computed {
		out.Group1[i] = c.snapshot
	}
	out.Group2 = make([]CycleSnapshot, len(g2Computed))
	for i, c := range g2Computed {
		out.Group2[i] = c.snapshot
	}

	// Latest price & daily change from daily bars (falling back to any available cycle).
	if dayC := findComputed(g1Computed, "day"); dayC != nil && dayC.snapshot.Available {
		out.LatestPrice = dayC.snapshot.Close
		out.DailyChangePct = dayC.snapshot.ChangePct
	} else {
		for _, c := range append(append([]*computedCycle(nil), g1Computed...), g2Computed...) {
			if c.snapshot.Available && c.snapshot.Close > 0 {
				out.LatestPrice = c.snapshot.Close
				out.DailyChangePct = c.snapshot.ChangePct
				break
			}
		}
	}

	// Confluence zones across both groups (15F and above, plus 5F when intraday) and Swing Fibonacci.
	out.Confluences = computeConfluenceZones(out.LatestPrice, out.Group1, out.Group2)
	if dayC := findComputed(g1Computed, "day"); dayC != nil && len(dayC.bars) >= 15 {
		out.Fibonacci = computeSwingFibonacci(dayC)
	}

	// Cross-cycle transmission / skip-level highlights.
	out.Transmissions = buildTransmissionItems(g1Computed, g2Computed)

	// Enhance breadth overlay with index-vs-breadth divergence detection.
	out.Breadth = finalizeBreadthOverlay(out.Breadth, out.DailyChangePct, out.Name)

	// Deterministic zero-token discipline & conditional rules.
	out.Discipline = buildDisciplinePlan(g1Computed, g2Computed, out.Confluences, out.Breadth, out.LatestPrice)

	// Select chart series (default to requested period, else recommended operating cycle, else 15m/day).
	chartID := strings.TrimSpace(in.ChartPeriod)
	if !ValidCycleID(chartID) {
		chartID = out.Discipline.RecommendedOpCycle
	}
	selected := findComputed(g1Computed, chartID)
	if selected == nil {
		selected = findComputed(g2Computed, chartID)
	}
	if selected == nil || !selected.snapshot.Available {
		selected = findComputed(g1Computed, "15m")
	}
	if selected == nil || !selected.snapshot.Available {
		selected = findComputed(g1Computed, "day")
	}
	if selected != nil {
		out.Chart = buildChartSeries(selected, 120)
	}

	return out
}

func buildCycleBars(spec CycleSpec, native map[string][]foundation.KLine) []ResampledBar {
	raw := native[spec.SourcePeriod]
	if len(raw) == 0 {
		return nil
	}
	switch spec.ID {
	case "3m":
		return Resample3M(raw)
	case "120m":
		return Resample120M(raw)
	case "2d", "2w":
		return ResamplePairByYear(raw)
	case "2m":
		return ResampleMonthGroup(raw, 2)
	case "quarter":
		return ResampleMonthGroup(raw, 3)
	default:
		return WrapNativeKLines(raw)
	}
}

func computeSingleCycle(spec CycleSpec, bars []ResampledBar, nowCN time.Time) *computedCycle {
	c := &computedCycle{
		spec: spec,
		bars: bars,
		snapshot: CycleSnapshot{
			ID:           spec.ID,
			Label:        spec.Label,
			Group:        spec.Group,
			Order:        spec.Order,
			SourcePeriod: spec.SourcePeriod,
			Synthetic:    spec.Synthetic,
			ResampleRule: spec.ResampleRule,
			BarCount:     len(bars),
			Divergence:   DivergenceSignal{Kind: "none", Label: "无明显背离", ProtectionStatus: "none"},
			FirstTouch:   FirstTouchStatus{Direction: "none", Status: "none", Label: "未触发"},
			TrendSegment: "range",
			TrendLabel:   "震荡过渡",
			RejectCross:  "none",
		},
	}
	if len(bars) < 2 {
		c.snapshot.Available = false
		c.snapshot.Warning = "K线样本不足，暂无法计算六态与均线结构"
		return c
	}

	n := len(bars)
	closes := make([]float64, n)
	for i, b := range bars {
		closes[i] = b.Bar.Close
	}

	c.dif, c.dea, c.hist = computeMACD(closes)
	c.states = make([]int, n)
	for i := 0; i < n; i++ {
		c.states[i] = ClassifyMACDState(c.dif[i], c.dea[i])
	}
	c.ma20, c.bollUp, c.bollLow = computeBoll(closes, 20, 2.0)
	c.ma55 = computeSMA(closes, 55)
	c.ma233 = computeSMA(closes, 233)

	c.forming = isBarIntradayForming(spec.ID, bars[n-1], nowCN)
	c.confirmIdx = n - 1
	if c.forming && n >= 2 {
		c.confirmIdx = n - 2
	}

	lastBar := bars[n-1].Bar
	c.snapshot.Available = true
	c.snapshot.Close = round2(lastBar.Close)
	c.snapshot.ChangePct = round2(lastBar.ChangePercent)
	c.snapshot.LastBarTime = formatBarTime(spec.ID, lastBar.Time)
	c.snapshot.IntradayForming = c.forming
	c.snapshot.PartialBar = bars[n-1].Partial

	c.snapshot.Confirmed = buildMACDSnapshot(bars, c.dif, c.dea, c.hist, c.states, c.confirmIdx, spec.ID)
	c.snapshot.Live = buildMACDSnapshot(bars, c.dif, c.dea, c.hist, c.states, n-1, spec.ID)
	if c.forming && c.snapshot.Live.State != c.snapshot.Confirmed.State {
		c.snapshot.LiveShiftHint = fmt.Sprintf("盘中拟变：%s → %s（收盘前不回填确认态）", c.snapshot.Confirmed.Label, c.snapshot.Live.Label)
	}

	if !math.IsNaN(c.bollUp[c.confirmIdx]) {
		c.snapshot.BollUpper = round2(c.bollUp[c.confirmIdx])
		c.snapshot.BollLower = round2(c.bollLow[c.confirmIdx])
	}

	// Evaluate MA20, MA55, MA233 strictly on confirmed index (with live close distance shown if closed).
	c.snapshot.MA20 = evaluateLineRelation(bars, c.ma20, c.ma55, c.dif, c.dea, c.confirmIdx, false)
	c.snapshot.MA55 = evaluateLineRelation(bars, c.ma55, nil, c.dif, c.dea, c.confirmIdx, true)
	c.snapshot.MA233 = evaluateLineRelation(bars, c.ma233, nil, c.dif, c.dea, c.confirmIdx, false)

	// Fixed First-Touch state machine on MA55.
	var ftMarkers []ChartMarker
	c.snapshot.FirstTouch, ftMarkers = evaluateFirstTouch(spec.ID, bars, c.ma55, c.states, c.confirmIdx)

	// Swing-aware divergence (initially without cross-cycle protection; linkGroupCycles annotates protection).
	var divMarkers []ChartMarker
	c.snapshot.Divergence, divMarkers = detectSwingDivergence(spec.ID, bars, c.dif, c.hist, c.confirmIdx)

	// Reject golden / death cross.
	c.snapshot.RejectCross, c.snapshot.RejectCrossNote = detectRejectCross(c.dif, c.dea, c.states, c.confirmIdx)

	// Trend segment classification (main rally / main decline / X-segment candidate / range).
	c.snapshot.TrendSegment, c.snapshot.TrendLabel = classifyTrendSegment(c.snapshot)

	// Collect structural markers for chart rendering.
	c.markers = collectCycleMarkers(spec.ID, bars, c.ma20, c.ma55, c.dif, c.dea, ftMarkers, divMarkers)

	return c
}

// ClassifyMACDState implements the exact XueZong 6-state definition.
// Strength reflects trend stability/continuity rather than magnitude.
func ClassifyMACDState(dif, dea float64) int {
	const eps = 1e-9
	if math.Abs(dif-dea) <= eps {
		return 0
	}
	if dif > dea {
		if dif >= 0 && dea <= 0 {
			return 3 // 极强
		}
		if dif > 0 && dea > 0 {
			return 2 // 强
		}
		return 1 // 中性偏强
	}
	// dif < dea
	if dif <= 0 && dea >= 0 {
		return -3 // 极弱
	}
	if dif < 0 && dea < 0 {
		return -2 // 弱
	}
	return -1 // 中性偏弱
}

// MACDStateLabel returns the Chinese label for a 6-state code.
func MACDStateLabel(state int) string {
	switch state {
	case 3:
		return "极强(+3)"
	case 2:
		return "强(+2)"
	case 1:
		return "中性偏强(+1)"
	case -1:
		return "中性偏弱(-1)"
	case -2:
		return "弱(-2)"
	case -3:
		return "极弱(-3)"
	default:
		return "边界(0)"
	}
}

func computeMACD(closes []float64) (dif, dea, hist []float64) {
	n := len(closes)
	dif = make([]float64, n)
	dea = make([]float64, n)
	hist = make([]float64, n)
	if n == 0 {
		return
	}
	ema12 := closes[0]
	ema26 := closes[0]
	const k12 = 2.0 / 13.0
	const k26 = 2.0 / 27.0
	const k9 = 2.0 / 10.0
	for i := 0; i < n; i++ {
		if i > 0 {
			ema12 = closes[i]*k12 + ema12*(1-k12)
			ema26 = closes[i]*k26 + ema26*(1-k26)
		}
		dif[i] = ema12 - ema26
		if i == 0 {
			dea[i] = dif[i]
		} else {
			dea[i] = dif[i]*k9 + dea[i-1]*(1-k9)
		}
		hist[i] = 2 * (dif[i] - dea[i])
	}
	return
}

func computeSMA(values []float64, period int) []float64 {
	n := len(values)
	out := make([]float64, n)
	for i := range out {
		out[i] = math.NaN()
	}
	if period <= 0 || n < period {
		return out
	}
	sum := 0.0
	for i := 0; i < n; i++ {
		sum += values[i]
		if i >= period {
			sum -= values[i-period]
		}
		if i >= period-1 {
			out[i] = sum / float64(period)
		}
	}
	return out
}

func computeBoll(values []float64, period int, mult float64) (mid, upper, lower []float64) {
	n := len(values)
	mid = computeSMA(values, period)
	upper = make([]float64, n)
	lower = make([]float64, n)
	for i := range upper {
		upper[i] = math.NaN()
		lower[i] = math.NaN()
	}
	if period <= 1 || n < period {
		return
	}
	for i := period - 1; i < n; i++ {
		m := mid[i]
		variance := 0.0
		for j := i - period + 1; j <= i; j++ {
			d := values[j] - m
			variance += d * d
		}
		sd := math.Sqrt(variance / float64(period))
		upper[i] = m + mult*sd
		lower[i] = m - mult*sd
	}
	return
}

func buildMACDSnapshot(bars []ResampledBar, dif, dea, hist []float64, states []int, idx int, cycleID string) MACDStateSnapshot {
	st := states[idx]
	streak := 1
	for i := idx - 1; i >= 0 && states[i] == st; i-- {
		streak++
	}
	prevState := 0
	for i := idx - streak; i >= 0; i-- {
		if states[i] != st {
			prevState = states[i]
			break
		}
	}
	return MACDStateSnapshot{
		State:     st,
		Label:     MACDStateLabel(st),
		DIF:       round3(dif[idx]),
		DEA:       round3(dea[idx]),
		Hist:      round3(hist[idx]),
		Streak:    streak,
		PrevState: prevState,
		PrevLabel: MACDStateLabel(prevState),
		BarTime:   formatBarTime(cycleID, bars[idx].Bar.Time),
	}
}

func evaluateLineRelation(bars []ResampledBar, line []float64, errorBandLine []float64, dif, dea []float64, idx int, isMA55 bool) LineRelation {
	if idx < 0 || idx >= len(line) || math.IsNaN(line[idx]) || line[idx] <= 0 {
		return LineRelation{Available: false, Position: "unknown"}
	}
	cur := bars[idx].Bar
	val := line[idx]
	distPct := (cur.Close - val) / val * 100
	pos := "touch"
	if distPct > 0.12 {
		pos = "above"
	} else if distPct < -0.12 {
		pos = "below"
	}

	consecAbove := 0
	for i := idx; i >= 0 && !math.IsNaN(line[i]); i-- {
		if bars[i].Bar.Close > line[i] {
			consecAbove++
		} else {
			break
		}
	}
	consecBelow := 0
	for i := idx; i >= 0 && !math.IsNaN(line[i]); i-- {
		if bars[i].Bar.Close < line[i] {
			consecBelow++
		} else {
			break
		}
	}

	// Long-candle break:
	// - For MA20: single bar piercing across the entire MA20–MA55 error band (from above MA20 straight to below MA55, or vice versa).
	// - For MA55: single wide bar crossing MA55 and closing > 1.2% beyond MA55.
	longDown := false
	longUp := false
	if idx > 0 {
		prev := bars[idx-1].Bar
		if !isMA55 && errorBandLine != nil && !math.IsNaN(errorBandLine[idx]) && errorBandLine[idx] > 0 {
			ma55v := errorBandLine[idx]
			if cur.Close < val && cur.Close < ma55v && (cur.Open >= val*0.998 || prev.Close >= line[idx-1]*0.998) {
				longDown = true
			}
			if cur.Close > val && cur.Close > ma55v && (cur.Open <= val*1.002 || prev.Close <= line[idx-1]*1.002) {
				longUp = true
			}
		} else if isMA55 {
			if cur.Close < val*0.988 && (cur.Open >= val*0.998 || prev.Close >= line[idx-1]*0.998) {
				longDown = true
			}
			if cur.Close > val*1.012 && (cur.Open <= val*1.002 || prev.Close <= line[idx-1]*1.002) {
				longUp = true
			}
		}
	}

	effDown := consecBelow >= 4 || longDown
	effUp := consecAbove >= 4 || longUp
	deaConfirmed := false
	if isMA55 {
		if cur.Close < val {
			deaConfirmed = dif[idx] < 0 && dea[idx] < 0
		} else if cur.Close > val {
			deaConfirmed = dif[idx] > 0 && dea[idx] > 0
		}
	}

	spikeOnly := false
	if !effDown && cur.Low < val && cur.Close >= val {
		spikeOnly = true
	} else if !effUp && cur.High > val && cur.Close <= val {
		spikeOnly = true
	} else if (consecBelow > 0 && consecBelow < 4 && !longDown) || (consecAbove > 0 && consecAbove < 4 && !longUp) {
		spikeOnly = true
	}

	// Count distinct pullback waves to this line since last effective side change (up to 40 bars lookback).
	pullbackCount := countPullbacks(bars, line, idx)

	note := ""
	switch {
	case longDown:
		if isMA55 {
			note = "长阴有效跌破MA55"
		} else {
			note = "长阴穿破MA20-MA55误差带"
		}
	case consecBelow >= 4:
		if isMA55 && !deaConfirmed {
			note = fmt.Sprintf("连收线下%d根（价格有效跌破，待DEA下零轴确认）", consecBelow)
		} else {
			note = fmt.Sprintf("连收线下%d根（有效跌破）", consecBelow)
		}
	case longUp:
		if isMA55 {
			note = "长阳有效突破MA55"
		} else {
			note = "长阳收复MA20-MA55误差带"
		}
	case consecAbove >= 4:
		if isMA55 && !deaConfirmed {
			note = fmt.Sprintf("连收线上%d根（价格站稳，待DEA上零轴确认）", consecAbove)
		} else {
			note = fmt.Sprintf("连收线上%d根（站稳线上）", consecAbove)
		}
	case spikeOnly && cur.Low < val && cur.Close >= val:
		note = "盘中刺穿收回（非有效跌破）"
	case spikeOnly && cur.High > val && cur.Close <= val:
		note = "盘中上刺回落（非有效突破）"
	case consecBelow > 0 && consecBelow < 4:
		note = fmt.Sprintf("线下第%d根（未满4根，观察确认）", consecBelow)
	case consecAbove > 0 && consecAbove < 4:
		note = fmt.Sprintf("线上第%d根（未满4根，观察站稳）", consecAbove)
	}

	return LineRelation{
		Value:               round2(val),
		Available:           true,
		DistancePct:         round2(distPct),
		Position:            pos,
		ConsecutiveAbove:    consecAbove,
		ConsecutiveBelow:    consecBelow,
		EffectiveBreakDown:  effDown,
		EffectiveBreakUp:    effUp,
		LongCandleBreakDown: longDown,
		LongCandleBreakUp:   longUp,
		SpikeOnly:           spikeOnly,
		BreakNote:           note,
		PullbackCount:       pullbackCount,
		DEAConfirmed:        deaConfirmed,
	}
}

// countPullbacks counts distinct retests of a moving average while on the current side of the line.
func countPullbacks(bars []ResampledBar, line []float64, idx int) int {
	if idx <= 0 || math.IsNaN(line[idx]) {
		return 0
	}
	above := bars[idx].Bar.Close >= line[idx]
	start := idx - 45
	if start < 0 {
		start = 0
	}
	// Walk backward until an effective break on the opposite side (4 closes) resets the wave.
	oppRun := 0
	waveStart := start
	for i := idx; i >= start; i-- {
		if math.IsNaN(line[i]) {
			waveStart = i + 1
			break
		}
		onSide := bars[i].Bar.Close >= line[i]
		if !above {
			onSide = bars[i].Bar.Close <= line[i]
		}
		if !onSide {
			oppRun++
			if oppRun >= 4 {
				waveStart = i + oppRun
				break
			}
		} else {
			oppRun = 0
		}
	}
	if waveStart > idx {
		return 0
	}
	touches := 0
	armed := false
	inTouch := false
	for i := waveStart; i <= idx; i++ {
		if math.IsNaN(line[i]) || line[i] <= 0 {
			continue
		}
		b := bars[i].Bar
		val := line[i]
		if above {
			if b.Low > val*1.004 {
				armed = true
				inTouch = false
			} else if armed && b.Low <= val*1.003 {
				if !inTouch {
					touches++
					inTouch = true
				}
			}
		} else {
			if b.High < val*0.996 {
				armed = true
				inTouch = false
			} else if armed && b.High >= val*0.997 {
				if !inTouch {
					touches++
					inTouch = true
				}
			}
		}
	}
	return touches
}

// evaluateFirstTouch implements the fixed First-Touch state machine (fixing the XZ15.txt premature-burn bug).
// Only arms once price has cleanly established above MA55 (for +3) or below MA55 (for -3) during the active extreme window.
func evaluateFirstTouch(cycleID string, bars []ResampledBar, ma55 []float64, states []int, idx int) (FirstTouchStatus, []ChartMarker) {
	none := FirstTouchStatus{Direction: "none", Status: "none", Label: "非极态窗口"}
	if idx < 0 || math.IsNaN(ma55[idx]) {
		return none, nil
	}

	// Look back for the most recent extreme window (+3 or -3) that has not been cancelled by an opposite extreme.
	winStart := -1
	winDir := 0 // +3 or -3
	for i := idx; i >= 0 && i >= idx-60; i-- {
		if states[i] == 3 || states[i] == -3 {
			winDir = states[i]
			winStart = i
			for winStart > 0 && states[winStart-1] == winDir {
				winStart--
			}
			break
		}
	}
	if winStart < 0 {
		return none, nil
	}

	var markers []ChartMarker
	armed := false
	triggered := false
	triggerIdx := -1
	consecBreak := 0
	invalidated := false

	for i := winStart; i <= idx; i++ {
		if math.IsNaN(ma55[i]) || ma55[i] <= 0 {
			continue
		}
		b := bars[i].Bar
		val := ma55[i]
		if winDir == 3 {
			if !armed {
				// Fix XZ15 bug: only arm once price cleanly clears MA55 (Close > MA55 and Low > MA55).
				if b.Close > val && b.Low > val {
					armed = true
				}
				continue
			}
			if !triggered && b.Low <= val*1.002 {
				triggered = true
				triggerIdx = i
				markers = append(markers, ChartMarker{
					BarIndex: i,
					Time:     formatBarTime(cycleID, b.Time),
					Price:    round2(b.Low),
					Kind:     "first_touch_up",
					Label:    "首触55",
					Tone:     "up",
				})
			}
			if triggered {
				if b.Close < val {
					consecBreak++
					if consecBreak >= 4 {
						invalidated = true
					}
				} else {
					consecBreak = 0
				}
			}
		} else {
			if !armed {
				if b.Close < val && b.High < val {
					armed = true
				}
				continue
			}
			if !triggered && b.High >= val*0.998 {
				triggered = true
				triggerIdx = i
				markers = append(markers, ChartMarker{
					BarIndex: i,
					Time:     formatBarTime(cycleID, b.Time),
					Price:    round2(b.High),
					Kind:     "first_touch_down",
					Label:    "首压55",
					Tone:     "down",
				})
			}
			if triggered {
				if b.Close > val {
					consecBreak++
					if consecBreak >= 4 {
						invalidated = true
					}
				} else {
					consecBreak = 0
				}
			}
		}
	}

	dir := "support"
	if winDir == -3 {
		dir = "resistance"
	}
	if !armed {
		label := "极强窗口·待站稳MA55后布防"
		if winDir == -3 {
			label = "极弱窗口·待脱离MA55后布防"
		}
		return FirstTouchStatus{Direction: dir, Status: "none", Label: label, Level: round2(ma55[idx])}, markers
	}
	if !triggered {
		label := "待首触MA55（支撑有效）"
		note := fmt.Sprintf("极强窗口已脱离MA55，首次回踩 %.2f 一带可观察承接", ma55[idx])
		if winDir == -3 {
			label = "待首压MA55（压制有效）"
			note = fmt.Sprintf("极弱窗口已远离MA55，首次反抽 %.2f 一带易受压", ma55[idx])
		}
		return FirstTouchStatus{Direction: dir, Status: "armed", Label: label, Level: round2(ma55[idx]), Note: note}, markers
	}
	triggerTime := formatBarTime(cycleID, bars[triggerIdx].Bar.Time)
	if invalidated {
		label := "首触已失效（有效跌破MA55）"
		if winDir == -3 {
			label = "首压已突破（有效站上MA55）"
		}
		return FirstTouchStatus{Direction: dir, Status: "invalidated", Label: label, TriggerAt: triggerTime, Level: round2(ma55[idx])}, markers
	}
	if idx-triggerIdx <= 2 {
		label := "首触触发中"
		if winDir == -3 {
			label = "首压触发中"
		}
		return FirstTouchStatus{Direction: dir, Status: "triggered", Label: label, TriggerAt: triggerTime, Level: round2(ma55[idx])}, markers
	}
	label := "首触承接有效"
	if winDir == -3 {
		label = "首压遇阻有效"
	}
	return FirstTouchStatus{Direction: dir, Status: "held", Label: label, TriggerAt: triggerTime, Level: round2(ma55[idx])}, markers
}

// detectSwingDivergence compares the latest confirmed 5-bar fractal against the highest/lowest prior swing fractal
// within a 60-bar lookback window (fixing XZDIV.txt's adjacent-fractal-only limitation).
func detectSwingDivergence(cycleID string, bars []ResampledBar, dif, hist []float64, idx int) (DivergenceSignal, []ChartMarker) {
	none := DivergenceSignal{Kind: "none", Label: "无明显背离", ProtectionStatus: "none"}
	if idx < 12 {
		return none, nil
	}
	start := idx - 65
	if start < 2 {
		start = 2
	}
	end := idx - 2 // need 2 right neighbors to confirm a 5-bar fractal without lookahead bias

	var highs, lows []int
	for i := start; i <= end; i++ {
		h := bars[i].Bar.High
		if h >= bars[i-2].Bar.High && h >= bars[i-1].Bar.High && h >= bars[i+1].Bar.High && h >= bars[i+2].Bar.High {
			highs = append(highs, i)
		}
		l := bars[i].Bar.Low
		if l <= bars[i-2].Bar.Low && l <= bars[i-1].Bar.Low && l <= bars[i+1].Bar.Low && l <= bars[i+2].Bar.Low {
			lows = append(lows, i)
		}
	}

	var topSig, botSig *DivergenceSignal
	var topBar, botBar int

	if len(highs) >= 2 {
		p2 := highs[len(highs)-1]
		if idx-p2 <= 18 && dif[p2] > 0 {
			// Compare against the highest DIF peak among prior swing highs (min separation 4 bars).
			bestP1 := -1
			for _, p1 := range highs[:len(highs)-1] {
				if p2-p1 < 4 || dif[p1] <= 0 {
					continue
				}
				if bestP1 < 0 || dif[p1] > dif[bestP1] {
					bestP1 = p1
				}
			}
			if bestP1 >= 0 && bars[p2].Bar.High > bars[bestP1].Bar.High && dif[p2] < dif[bestP1]*0.96 {
				topBar = p2
				topSig = &DivergenceSignal{
					Kind:        "top",
					Label:       "顶背离",
					Pivot1Time:  formatBarTime(cycleID, bars[bestP1].Bar.Time),
					Pivot1Price: round2(bars[bestP1].Bar.High),
					Pivot1DIF:   round3(dif[bestP1]),
					Pivot2Time:  formatBarTime(cycleID, bars[p2].Bar.Time),
					Pivot2Price: round2(bars[p2].Bar.High),
					Pivot2DIF:   round3(dif[p2]),
				}
			}
		}
	}

	if len(lows) >= 2 {
		p2 := lows[len(lows)-1]
		if idx-p2 <= 18 && dif[p2] < 0 {
			bestP1 := -1
			for _, p1 := range lows[:len(lows)-1] {
				if p2-p1 < 4 || dif[p1] >= 0 {
					continue
				}
				if bestP1 < 0 || dif[p1] < dif[bestP1] {
					bestP1 = p1
				}
			}
			if bestP1 >= 0 && bars[p2].Bar.Low < bars[bestP1].Bar.Low && dif[p2] > dif[bestP1]*0.96 {
				botBar = p2
				botSig = &DivergenceSignal{
					Kind:        "bottom",
					Label:       "底背离",
					Pivot1Time:  formatBarTime(cycleID, bars[bestP1].Bar.Time),
					Pivot1Price: round2(bars[bestP1].Bar.Low),
					Pivot1DIF:   round3(dif[bestP1]),
					Pivot2Time:  formatBarTime(cycleID, bars[p2].Bar.Time),
					Pivot2Price: round2(bars[p2].Bar.Low),
					Pivot2DIF:   round3(dif[p2]),
				}
			}
		}
	}

	// Pick the more recent divergence if both exist.
	var chosen *DivergenceSignal
	var chosenIdx int
	if topSig != nil && (botSig == nil || topBar >= botBar) {
		chosen = topSig
		chosenIdx = topBar
	} else if botSig != nil {
		chosen = botSig
		chosenIdx = botBar
	}
	if chosen == nil {
		return none, nil
	}
	marker := ChartMarker{
		BarIndex: chosenIdx,
		Time:     chosen.Pivot2Time,
		Price:    chosen.Pivot2Price,
		Kind:     "div_" + chosen.Kind,
		Label:    chosen.Label,
		Tone:     "warn",
	}
	return *chosen, []ChartMarker{marker}
}

func detectRejectCross(dif, dea []float64, states []int, idx int) (string, string) {
	if idx < 6 {
		return "none", ""
	}
	// Reject death cross: DIF > DEA > 0, spread contracted sharply 1-4 bars ago, now re-expanding upward.
	if dif[idx] > dea[idx] && dea[idx] > 0 && states[idx] == 2 {
		curSpread := dif[idx] - dea[idx]
		minSpread := curSpread
		minIdx := idx
		for i := idx - 1; i >= idx-5 && i >= 0; i-- {
			if dif[i] <= dea[i] {
				minIdx = -1
				break
			}
			sp := dif[i] - dea[i]
			if sp < minSpread {
				minSpread = sp
				minIdx = i
			}
		}
		if minIdx > 0 && minIdx < idx {
			priorPeak := 0.0
			for i := minIdx - 1; i >= minIdx-6 && i >= 0; i-- {
				if sp := dif[i] - dea[i]; sp > priorPeak {
					priorPeak = sp
				}
			}
			if priorPeak > 0 && minSpread <= priorPeak*0.35 && curSpread >= minSpread*1.35 {
				return "reject_death", "水上拒绝死叉（多头再加速信号）"
			}
		}
	}
	// Reject golden cross: DIF < DEA < 0, negative spread narrowed then re-expanded downward.
	if dif[idx] < dea[idx] && dea[idx] < 0 && states[idx] == -2 {
		curSpread := dea[idx] - dif[idx]
		minSpread := curSpread
		minIdx := idx
		for i := idx - 1; i >= idx-5 && i >= 0; i-- {
			if dif[i] >= dea[i] {
				minIdx = -1
				break
			}
			sp := dea[i] - dif[i]
			if sp < minSpread {
				minSpread = sp
				minIdx = i
			}
		}
		if minIdx > 0 && minIdx < idx {
			priorPeak := 0.0
			for i := minIdx - 1; i >= minIdx-6 && i >= 0; i-- {
				if sp := dea[i] - dif[i]; sp > priorPeak {
					priorPeak = sp
				}
			}
			if priorPeak > 0 && minSpread <= priorPeak*0.35 && curSpread >= minSpread*1.35 {
				return "reject_golden", "水下拒绝金叉（空头再加速信号）"
			}
		}
	}
	return "none", ""
}

func classifyTrendSegment(snap CycleSnapshot) (string, string) {
	st := snap.Confirmed.State
	above20 := snap.MA20.Available && snap.MA20.Position != "below" && !snap.MA20.EffectiveBreakDown
	above55 := !snap.MA55.Available || (!snap.MA55.EffectiveBreakDown && snap.MA55.Position != "below")
	below20 := snap.MA20.Available && snap.MA20.Position != "above" && !snap.MA20.EffectiveBreakUp
	below55 := !snap.MA55.Available || (!snap.MA55.EffectiveBreakUp && snap.MA55.Position != "above")

	if (st == 3 || st == 2) && above20 && above55 {
		return "main_up", "主涨段"
	}
	if (st == -3 || st == -2) && below20 && below55 {
		return "main_down", "主跌段"
	}
	if (st == 3 || st == 2 || st == -1) && snap.MA55.Available && !snap.MA55.EffectiveBreakDown && snap.MA20.Position == "below" {
		return "x_candidate_up", "疑似上涨X段（待后验确认）"
	}
	if (st == -3 || st == -2 || st == 1) && snap.MA55.Available && !snap.MA55.EffectiveBreakUp && snap.MA20.Position == "above" {
		return "x_candidate_down", "疑似下跌X段（待后验确认）"
	}
	return "range", "震荡过渡"
}

// linkGroupCycles applies strictly intra-group N-1 / N+1 / N+2 rules (protection, divergence invalidation, pullback reset).
func linkGroupCycles(cycles []*computedCycle) {
	for i, c := range cycles {
		if !c.snapshot.Available {
			continue
		}
		var nMinus1, nPlus1, nPlus2 *computedCycle
		if i-1 >= 0 && cycles[i-1].snapshot.Available {
			nMinus1 = cycles[i-1]
		}
		if i+1 < len(cycles) && cycles[i+1].snapshot.Available {
			nPlus1 = cycles[i+1]
		}
		if i+2 < len(cycles) && cycles[i+2].snapshot.Available {
			nPlus2 = cycles[i+2]
		}

		// Pullback count reset: when N+1 MA20 is cleanly holding (above with no break), reset N's MA20 pullback fatigue flag.
		if nPlus1 != nil && nPlus1.snapshot.MA20.Available {
			if c.snapshot.MA20.Position == "above" && nPlus1.snapshot.MA20.Position == "above" && !nPlus1.snapshot.MA20.EffectiveBreakDown && nPlus1.snapshot.MA20.PullbackCount > 0 {
				c.snapshot.MA20.PullbackResetHigher = true
			}
		}

		// N+2 protection annotation on N cycle's MA55.
		n2ExtremeUp := false
		n2ExtremeDown := false
		if nPlus2 != nil {
			if nPlus2.snapshot.Confirmed.State == 3 {
				n2ExtremeUp = true
				c.snapshot.N2Protection = fmt.Sprintf("受 %s(+3极强) 保护：本周期MA55(%.2f)为首触支撑锚，禁止逆势做空", nPlus2.spec.Label, c.snapshot.MA55.Value)
			} else if nPlus2.snapshot.Confirmed.State == -3 {
				n2ExtremeDown = true
				c.snapshot.N2Protection = fmt.Sprintf("受 %s(-3极弱) 压制：本周期MA55(%.2f)为首压防线，禁止左侧盲抄", nPlus2.spec.Label, c.snapshot.MA55.Value)
			}
		}

		// N-1 BOLL mid (MA20) maintenance reference.
		if nMinus1 != nil && nMinus1.snapshot.MA20.Available {
			if nMinus1.snapshot.MA20.EffectiveBreakDown {
				c.snapshot.N1MaintainRef = fmt.Sprintf("%s中轨(%.2f)已有效跌破", nMinus1.spec.Label, nMinus1.snapshot.MA20.Value)
			} else if nMinus1.snapshot.MA20.EffectiveBreakUp {
				c.snapshot.N1MaintainRef = fmt.Sprintf("%s中轨(%.2f)已站稳维护", nMinus1.spec.Label, nMinus1.snapshot.MA20.Value)
			} else {
				c.snapshot.N1MaintainRef = fmt.Sprintf("%s中轨(%.2f)附近博弈", nMinus1.spec.Label, nMinus1.snapshot.MA20.Value)
			}
		}

		// Protection-aware divergence tagging.
		if c.snapshot.Divergence.Kind == "top" {
			n1Broken := nMinus1 != nil && nMinus1.snapshot.MA20.EffectiveBreakDown
			ma55Broken := c.snapshot.MA55.EffectiveBreakDown
			if (n2ExtremeUp || c.snapshot.TrendSegment == "main_up") && !n1Broken && !ma55Broken {
				c.snapshot.Divergence.ProtectionStatus = "protected"
				c.snapshot.Divergence.ProtectionLabel = "受保护暂无效"
				reasons := []string{}
				if n2ExtremeUp && nPlus2 != nil {
					reasons = append(reasons, fmt.Sprintf("%s处于+3极强保护", nPlus2.spec.Label))
				}
				if c.snapshot.TrendSegment == "main_up" {
					reasons = append(reasons, "本周期仍处于主涨段")
				}
				if nMinus1 != nil {
					reasons = append(reasons, fmt.Sprintf("%s中轨未有效跌破", nMinus1.spec.Label))
				}
				c.snapshot.Divergence.ProtectionReason = strings.Join(reasons, "，") + "；背离暂不作为见顶反转依据"
			} else {
				c.snapshot.Divergence.ProtectionStatus = "active"
				c.snapshot.Divergence.ProtectionLabel = "保护解除·已生效"
				if n1Broken && nMinus1 != nil {
					c.snapshot.Divergence.ProtectionReason = fmt.Sprintf("%s中轨已有效跌破，顶背离保护解除", nMinus1.spec.Label)
				} else if ma55Broken {
					c.snapshot.Divergence.ProtectionReason = "本周期MA55已有效跌破，顶背离已兑现"
				} else {
					c.snapshot.Divergence.ProtectionReason = "无上级极强保护，需警惕结构转弱"
				}
			}
		} else if c.snapshot.Divergence.Kind == "bottom" {
			n1BrokenUp := nMinus1 != nil && nMinus1.snapshot.MA20.EffectiveBreakUp
			ma55BrokenUp := c.snapshot.MA55.EffectiveBreakUp
			if (n2ExtremeDown || c.snapshot.TrendSegment == "main_down") && !n1BrokenUp && !ma55BrokenUp {
				c.snapshot.Divergence.ProtectionStatus = "protected"
				c.snapshot.Divergence.ProtectionLabel = "受压制暂无效"
				reasons := []string{}
				if n2ExtremeDown && nPlus2 != nil {
					reasons = append(reasons, fmt.Sprintf("%s处于-3极弱压制", nPlus2.spec.Label))
				}
				if c.snapshot.TrendSegment == "main_down" {
					reasons = append(reasons, "本周期仍处于主跌段")
				}
				if nMinus1 != nil {
					reasons = append(reasons, fmt.Sprintf("%s中轨未有效站上", nMinus1.spec.Label))
				}
				c.snapshot.Divergence.ProtectionReason = strings.Join(reasons, "，") + "；底背离暂不作为反转依据"
			} else {
				c.snapshot.Divergence.ProtectionStatus = "active"
				c.snapshot.Divergence.ProtectionLabel = "压制解除·已生效"
				if n1BrokenUp && nMinus1 != nil {
					c.snapshot.Divergence.ProtectionReason = fmt.Sprintf("%s中轨已有效站稳，底背离开始兑现", nMinus1.spec.Label)
				} else {
					c.snapshot.Divergence.ProtectionReason = "无上级极弱压制，可结合中轨收复观察修复"
				}
			}
		}

		// Concise per-cycle action hint.
		c.snapshot.ActionHint = buildCycleActionHint(c.snapshot)
	}
}

func buildCycleActionHint(s CycleSnapshot) string {
	switch s.Confirmed.State {
	case 3:
		if s.FirstTouch.Status == "armed" {
			return fmt.Sprintf("极强不做空；回踩MA55(%.2f)看首触承接", s.MA55.Value)
		}
		return "极强不做空；顺势持有并跟踪中轨维护"
	case -3:
		if s.FirstTouch.Status == "armed" {
			return fmt.Sprintf("极弱不做多；反抽MA55(%.2f)防首压回落", s.MA55.Value)
		}
		return "极弱不做多；严格防守等待结构修复"
	case 2:
		if s.RejectCross == "reject_death" {
			return "水上拒绝死叉，偏多顺势观察"
		}
		if s.MA20.EffectiveBreakDown {
			return "强态跌破中轨，防止传导至MA55"
		}
		return "强态运行，以中轨为持仓维护线"
	case -2:
		if s.RejectCross == "reject_golden" {
			return "水下拒绝金叉，弱势防下挫加速"
		}
		if s.MA20.EffectiveBreakUp {
			return "弱态收复中轨，观察能否挑战MA55"
		}
		return "弱态运行，反弹先按压制区对待"
	case 1:
		if s.MA20.EffectiveBreakUp {
			return "水下偏强站稳中轨，观察上穿零轴"
		}
		return "水下反弹过渡，未站稳中轨前不追高"
	case -1:
		if s.MA20.EffectiveBreakDown {
			return "水上死叉且失守中轨，防范向弱态演变"
		}
		return "水上整理回调，盯中轨与MA55支撑"
	default:
		return "MACD零差边界，等待收盘方向确认"
	}
}

func computeConfluenceZones(price float64, g1, g2 []CycleSnapshot) []ConfluenceZone {
	if price <= 0 {
		return nil
	}
	var pts []ConfluenceContributor
	collect := func(list []CycleSnapshot) {
		for _, c := range list {
			// Skip 1m/3m ultra-short lines so macro confluence bands stay high-signal.
			if !c.Available || c.ID == "1m" || c.ID == "3m" {
				continue
			}
			if c.MA20.Available && c.MA20.Value > 0 {
				pts = append(pts, ConfluenceContributor{CycleID: c.ID, CycleLabel: c.Label, Group: c.Group, Line: "MA20", Value: c.MA20.Value})
			}
			if c.MA55.Available && c.MA55.Value > 0 {
				pts = append(pts, ConfluenceContributor{CycleID: c.ID, CycleLabel: c.Label, Group: c.Group, Line: "MA55", Value: c.MA55.Value})
			}
			if c.MA233.Available && c.MA233.Value > 0 {
				pts = append(pts, ConfluenceContributor{CycleID: c.ID, CycleLabel: c.Label, Group: c.Group, Line: "MA233", Value: c.MA233.Value})
			}
		}
	}
	collect(g1)
	collect(g2)
	if len(pts) < 2 {
		return nil
	}
	sort.Slice(pts, func(i, j int) bool { return pts[i].Value < pts[j].Value })

	const tol = 0.005 // ±0.5% tolerance band
	var zones []ConfluenceZone
	cluster := []ConfluenceContributor{pts[0]}
	flush := func(items []ConfluenceContributor) {
		if len(items) < 2 {
			return
		}
		// Require at least 2 distinct cycles so one cycle's MA20+MA55 alone doesn't over-report.
		distinctCycles := map[string]bool{}
		sum := 0.0
		low := items[0].Value
		high := items[0].Value
		for _, it := range items {
			distinctCycles[it.CycleID] = true
			sum += it.Value
			if it.Value < low {
				low = it.Value
			}
			if it.Value > high {
				high = it.Value
			}
		}
		if len(distinctCycles) < 2 {
			return
		}
		center := sum / float64(len(items))
		distPct := (center - price) / price * 100
		if math.Abs(distPct) > 15 {
			return
		}
		kind := "contested"
		label := "多周期博弈带"
		if high < price*0.999 {
			kind = "support"
			label = "联合支撑带"
		} else if low > price*1.001 {
			kind = "resistance"
			label = "联合压力带"
		}
		zones = append(zones, ConfluenceZone{
			Kind:         kind,
			Label:        label,
			Center:       round2(center),
			Low:          round2(low),
			High:         round2(high),
			DistancePct:  round2(distPct),
			Strength:     len(items),
			Contributors: append([]ConfluenceContributor(nil), items...),
		})
	}

	for i := 1; i < len(pts); i++ {
		anchor := cluster[0].Value
		if (pts[i].Value-anchor)/anchor <= tol*2 {
			cluster = append(cluster, pts[i])
		} else {
			flush(cluster)
			cluster = []ConfluenceContributor{pts[i]}
		}
	}
	flush(cluster)

	// Sort closest to current price first, breaking ties by contributor strength.
	sort.Slice(zones, func(i, j int) bool {
		di := math.Abs(zones[i].DistancePct)
		dj := math.Abs(zones[j].DistancePct)
		if math.Abs(di-dj) < 0.25 {
			return zones[i].Strength > zones[j].Strength
		}
		return di < dj
	})
	if len(zones) > 8 {
		zones = zones[:8]
	}
	return zones
}

func computeSwingFibonacci(c *computedCycle) *SwingFibonacci {
	n := len(c.bars)
	if n < 15 {
		return nil
	}
	start := n - 60
	if start < 0 {
		start = 0
	}
	lowIdx, highIdx := start, start
	for i := start + 1; i < n; i++ {
		if c.bars[i].Bar.Low < c.bars[lowIdx].Bar.Low {
			lowIdx = i
		}
		if c.bars[i].Bar.High > c.bars[highIdx].Bar.High {
			highIdx = i
		}
	}
	low := c.bars[lowIdx].Bar.Low
	high := c.bars[highIdx].Bar.High
	diff := high - low
	if diff <= 0 {
		return nil
	}
	cur := c.bars[n-1].Bar.Close
	dir := "up_swing"
	if lowIdx > highIdx {
		dir = "down_swing"
	}
	ratios := []struct {
		label string
		r     float64
	}{
		{"0.382", 0.382},
		{"0.500", 0.500},
		{"0.618", 0.618},
	}
	levels := make([]FibLevel, 0, len(ratios))
	for _, rt := range ratios {
		var p float64
		if dir == "up_swing" {
			p = high - diff*rt.r
		} else {
			p = low + diff*rt.r
		}
		levels = append(levels, FibLevel{
			Ratio:       rt.label,
			Price:       round2(p),
			DistancePct: round2((p - cur) / cur * 100),
		})
	}
	return &SwingFibonacci{
		CycleID:    c.spec.ID,
		CycleLabel: c.spec.Label,
		Direction:  dir,
		SwingLow:   round2(low),
		SwingHigh:  round2(high),
		LowTime:    formatBarTime(c.spec.ID, c.bars[lowIdx].Bar.Time),
		HighTime:   formatBarTime(c.spec.ID, c.bars[highIdx].Bar.Time),
		Levels:     levels,
	}
}

func buildTransmissionItems(g1, g2 []*computedCycle) []TransmissionItem {
	var items []TransmissionItem
	inspect := func(groupLabel string, list []*computedCycle) {
		for i, c := range list {
			if !c.snapshot.Available {
				continue
			}
			// Skip-level long candle break
			if c.snapshot.MA20.LongCandleBreakDown && i+1 < len(list) && list[i+1].snapshot.Available {
				items = append(items, TransmissionItem{
					Group:    groupLabel,
					Kind:     "skip_down",
					Title:    fmt.Sprintf("%s 长阴穿破误差带 → 跳级考验 %s MA55", c.spec.Label, list[i+1].spec.Label),
					Detail:   fmt.Sprintf("%s 单根击穿 MA20–MA55 误差带，弱势跳过小级缓冲，直接关注 %s MA55(%.2f)", c.spec.Label, list[i+1].spec.Label, list[i+1].snapshot.MA55.Value),
					Severity: "danger",
				})
			} else if c.snapshot.MA20.EffectiveBreakDown && i+1 < len(list) && list[i+1].snapshot.Available && !list[i+1].snapshot.MA20.EffectiveBreakDown {
				items = append(items, TransmissionItem{
					Group:    groupLabel,
					Kind:     "cascade_down",
					Title:    fmt.Sprintf("%s 中轨失守 → 向 %s 中轨传导", c.spec.Label, list[i+1].spec.Label),
					Detail:   fmt.Sprintf("%s 已有效跌破中轨，下一级维护线在 %s MA20(%.2f)", c.spec.Label, list[i+1].spec.Label, list[i+1].snapshot.MA20.Value),
					Severity: "warning",
				})
			}
			if c.snapshot.MA20.LongCandleBreakUp && i+1 < len(list) && list[i+1].snapshot.Available {
				items = append(items, TransmissionItem{
					Group:    groupLabel,
					Kind:     "skip_up",
					Title:    fmt.Sprintf("%s 长阳收复误差带 → 加速传导至 %s", c.spec.Label, list[i+1].spec.Label),
					Detail:   fmt.Sprintf("%s 强力站上 MA20 与 MA55，动能向 %s(%.2f) 传导", c.spec.Label, list[i+1].spec.Label, list[i+1].snapshot.MA20.Value),
					Severity: "positive",
				})
			}
			// Active N+2 extreme protection
			if c.snapshot.Confirmed.State == 3 && i-2 >= 0 && list[i-2].snapshot.Available {
				items = append(items, TransmissionItem{
					Group:    groupLabel,
					Kind:     "protection",
					Title:    fmt.Sprintf("%s 极强(+3)保护 → 锁定 %s MA55 首触支撑", c.spec.Label, list[i-2].spec.Label),
					Detail:   fmt.Sprintf("%s 处于极强状态，按 N+2 规则保护 %s 级别多头结构，MA55 参考位 %.2f", c.spec.Label, list[i-2].spec.Label, list[i-2].snapshot.MA55.Value),
					Severity: "positive",
				})
			} else if c.snapshot.Confirmed.State == -3 && i-2 >= 0 && list[i-2].snapshot.Available {
				items = append(items, TransmissionItem{
					Group:    groupLabel,
					Kind:     "protection",
					Title:    fmt.Sprintf("%s 极弱(-3)压制 → 锁定 %s MA55 首压阻力", c.spec.Label, list[i-2].spec.Label),
					Detail:   fmt.Sprintf("%s 处于极弱状态，反抽 %s MA55(%.2f) 一带易受压制，不宜盲目抄底", c.spec.Label, list[i-2].spec.Label, list[i-2].snapshot.MA55.Value),
					Severity: "danger",
				})
			}
		}
	}
	inspect("第一组", g1)
	inspect("第二组", g2)
	if len(items) > 8 {
		items = items[:8]
	}
	return items
}

func finalizeBreadthOverlay(b BreadthOverlay, indexChangePct float64, indexName string) BreadthOverlay {
	b.DataGapNote = "已接入本地全市场涨跌宽度、市场温度、连板高度与情绪周期；两融杠杆细项、场外资金与北向实时净买未纳入本地源，推演不臆造该部分。"
	if !b.Available {
		b.FilterConclusion = "全市场宽度/情绪快照暂不可用，当前仅依据指数多周期技术结构评估。"
		return b
	}
	var alerts []string
	if indexChangePct >= 0.3 && b.UpPercent > 0 && b.UpPercent < 42 {
		alerts = append(alerts, fmt.Sprintf("%s 上涨 %.2f%% 但全市场仅 %.1f%% 个股红盘（中位数 %.2f%%），属于权重拉升/指数强于宽度，谨防赚指数不赚钱", indexName, indexChangePct, b.UpPercent, b.MedianChangePct))
	} else if indexChangePct <= -0.3 && b.UpPercent >= 58 {
		alerts = append(alerts, fmt.Sprintf("%s 回调 %.2f%% 但全市场 %.1f%% 个股红盘，属于权重压盘而题材宽度偏强", indexName, indexChangePct, b.UpPercent))
	}
	if b.LimitDownCount >= 10 && b.LimitDownCount > b.LimitUpCount {
		alerts = append(alerts, fmt.Sprintf("跌停 %d 家多于涨停 %d 家，短线亏钱效应显著，降低接力仓位", b.LimitDownCount, b.LimitUpCount))
	}
	if len(alerts) > 0 {
		b.DivergenceAlert = strings.Join(alerts, "；")
	}

	switch {
	case b.UpPercent >= 60 && (b.EmotionPhase == "发酵/主升" || b.EmotionPhase == "启动/修复" || b.EmotionScore >= 60):
		b.FilterConclusion = "宽度与情绪共振偏多：多周期多头结构可正常执行，关注主线容错。"
	case b.UpPercent > 0 && b.UpPercent < 35 || b.EmotionPhase == "冰点" || b.EmotionPhase == "退潮":
		b.FilterConclusion = "宽度/情绪处于退潮或偏弱区：即便指数形态有支撑，也宜控制仓位、等待放量修复确认。"
	default:
		b.FilterConclusion = "宽度与情绪中性分化：严格执行结构位与失效锚点，不追无量脉冲。"
	}
	return b
}

func buildDisciplinePlan(g1, g2 []*computedCycle, confluences []ConfluenceZone, breadth BreadthOverlay, price float64) DisciplinePlan {
	scoreGroup := func(list []*computedCycle) (score int, activeExtreme string, opCycle *computedCycle) {
		for _, c := range list {
			if !c.snapshot.Available {
				continue
			}
			// Mid-range cycles (15m/60m/day or 30m/120m/2d) weigh more heavily for A-share execution.
			weight := 1
			if c.spec.Order >= 1 && c.spec.Order <= 4 {
				weight = 2
			}
			if c.snapshot.Confirmed.State == 3 || c.snapshot.Confirmed.State == -3 {
				score += 3 * weight
				if activeExtreme == "" && c.spec.Order >= 2 {
					activeExtreme = fmt.Sprintf("%s(%s)", c.spec.Label, c.snapshot.Confirmed.Label)
				}
			} else if c.snapshot.Confirmed.State == 2 || c.snapshot.Confirmed.State == -2 {
				score += 2 * weight
			}
			if c.snapshot.TrendSegment == "main_up" || c.snapshot.TrendSegment == "main_down" {
				score += 2 * weight
			}
			if c.snapshot.FirstTouch.Status == "armed" || c.snapshot.FirstTouch.Status == "triggered" {
				score += 2
			}
			if c.spec.ID == "15m" || c.spec.ID == "30m" {
				opCycle = c
			}
		}
		return
	}

	s1, ext1, op1 := scoreGroup(g1)
	s2, ext2, op2 := scoreGroup(g2)

	domGroup := "group1"
	domLabel := "第一组（3F → 15F → 60F → 日 → 周 → 月 → 季）"
	domCycles := g1
	op := op1
	domReason := "第一组 15F/60F/日线结构更清晰，均线贴合度与保护链完整"
	if s2 > s1+2 {
		domGroup = "group2"
		domLabel = "第二组（1F → 5F → 30F → 120F → 双日 → 双周 → 双月）"
		domCycles = g2
		op = op2
		domReason = "第二组 30F/120F/双日趋势连贯性更优，优先沿第二组执行 N / N-1 / N+2 规则"
		if ext2 != "" {
			domReason += "，且存在 " + ext2 + " 极态锚"
		}
	} else if ext1 != "" {
		domReason += "，且存在 " + ext1 + " 极态锚"
	}
	if op == nil || !op.snapshot.Available {
		op = domCycles[3] // day or 120m fallback
	}

	// Evaluate macro anchor (day / 60m for group1, 2d / 120m for group2).
	macroIdx := 3 // day (group1) or 120m (group2)
	higherIdx := 4 // week (group1) or 2d (group2)
	macro := domCycles[macroIdx]
	higher := domCycles[higherIdx]
	mid := domCycles[2] // 60m or 30m

	plan := DisciplinePlan{
		DominantGroup:      domGroup,
		DominantGroupLabel: domLabel,
		DominantReason:     domReason,
		RecommendedOpCycle: op.spec.ID,
		RecommendedOpLabel: op.spec.Label,
	}

	// Determine bias & hard directional guardrail.
	macroState := macro.snapshot.Confirmed.State
	midState := mid.snapshot.Confirmed.State
	higherState := higher.snapshot.Confirmed.State

	switch {
	case macroState == 3 || higherState == 3:
		plan.Bias = "bullish_protected"
		plan.BiasLabel = "多头极强保护"
		plan.HardGuardrail = fmt.Sprintf("铁律禁空：%s/%s 存在极强(+3)保护，严禁逆势做空，回踩优先沿 %s MA55 与中轨观察低吸承接。", higher.spec.Label, macro.spec.Label, op.spec.Label)
		plan.PositionPosture = "顺势偏积极（仍须以宽度与失效位控仓）"
	case macroState == -3 || higherState == -3:
		plan.Bias = "bearish_protected"
		plan.BiasLabel = "空头极弱压制"
		plan.HardGuardrail = fmt.Sprintf("铁律禁多：%s/%s 存在极弱(-3)压制，严禁左侧抄底；反抽至 %s MA55 一带优先防首压回落。", higher.spec.Label, macro.spec.Label, op.spec.Label)
		plan.PositionPosture = "防守轻仓 / 观望等待极弱解除"
	case macroState == 2 && midState >= 1:
		plan.Bias = "bullish_cautious"
		plan.BiasLabel = "多头强态运行"
		plan.HardGuardrail = fmt.Sprintf("%s 强态(+2)与 %s 同向，沿中轨顺势跟随；若小周期连收4根跌破中轨则降级防范回调。", macro.spec.Label, mid.spec.Label)
		plan.PositionPosture = "中等偏积极，回踩中轨不破维持"
	case macroState == -2 && midState <= -1:
		plan.Bias = "bearish_cautious"
		plan.BiasLabel = "空头弱态压制"
		plan.HardGuardrail = fmt.Sprintf("%s 弱态(-2)与 %s 共振走弱，反弹未有效站稳中轨前均按反抽处理。", macro.spec.Label, mid.spec.Label)
		plan.PositionPosture = "低仓防守，等 N-1 中轨连站4根再评估"
	default:
		plan.Bias = "neutral_range"
		plan.BiasLabel = "多空过渡震荡"
		plan.HardGuardrail = fmt.Sprintf("%s(%s) 与 %s(%s) 尚未形成单边极态共振，禁止盘中追涨杀跌，等待有效突破或跌破确认。", macro.spec.Label, macro.snapshot.Confirmed.Label, mid.spec.Label, mid.snapshot.Confirmed.Label)
		plan.PositionPosture = "中性控仓，围绕联合支撑/压力带做条件应对"
	}

	// Build concrete conditional "如果…则…" rules.
	var nearestSup, nearestRes *ConfluenceZone
	for i := range confluences {
		if confluences[i].Kind == "support" && nearestSup == nil {
			nearestSup = &confluences[i]
		}
		if confluences[i].Kind == "resistance" && nearestRes == nil {
			nearestRes = &confluences[i]
		}
	}

	if op.snapshot.MA20.Available {
		plan.IfThenRules = append(plan.IfThenRules, fmt.Sprintf("【维持条件】如果 %s 收盘维持在 MA20(%.2f) 上方且未出现连收4根跌破，则维持当前节奏；若长阴穿破 MA20–MA55(%.2f) 误差带，则跳过小级缓冲直接按防守处理。", op.spec.Label, op.snapshot.MA20.Value, op.snapshot.MA55.Value))
	}
	if nearestSup != nil {
		plan.IfThenRules = append(plan.IfThenRules, fmt.Sprintf("【支撑应对】如果回踩联合支撑带 %.2f–%.2f（距现价 %.2f%%，%d 重均线共振）出现止跌收回且小周期不破，则视作结构承接观察区；若连收4根跌破下沿则承接失效。", nearestSup.Low, nearestSup.High, nearestSup.DistancePct, nearestSup.Strength))
	}
	if nearestRes != nil {
		plan.IfThenRules = append(plan.IfThenRules, fmt.Sprintf("【压力应对】如果上攻联合压力带 %.2f–%.2f（距现价 +%.2f%%，%d 重均线共振）放量站稳，则向更高周期打开空间；若滞涨回落且伴随保护解除的顶背离，则逢高兑现减仓。", nearestRes.Low, nearestRes.High, nearestRes.DistancePct, nearestRes.Strength))
	}
	if price > 0 && macro.snapshot.MA55.Available {
		plan.IfThenRules = append(plan.IfThenRules, fmt.Sprintf("【中枢界线】%s MA55 位于 %.2f（距现价 %+.2f%%），系波段强弱分界线；站稳上方偏多看待，有效跌破且 DEA 下零轴则确认结构转弱。", macro.spec.Label, macro.snapshot.MA55.Value, macro.snapshot.MA55.DistancePct))
	}

	// Watch triggers & risk warnings.
	for _, c := range domCycles {
		if !c.snapshot.Available {
			continue
		}
		if c.snapshot.LiveShiftHint != "" {
			plan.WatchTriggers = append(plan.WatchTriggers, fmt.Sprintf("%s %s", c.spec.Label, c.snapshot.LiveShiftHint))
		}
		if c.snapshot.FirstTouch.Status == "armed" || c.snapshot.FirstTouch.Status == "triggered" {
			plan.WatchTriggers = append(plan.WatchTriggers, fmt.Sprintf("%s：%s（%.2f）", c.spec.Label, c.snapshot.FirstTouch.Label, c.snapshot.FirstTouch.Level))
		}
		if c.snapshot.RejectCross != "none" {
			plan.WatchTriggers = append(plan.WatchTriggers, fmt.Sprintf("%s：%s", c.spec.Label, c.snapshot.RejectCrossNote))
		}
		if c.snapshot.Divergence.Kind != "none" {
			plan.RiskWarnings = append(plan.RiskWarnings, fmt.Sprintf("%s 出现%s（%s）：%s", c.spec.Label, c.snapshot.Divergence.Label, c.snapshot.Divergence.ProtectionLabel, c.snapshot.Divergence.ProtectionReason))
		}
	}
	if breadth.DivergenceAlert != "" {
		plan.RiskWarnings = append(plan.RiskWarnings, "宽度背离提醒："+breadth.DivergenceAlert)
	}
	if len(plan.WatchTriggers) == 0 {
		plan.WatchTriggers = append(plan.WatchTriggers, fmt.Sprintf("盯紧 %s MA20(%.2f) 与 %s MA20(%.2f) 的收盘确认状态", op.spec.Label, op.snapshot.MA20.Value, mid.spec.Label, mid.snapshot.MA20.Value))
	}
	if len(plan.RiskWarnings) == 0 {
		plan.RiskWarnings = append(plan.RiskWarnings, "盘中态未收盘前存在闪烁可能，所有突破/跌破一律以收盘K线确认为准。")
	}

	return plan
}

func collectCycleMarkers(cycleID string, bars []ResampledBar, ma20, ma55, dif, dea []float64, ftMarkers, divMarkers []ChartMarker) []ChartMarker {
	n := len(bars)
	start := n - 120
	if start < 1 {
		start = 1
	}
	var markers []ChartMarker
	consecBelow20, consecAbove20 := 0, 0
	consecBelow55, consecAbove55 := 0, 0

	for i := 0; i < n; i++ {
		b := bars[i].Bar
		if !math.IsNaN(ma20[i]) {
			if b.Close < ma20[i] {
				consecBelow20++
				consecAbove20 = 0
				if consecBelow20 == 4 && i >= start {
					markers = append(markers, ChartMarker{BarIndex: i, Time: formatBarTime(cycleID, b.Time), Price: round2(b.High), Kind: "break4_down", Label: "四下", Tone: "down"})
				}
			} else if b.Close > ma20[i] {
				consecAbove20++
				consecBelow20 = 0
				if consecAbove20 == 4 && i >= start {
					markers = append(markers, ChartMarker{BarIndex: i, Time: formatBarTime(cycleID, b.Time), Price: round2(b.Low), Kind: "break4_up", Label: "四上", Tone: "up"})
				}
			}
		}
		if !math.IsNaN(ma55[i]) {
			if b.Close < ma55[i] {
				consecBelow55++
				consecAbove55 = 0
				if consecBelow55 == 4 && dif[i] < 0 && dea[i] < 0 && i >= start {
					markers = append(markers, ChartMarker{BarIndex: i, Time: formatBarTime(cycleID, b.Time), Price: round2(b.High), Kind: "ma55_down", Label: "55破", Tone: "down"})
				}
			} else if b.Close > ma55[i] {
				consecAbove55++
				consecBelow55 = 0
				if consecAbove55 == 4 && dif[i] > 0 && dea[i] > 0 && i >= start {
					markers = append(markers, ChartMarker{BarIndex: i, Time: formatBarTime(cycleID, b.Time), Price: round2(b.Low), Kind: "ma55_up", Label: "55站", Tone: "up"})
				}
			}
		}
	}

	for _, m := range ftMarkers {
		if m.BarIndex >= start {
			markers = append(markers, m)
		}
	}
	for _, m := range divMarkers {
		if m.BarIndex >= start {
			markers = append(markers, m)
		}
	}
	sort.Slice(markers, func(i, j int) bool { return markers[i].BarIndex < markers[j].BarIndex })
	return markers
}

func buildChartSeries(c *computedCycle, maxBars int) ChartSeries {
	n := len(c.bars)
	if maxBars <= 0 || maxBars > n {
		maxBars = n
	}
	start := n - maxBars
	outBars := make([]ChartBar, 0, maxBars)
	for i := start; i < n; i++ {
		b := c.bars[i].Bar
		cb := ChartBar{
			Time:      formatBarTime(c.spec.ID, b.Time),
			Open:      round2(b.Open),
			High:      round2(b.High),
			Low:       round2(b.Low),
			Close:     round2(b.Close),
			Volume:    b.Volume,
			Amount:    b.Amount,
			DIF:       round3(c.dif[i]),
			DEA:       round3(c.dea[i]),
			Hist:      round3(c.hist[i]),
			MACDState: c.states[i],
			Forming:   i == n-1 && c.forming,
		}
		if !math.IsNaN(c.ma20[i]) {
			v := round2(c.ma20[i])
			cb.MA20 = &v
		}
		if !math.IsNaN(c.ma55[i]) {
			v := round2(c.ma55[i])
			cb.MA55 = &v
		}
		if !math.IsNaN(c.ma233[i]) {
			v := round2(c.ma233[i])
			cb.MA233 = &v
		}
		if !math.IsNaN(c.bollUp[i]) {
			u := round2(c.bollUp[i])
			l := round2(c.bollLow[i])
			cb.BollUpper = &u
			cb.BollLower = &l
		}
		outBars = append(outBars, cb)
	}

	var shiftedMarkers []ChartMarker
	for _, m := range c.markers {
		if m.BarIndex >= start && m.BarIndex < n {
			m.BarIndex -= start
			shiftedMarkers = append(shiftedMarkers, m)
		}
	}

	return ChartSeries{
		CycleID:         c.spec.ID,
		CycleLabel:      c.spec.Label,
		Group:           c.spec.Group,
		IntradayForming: c.forming,
		Bars:            outBars,
		Markers:         shiftedMarkers,
	}
}

func isBarIntradayForming(cycleID string, last ResampledBar, nowCN time.Time) bool {
	if last.Partial {
		return true
	}
	barT := last.Bar.Time.In(foundation.AStockLocation)
	wd := nowCN.Weekday()
	inTradingDay := wd >= time.Monday && wd <= time.Friday
	mins := nowCN.Hour()*60 + nowCN.Minute()
	inSession := inTradingDay && ((mins >= 9*60+30 && mins < 11*60+30) || (mins >= 13*60 && mins < 15*60))
	middayBreak := inTradingDay && mins >= 11*60+30 && mins < 13*60
	sameDay := barT.Format("2006-01-02") == nowCN.Format("2006-01-02")

	switch cycleID {
	case "1m", "3m", "5m", "15m", "30m", "60m", "120m":
		if !sameDay || !inSession {
			return false
		}
		return barT.After(nowCN) || (barT.Hour() == nowCN.Hour() && barT.Minute() == nowCN.Minute())
	case "day", "2d":
		return sameDay && (inSession || middayBreak)
	case "week", "2w":
		y1, w1 := barT.ISOWeek()
		y2, w2 := nowCN.ISOWeek()
		return y1 == y2 && w1 == w2 && (wd < time.Friday || (wd == time.Friday && mins < 15*60))
	case "month":
		return barT.Year() == nowCN.Year() && barT.Month() == nowCN.Month() && nowCN.Day() < daysInMonth(nowCN.Year(), nowCN.Month())
	case "2m":
		return barT.Year() == nowCN.Year() && (int(barT.Month())-1)/2 == (int(nowCN.Month())-1)/2 && (int(nowCN.Month())%2 == 1 || nowCN.Day() < daysInMonth(nowCN.Year(), nowCN.Month()))
	case "quarter":
		return barT.Year() == nowCN.Year() && (int(barT.Month())-1)/3 == (int(nowCN.Month())-1)/3 && (int(nowCN.Month())%3 != 0 || nowCN.Day() < daysInMonth(nowCN.Year(), nowCN.Month()))
	default:
		return false
	}
}

func daysInMonth(year int, month time.Month) int {
	return time.Date(year, month+1, 0, 0, 0, 0, 0, foundation.AStockLocation).Day()
}

func sessionPhaseCN(nowCN time.Time) string {
	wd := nowCN.Weekday()
	if wd == time.Saturday || wd == time.Sunday {
		return "休市"
	}
	mins := nowCN.Hour()*60 + nowCN.Minute()
	switch {
	case mins < 9*60+30:
		return "盘前"
	case mins < 15*60:
		return "盘中"
	default:
		return "盘后"
	}
}

func findComputed(list []*computedCycle, id string) *computedCycle {
	for _, c := range list {
		if c.spec.ID == id {
			return c
		}
	}
	return nil
}

func formatBarTime(cycleID string, t time.Time) string {
	tc := t.In(foundation.AStockLocation)
	switch cycleID {
	case "1m", "3m", "5m", "15m", "30m", "60m", "120m":
		return tc.Format("2006-01-02 15:04")
	default:
		return tc.Format("2006-01-02")
	}
}

func round2(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return math.Round(v*100) / 100
}

func round3(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return math.Round(v*1000) / 1000
}
