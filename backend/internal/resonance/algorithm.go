package resonance

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"easy-stock/backend/internal/foundation"
)

// CompareOptions tunes optional context for 1v1 intraday followership evaluation.
type CompareOptions struct {
	// MarketSeries is an optional broad index (e.g. 000300.SH) used to compute
	// excess/partial correlation when Benchmark is a stock or ETF.
	MarketSeries *foundation.IntradaySeries
	// TargetSnapshotVR / BenchmarkSnapshotVR optionally supply live snapshot
	// cumulative volume ratios as fallback when multi-day history is absent.
	TargetSnapshotVR    float64
	BenchmarkSnapshotVR float64
	TargetIndustry      string
	BenchmarkIndustry   string
}

type alignedTrack struct {
	symbol         string
	name           string
	instrumentType string
	tradeDate      string
	preClose       float64
	historyDays    int
	lastSlot       int

	present  [MaxSlots]bool
	open     [MaxSlots]float64
	high     [MaxSlots]float64
	low      [MaxSlots]float64
	close    [MaxSlots]float64
	vwap     [MaxSlots]float64
	amount   [MaxSlots]float64
	cumAmt   [MaxSlots]float64
	vrCum    [MaxSlots]float64
	vr5m     [MaxSlots]float64
	sealed   [MaxSlots]bool
	sealedAt string
}

// Compare evaluates intraday 4-dimension followership between target stock A and
// benchmark B (stock, index, or ETF).
func Compare(targetSeries, benchSeries foundation.IntradaySeries, opts CompareOptions) (CompareResult, error) {
	tTrack, err := buildAlignedTrack(targetSeries, opts.TargetSnapshotVR)
	if err != nil {
		return CompareResult{}, fmt.Errorf("target series invalid: %w", err)
	}
	bTrack, err := buildAlignedTrack(benchSeries, opts.BenchmarkSnapshotVR)
	if err != nil {
		return CompareResult{}, fmt.Errorf("benchmark series invalid: %w", err)
	}

	lastSlot := min(tTrack.lastSlot, bTrack.lastSlot)
	if lastSlot < 0 {
		return CompareResult{}, fmt.Errorf("no overlapping intraday minutes")
	}

	// Build active (non-sealed, mutually present) mask.
	var active [MaxSlots]bool
	activeSlots := make([]int, 0, lastSlot+1)
	for s := 0; s <= lastSlot; s++ {
		if !tTrack.present[s] || !bTrack.present[s] {
			continue
		}
		if tTrack.sealed[s] || bTrack.sealed[s] {
			continue
		}
		active[s] = true
		activeSlots = append(activeSlots, s)
	}
	effectiveMin := len(activeSlots)

	// Opening auction gap alignment (slot 0 vs preClose).
	opening := evaluateOpening(tTrack, bTrack)

	// Precompute 3m and 5m rolling log returns (never crossing lunch break).
	tRet3, tValid3 := rollingLogReturns(tTrack.close, tTrack.present, active, lastSlot, 3)
	bRet3, bValid3 := rollingLogReturns(bTrack.close, bTrack.present, active, lastSlot, 3)
	tRet5, tValid5 := rollingLogReturns(tTrack.close, tTrack.present, active, lastSlot, 5)
	bRet5, bValid5 := rollingLogReturns(bTrack.close, bTrack.present, active, lastSlot, 5)

	// Dimension 1: Price rhythm synchronization (session + recent 30m).
	priceSyncSession, signedCorrSession := computePriceSync(tTrack, bTrack, tRet3, tValid3, bRet3, bValid3, tRet5, tValid5, bRet5, bValid5, active, 0, lastSlot)
	recentStart := findRecentWindowStart(activeSlots, recentWinM)
	priceSyncRecent, signedCorrRecent := computePriceSync(tTrack, bTrack, tRet3, tValid3, bRet3, bValid3, tRet5, tValid5, bRet5, bValid5, active, recentStart, lastSlot)

	// Dimension 3: Minute-level lead-lag cross-correlation (computed before Dim 4 so VR can align at optimal follower lag).
	leadLag := computeLeadLag(tRet3, tValid3, bRet3, bValid3, lastSlot)

	// Dimension 2: Benchmark impulse events + elasticity & upside/downside asymmetry.
	impulses, impulseBySlot := computeImpulses(tTrack, bTrack, lastSlot)
	asymmetry, elasticityScore := computeElasticityAsymmetry(tRet5, tValid5, bRet5, bValid5, lastSlot, impulses, bTrack.instrumentType)

	// Dimension 4: Directed intraday volume-ratio synchronization (full session + recent 30m).
	alignLag := 0
	if leadLag.LagMinutes > 0 && leadLag.LagMinutes <= 3 {
		alignLag = leadLag.LagMinutes
	}
	volDetail, volScoreSession := computeVolumeRatioSync(tTrack, bTrack, tRet5, tValid5, bRet5, bValid5, active, 0, lastSlot, alignLag)
	_, volScoreRecent := computeVolumeRatioSync(tTrack, bTrack, tRet5, tValid5, bRet5, bValid5, active, recentStart, lastSlot, alignLag)

	// Cold-start handling for first < 10 minutes after market open.
	confidence, confidenceNote := "high", ""
	if effectiveMin < 10 {
		confidence = "low"
		confidenceNote = fmt.Sprintf("有效盘中样本仅 %d 分钟，处于早盘观察期，统计权重已平滑", effectiveMin)
		// Blend with cumulative direction & cumulative volume ratio alignment.
		earlyDir := earlyDirectionScore(tTrack, bTrack, lastSlot, opening)
		earlyVR := earlyVolumeScore(tTrack, bTrack, lastSlot)
		alpha := float64(effectiveMin) / 10.0
		priceSyncSession = alpha*priceSyncSession + (1-alpha)*earlyDir
		volScoreSession = alpha*volScoreSession + (1-alpha)*earlyVR
		if effectiveMin < 5 {
			signedCorrSession = (earlyDir/100.0)*2 - 1
		}
		priceSyncRecent = priceSyncSession
		signedCorrRecent = signedCorrSession
		volScoreRecent = volScoreSession
	} else if effectiveMin < 25 {
		confidence = "medium"
		confidenceNote = fmt.Sprintf("当前已积累 %d 分钟有效盘中样本，30 分钟后统计稳定性进一步提高", effectiveMin)
	}

	// Composite session & recent-30m scores with soft price-direction gate.
	sessionScore := compositeFollowScore(priceSyncSession, elasticityScore, leadLagScoreValue(leadLag), volScoreSession, signedCorrSession)
	recentLeadLagScore := leadLagScoreValue(leadLag)
	recentScore := compositeFollowScore(priceSyncRecent, elasticityScore, recentLeadLagScore, volScoreRecent, signedCorrRecent)
	if effectiveMin <= recentWinM+3 {
		recentScore = sessionScore
	}
	regimeDelta := recentScore - sessionScore
	regimeChange := describeRegimeChange(regimeDelta, effectiveMin)

	// Optional broad-market orthogonal check when comparing stock vs stock/ETF.
	var marketControl *MarketControl
	if opts.MarketSeries != nil && bTrack.instrumentType != "index" {
		if mTrack, mErr := buildAlignedTrack(*opts.MarketSeries, 0); mErr == nil {
			marketControl = evaluateMarketControl(tRet5, tValid5, bRet5, bValid5, mTrack, active, lastSlot)
		}
	}

	limitStatus := buildLimitStatus(tTrack, bTrack, effectiveMin)

	dims := DimensionScores{
		PriceSync:           clampInt(int(math.Round(priceSyncSession)), 0, 100),
		ElasticityAsymmetry: clampInt(int(math.Round(elasticityScore)), 0, 100),
		LeadLagScore:        clampInt(int(math.Round(leadLagScoreValue(leadLag))), 0, 100),
		VolumeRatioSync:     clampInt(int(math.Round(volScoreSession)), 0, 100),
	}

	// Override lead-lag role to seesaw if clearly negatively correlated.
	if signedCorrSession <= -0.25 && effectiveMin >= 10 {
		leadLag.Role = "反向跷跷板"
		leadLag.RoleKey = "seesaw"
	}

	tags := buildResonanceTags(sessionScore, recentScore, signedCorrSession, leadLag, asymmetry, volDetail, marketControl, limitStatus)
	summary := buildResonanceSummary(tTrack.name, bTrack.name, sessionScore, recentScore, leadLag, asymmetry, volDetail, impulses, marketControl)

	chart := buildChartPoints(tTrack, bTrack, lastSlot, impulseBySlot)

	tradeDate := tTrack.tradeDate
	if tradeDate == "" {
		tradeDate = bTrack.tradeDate
	}
	meta := targetSeries.Meta
	if meta.Source == "" {
		meta = benchSeries.Meta
	}
	meta.TradeDate = tradeDate

	return CompareResult{
		Target: SecuritySummary{
			Symbol:         tTrack.symbol,
			Name:           tTrack.name,
			InstrumentType: tTrack.instrumentType,
			PreClose:       round4(tTrack.preClose),
			LatestPrice:    round4(tTrack.close[lastSlot]),
			ChangePercent:  round2(pctChange(tTrack.close[lastSlot], tTrack.preClose)),
			Amount:         tTrack.cumAmt[lastSlot],
			CumVolumeRatio: round2(tTrack.vrCum[lastSlot]),
			Industry:       opts.TargetIndustry,
		},
		Benchmark: SecuritySummary{
			Symbol:         bTrack.symbol,
			Name:           bTrack.name,
			InstrumentType: bTrack.instrumentType,
			PreClose:       round4(bTrack.preClose),
			LatestPrice:    round4(bTrack.close[lastSlot]),
			ChangePercent:  round2(pctChange(bTrack.close[lastSlot], bTrack.preClose)),
			Amount:         bTrack.cumAmt[lastSlot],
			CumVolumeRatio: round2(bTrack.vrCum[lastSlot]),
			Industry:       opts.BenchmarkIndustry,
		},
		TradeDate:        tradeDate,
		AsOf:             slotClock(lastSlot),
		EffectiveMinutes: effectiveMin,
		Confidence:       confidence,
		ConfidenceNote:   confidenceNote,
		SessionScore:     sessionScore,
		Recent30mScore:   recentScore,
		RegimeDelta:      regimeDelta,
		RegimeChange:     regimeChange,
		SignedCorr:       round3(signedCorrSession),
		Dimensions:       dims,
		Opening:          opening,
		LeadLag:          leadLag,
		Asymmetry:        asymmetry,
		Volume:           volDetail,
		Impulses:         impulses,
		LimitStatus:      limitStatus,
		MarketControl:    marketControl,
		Tags:             tags,
		Summary:          summary,
		Chart:            chart,
		Meta:             meta,
	}, nil
}

func buildAlignedTrack(series foundation.IntradaySeries, fallbackVR float64) (alignedTrack, error) {
	if len(series.Days) == 0 {
		return alignedTrack{}, fmt.Errorf("empty intraday days for %s", series.Symbol)
	}
	today := series.Days[len(series.Days)-1]
	if len(today.Points) == 0 {
		return alignedTrack{}, fmt.Errorf("empty today points for %s", series.Symbol)
	}
	instType := series.InstrumentType
	if instType == "" {
		instType = foundation.ClassifyMainlandInstrument(series.Symbol)
	}
	preClose := today.PreClose
	if preClose <= 0 {
		preClose = series.PreClose
	}
	if preClose <= 0 {
		preClose = today.Points[0].Open
	}
	if preClose <= 0 {
		preClose = today.Points[0].Close
	}
	if preClose <= 0 {
		return alignedTrack{}, fmt.Errorf("invalid preClose for %s", series.Symbol)
	}

	track := alignedTrack{
		symbol:         series.Symbol,
		name:           series.Name,
		instrumentType: instType,
		tradeDate:      today.TradeDate,
		preClose:       preClose,
		historyDays:    max(0, len(series.Days)-1),
		lastSlot:       -1,
	}
	if track.name == "" {
		track.name = track.symbol
	}

	// Populate today's slots.
	for _, pt := range today.Points {
		slot := clockToSlot(pt.Time)
		if slot < 0 || slot >= MaxSlots || pt.Close <= 0 {
			continue
		}
		track.present[slot] = true
		track.open[slot] = pt.Open
		if track.open[slot] <= 0 {
			track.open[slot] = pt.Close
		}
		track.high[slot] = pt.High
		if track.high[slot] <= 0 {
			track.high[slot] = pt.Close
		}
		track.low[slot] = pt.Low
		if track.low[slot] <= 0 {
			track.low[slot] = pt.Close
		}
		track.close[slot] = pt.Close
		track.vwap[slot] = pt.Average
		if track.vwap[slot] <= 0 {
			track.vwap[slot] = pt.Close
		}
		amt := pt.Amount
		if amt <= 0 && pt.Volume > 0 {
			amt = pt.Volume * pt.Close
		}
		track.amount[slot] = math.Max(0, amt)
		if slot > track.lastSlot {
			track.lastSlot = slot
		}
	}
	if track.lastSlot < 0 {
		return alignedTrack{}, fmt.Errorf("no valid regular-session bars for %s", series.Symbol)
	}

	// Fill sparse internal 1m gaps within each half-session (never across lunch).
	fillSegmentGaps(&track, 0, min(amEndSlot, track.lastSlot))
	if track.lastSlot >= pmStart {
		fillSegmentGaps(&track, pmStart, track.lastSlot)
	}

	// Cumulative amount and fallback VWAP if upstream omitted average.
	runningAmt := 0.0
	runningAmtPrice := 0.0
	for s := 0; s <= track.lastSlot; s++ {
		if !track.present[s] {
			continue
		}
		runningAmt += track.amount[s]
		runningAmtPrice += track.amount[s] * track.close[s]
		track.cumAmt[s] = runningAmt
		if track.vwap[s] <= 0 && runningAmt > 0 {
			track.vwap[s] = runningAmtPrice / runningAmt
		}
	}

	// Compute historical same-minute 5m and cumulative baselines from prior days.
	var prevAmt5Sum [MaxSlots]float64
	var prevAmt5Cnt [MaxSlots]int
	var prevCumSum [MaxSlots]float64
	var prevCumCnt [MaxSlots]int
	for d := 0; d < len(series.Days)-1; d++ {
		day := series.Days[d]
		var dayAmt [MaxSlots]float64
		var dayPresent [MaxSlots]bool
		dayLast := -1
		for _, pt := range day.Points {
			slot := clockToSlot(pt.Time)
			if slot < 0 || slot >= MaxSlots {
				continue
			}
			amt := pt.Amount
			if amt <= 0 && pt.Volume > 0 && pt.Close > 0 {
				amt = pt.Volume * pt.Close
			}
			dayAmt[slot] = math.Max(0, amt)
			dayPresent[slot] = true
			if slot > dayLast {
				dayLast = slot
			}
		}
		if dayLast < 0 {
			continue
		}
		dayCum := 0.0
		for s := 0; s <= dayLast; s++ {
			if !dayPresent[s] {
				continue
			}
			dayCum += dayAmt[s]
			if dayCum > 0 {
				prevCumSum[s] += dayCum
				prevCumCnt[s]++
			}
			winAmt := rollingSlotAmount(dayAmt, dayPresent, s, 5)
			if winAmt > 0 {
				prevAmt5Sum[s] += winAmt
				prevAmt5Cnt[s]++
			}
		}
	}

	// Fallback intraday average 5m amount (U-curve normalized) when history is absent.
	uWeightedSum := 0.0
	uWeightTotal := 0.0
	for s := 0; s <= track.lastSlot; s++ {
		if !track.present[s] {
			continue
		}
		w := intradayUWeight(s)
		uWeightedSum += rollingSlotAmount(track.amount, track.present, s, 5)
		uWeightTotal += w
	}
	baseMean5m := 0.0
	if uWeightTotal > 0 {
		baseMean5m = uWeightedSum / uWeightTotal
	}

	for s := 0; s <= track.lastSlot; s++ {
		if !track.present[s] {
			continue
		}
		today5m := rollingSlotAmount(track.amount, track.present, s, 5)
		if prevAmt5Cnt[s] > 0 && prevAmt5Sum[s] > 0 {
			avgPrev5m := prevAmt5Sum[s] / float64(prevAmt5Cnt[s])
			track.vr5m[s] = clampFloat(today5m/avgPrev5m, 0.05, 20.0)
		} else if baseMean5m > 0 {
			expected := baseMean5m * intradayUWeight(s)
			if expected > 0 {
				track.vr5m[s] = clampFloat(today5m/expected, 0.05, 20.0)
			} else {
				track.vr5m[s] = 1.0
			}
		} else {
			track.vr5m[s] = 1.0
		}

		if prevCumCnt[s] > 0 && prevCumSum[s] > 0 && track.cumAmt[s] > 0 {
			avgPrevCum := prevCumSum[s] / float64(prevCumCnt[s])
			track.vrCum[s] = clampFloat(track.cumAmt[s]/avgPrevCum, 0.05, 20.0)
		} else if fallbackVR > 0 {
			track.vrCum[s] = clampFloat(fallbackVR, 0.05, 20.0)
		} else {
			track.vrCum[s] = 1.0
		}
	}

	// Detect limit-up / limit-down sealed segments (stocks & ETFs only).
	detectLimitSealing(&track)
	return track, nil
}

func fillSegmentGaps(track *alignedTrack, start, end int) {
	lastSeen := -1
	for s := start; s <= end; s++ {
		if track.present[s] {
			lastSeen = s
			continue
		}
		if lastSeen >= 0 {
			track.present[s] = true
			track.open[s] = track.close[lastSeen]
			track.high[s] = track.close[lastSeen]
			track.low[s] = track.close[lastSeen]
			track.close[s] = track.close[lastSeen]
			track.vwap[s] = track.vwap[lastSeen]
			track.amount[s] = 0
		}
	}
}

func rollingSlotAmount(amt [MaxSlots]float64, present [MaxSlots]bool, slot, window int) float64 {
	segStart := 0
	if slot >= pmStart {
		segStart = pmStart
	}
	from := max(segStart, slot-window+1)
	sum := 0.0
	cnt := 0
	for i := from; i <= slot; i++ {
		if present[i] {
			sum += amt[i]
			cnt++
		}
	}
	if cnt == 0 {
		return 0
	}
	// Scale short segment-open windows proportionally to 5-minute equivalent.
	return sum * (float64(window) / float64(cnt))
}

// intradayUWeight approximates the typical A-share intraday volume U-curve
// (open 09:30-10:00 heavy, midday light, close 14:30-15:00 elevated) with mean ~1.0.
func intradayUWeight(slot int) float64 {
	switch {
	case slot <= 5: // 09:30-09:35
		return 2.30
	case slot <= 15: // 09:36-09:45
		return 1.65
	case slot <= 30: // 09:46-10:00
		return 1.30
	case slot <= 60: // 10:01-10:30
		return 1.00
	case slot <= amEndSlot: // 10:31-11:30
		return 0.78
	case slot <= pmStart+15: // 13:00-13:15
		return 0.92
	case slot <= pmStart+60: // 13:16-14:00
		return 0.78
	case slot <= pmStart+90: // 14:01-14:30
		return 0.92
	case slot <= pmEndSlot-5: // 14:31-14:55
		return 1.25
	default: // 14:56-15:00
		return 1.75
	}
}

func detectLimitSealing(track *alignedTrack) {
	if track.instrumentType == "index" || track.preClose <= 0 {
		return
	}
	limitPct := inferLimitPercent(track.symbol, track.name)
	upPrice := foundation.PriceAtLimit(track.preClose, limitPct)
	downPrice := foundation.PriceAtLimit(track.preClose, -limitPct)
	tol := math.Max(0.006, track.preClose*0.0012)

	isAtLimit := func(s int) bool {
		if !track.present[s] {
			return false
		}
		flat := math.Abs(track.high[s]-track.low[s]) <= tol
		atUp := track.close[s] >= upPrice-tol
		atDown := track.close[s] <= downPrice+tol
		return flat && (atUp || atDown)
	}

	// Mark runs of >= 3 consecutive minutes sealed at limit (keep first hit minute active).
	runStart := -1
	for s := 0; s <= track.lastSlot+1; s++ {
		hit := s <= track.lastSlot && isAtLimit(s)
		if hit {
			if runStart < 0 {
				runStart = s
			}
			continue
		}
		if runStart >= 0 {
			runLen := s - runStart
			if runLen >= 3 {
				if track.sealedAt == "" {
					track.sealedAt = slotClock(runStart)
				}
				for k := runStart + 1; k < s; k++ {
					track.sealed[k] = true
				}
			}
			runStart = -1
		}
	}
}

func inferLimitPercent(symbol, name string) int {
	upper := strings.ToUpper(strings.TrimSpace(symbol))
	code, market, _ := strings.Cut(upper, ".")
	if market == "BJ" {
		return 30
	}
	if strings.HasPrefix(code, "300") || strings.HasPrefix(code, "301") || strings.HasPrefix(code, "688") || strings.HasPrefix(code, "689") {
		return 20
	}
	if strings.Contains(strings.ToUpper(name), "ST") {
		return 5
	}
	return 10
}

func firstPresentOpen(track alignedTrack) float64 {
	for s := 0; s <= track.lastSlot && s <= amEndSlot; s++ {
		if track.present[s] && track.open[s] > 0 {
			return track.open[s]
		}
	}
	for s := 0; s <= track.lastSlot; s++ {
		if track.present[s] && track.open[s] > 0 {
			return track.open[s]
		}
	}
	return track.preClose
}

func evaluateOpening(tTrack, bTrack alignedTrack) OpeningAlignment {
	tGap := pctChange(firstPresentOpen(tTrack), tTrack.preClose)
	bGap := pctChange(firstPresentOpen(bTrack), bTrack.preClose)
	aligned := (tGap > 0.15 && bGap > 0.15) || (tGap < -0.15 && bGap < -0.15) || (math.Abs(tGap) <= 0.15 && math.Abs(bGap) <= 0.15)
	note := "竞价平开/微幅震荡"
	switch {
	case tGap > 0.15 && bGap > 0.15:
		note = "集合竞价同步高开"
	case tGap < -0.15 && bGap < -0.15:
		note = "集合竞价同步低开"
	case tGap*bGap < -0.05:
		note = "集合竞价开盘方向背离"
	}
	return OpeningAlignment{
		TargetGapPercent:    round2(tGap),
		BenchmarkGapPercent: round2(bGap),
		Aligned:             aligned,
		Note:                note,
	}
}

func rollingLogReturns(closeArr [MaxSlots]float64, present, active [MaxSlots]bool, lastSlot, window int) ([MaxSlots]float64, [MaxSlots]bool) {
	var ret [MaxSlots]float64
	var valid [MaxSlots]bool
	for s := 0; s <= lastSlot; s++ {
		if !active[s] || !present[s] || closeArr[s] <= 0 {
			continue
		}
		segStart := 0
		if s >= pmStart {
			segStart = pmStart
		}
		prev := s - window
		if prev < segStart || !present[prev] || closeArr[prev] <= 0 {
			continue
		}
		ret[s] = math.Log(closeArr[s] / closeArr[prev])
		valid[s] = true
	}
	return ret, valid
}

func computePriceSync(
	tTrack, bTrack alignedTrack,
	tRet3 [MaxSlots]float64, tValid3 [MaxSlots]bool,
	bRet3 [MaxSlots]float64, bValid3 [MaxSlots]bool,
	tRet5 [MaxSlots]float64, tValid5 [MaxSlots]bool,
	bRet5 [MaxSlots]float64, bValid5 [MaxSlots]bool,
	active [MaxSlots]bool,
	startSlot, endSlot int,
) (score float64, signedCorr float64) {
	p3, s3, n3 := ewmaBlendedCorr(tRet3, tValid3, bRet3, bValid3, startSlot, endSlot)
	p5, s5, n5 := ewmaBlendedCorr(tRet5, tValid5, bRet5, bValid5, startSlot, endSlot)

	corr3 := 0.65*p3 + 0.35*s3
	corr5 := 0.65*p5 + 0.35*s5
	switch {
	case n3 >= 4 && n5 >= 4:
		signedCorr = 0.45*corr3 + 0.55*corr5
	case n3 >= 4:
		signedCorr = corr3
	case n5 >= 4:
		signedCorr = corr5
	default:
		signedCorr = 0
	}

	// VWAP relative sign agreement (both above or both below session VWAP).
	vwapMatchW := 0.0
	vwapTotalW := 0.0
	for s := startSlot; s <= endSlot; s++ {
		if !active[s] {
			continue
		}
		w := ewmaWeight(endSlot - s)
		td := tTrack.close[s] - tTrack.vwap[s]
		bd := bTrack.close[s] - bTrack.vwap[s]
		vwapTotalW += w
		if (td >= 0 && bd >= 0) || (td <= 0 && bd <= 0) {
			vwapMatchW += w
		}
	}
	vwapAgree := 0.5
	if vwapTotalW > 0 {
		vwapAgree = vwapMatchW / vwapTotalW
	}

	corrScore := mapCorrToScore(signedCorr)
	score = 0.78*corrScore + 0.22*(vwapAgree*100.0)
	return clampFloat(score, 0, 100), clampFloat(signedCorr, -1, 1)
}

func ewmaBlendedCorr(
	a [MaxSlots]float64, aValid [MaxSlots]bool,
	b [MaxSlots]float64, bValid [MaxSlots]bool,
	startSlot, endSlot int,
) (pearson, spearman float64, count int) {
	xs := make([]float64, 0, endSlot-startSlot+1)
	ys := make([]float64, 0, endSlot-startSlot+1)
	ws := make([]float64, 0, endSlot-startSlot+1)
	for s := startSlot; s <= endSlot; s++ {
		if !aValid[s] || !bValid[s] {
			continue
		}
		xs = append(xs, a[s])
		ys = append(ys, b[s])
		ws = append(ws, ewmaWeight(endSlot-s))
	}
	count = len(xs)
	if count < 4 {
		return 0, 0, count
	}
	pearson = weightedPearson(xs, ys, ws)
	rx := rankSlice(xs)
	ry := rankSlice(ys)
	spearman = weightedPearson(rx, ry, ws)
	return pearson, spearman, count
}

func computeLeadLag(
	tRet [MaxSlots]float64, tValid [MaxSlots]bool,
	bRet [MaxSlots]float64, bValid [MaxSlots]bool,
	lastSlot int,
) LeadLagDetail {
	curve := make([]LagPoint, 0, 11)
	zeroCorr := 0.0
	bestCorr := -2.0
	bestLag := 0

	for lag := -5; lag <= 5; lag++ {
		xs := make([]float64, 0, lastSlot+1)
		ys := make([]float64, 0, lastSlot+1)
		ws := make([]float64, 0, lastSlot+1)
		for s := 0; s <= lastSlot; s++ {
			ts := s + lag
			if ts < 0 || ts > lastSlot {
				continue
			}
			// Never cross lunch boundary between benchmark slot and target slot.
			if (s <= amEndSlot) != (ts <= amEndSlot) {
				continue
			}
			if !bValid[s] || !tValid[ts] {
				continue
			}
			xs = append(xs, tRet[ts])
			ys = append(ys, bRet[s])
			ws = append(ws, ewmaWeight(lastSlot-s))
		}
		c := 0.0
		if len(xs) >= 5 {
			c = weightedPearson(xs, ys, ws)
		}
		curve = append(curve, LagPoint{LagMinutes: lag, Corr: round3(c)})
		if lag == 0 {
			zeroCorr = c
		}
		if c > bestCorr {
			bestCorr = c
			bestLag = lag
		}
	}
	if bestCorr < -1.5 {
		bestCorr = 0
	}

	// Only declare lead/lag when strictly stronger than synchronous lag=0 by margin >= 0.04.
	declaredLag := 0
	if bestCorr >= 0.22 && bestLag != 0 && (bestCorr-zeroCorr) >= 0.04 {
		declaredLag = bestLag
	}
	peak := math.Max(zeroCorr, bestCorr)
	role := "弱关联"
	roleKey := "weak"
	switch {
	case peak < 0.20:
		role = "弱关联"
		roleKey = "weak"
	case declaredLag == 0:
		role = "同步共振"
		roleKey = "sync"
	case declaredLag > 0:
		role = fmt.Sprintf("滞后 %d 分钟跟风", declaredLag)
		roleKey = "lag"
	default:
		role = fmt.Sprintf("领先 %d 分钟先动", -declaredLag)
		roleKey = "lead"
	}

	return LeadLagDetail{
		LagMinutes: declaredLag,
		ZeroCorr:   round3(zeroCorr),
		BestCorr:   round3(peak),
		Role:       role,
		RoleKey:    roleKey,
		Curve:      curve,
	}
}

func leadLagScoreValue(detail LeadLagDetail) float64 {
	peak := math.Max(detail.ZeroCorr, detail.BestCorr)
	base := mapCorrToScore(peak)
	// Slight preference for tight synchronous or quick follower (0..2m).
	switch {
	case detail.LagMinutes >= 0 && detail.LagMinutes <= 2:
		return clampFloat(base, 0, 100)
	case detail.LagMinutes > 2:
		return clampFloat(base*0.92, 0, 100)
	default: // target leads benchmark: strong resonance, slightly distinguished from follower
		return clampFloat(base*0.94, 0, 100)
	}
}

func computeImpulses(tTrack, bTrack alignedTrack, lastSlot int) (ImpulseSummary, map[int]ImpulseEvent) {
	// Measure benchmark 4-minute rolling percentage change to catch crisp surges/drops.
	const win = 4
	var bMoves [MaxSlots]float64
	var bMoveValid [MaxSlots]bool
	moveSamples := make([]float64, 0, lastSlot+1)
	for s := 0; s <= lastSlot; s++ {
		segStart := 0
		if s >= pmStart {
			segStart = pmStart
		}
		if s-win < segStart || !bTrack.present[s] || !bTrack.present[s-win] || bTrack.close[s-win] <= 0 {
			continue
		}
		pct := (bTrack.close[s]/bTrack.close[s-win] - 1) * 100
		bMoves[s] = pct
		bMoveValid[s] = true
		moveSamples = append(moveSamples, pct)
	}

	bStd := stdDev(moveSamples)
	minPct := 0.65
	switch bTrack.instrumentType {
	case "index":
		minPct = 0.22
	case "etf":
		minPct = 0.38
	}
	threshold := math.Max(minPct, 1.55*bStd)

	// Target std for volatility-normalized follow check.
	tSamples := make([]float64, 0, lastSlot+1)
	for s := 0; s <= lastSlot; s++ {
		segStart := 0
		if s >= pmStart {
			segStart = pmStart
		}
		if s-win < segStart || !tTrack.present[s] || !tTrack.present[s-win] || tTrack.close[s-win] <= 0 {
			continue
		}
		tSamples = append(tSamples, (tTrack.close[s]/tTrack.close[s-win]-1)*100)
	}
	tStd := stdDev(tSamples)
	volScale := 1.0
	if bStd > 1e-4 && tStd > 1e-4 {
		volScale = clampFloat(tStd/bStd, 0.5, 3.0)
	}

	// Pick non-overlapping local extrema above threshold (min spacing = 6 minutes).
	type peakCandidate struct {
		slot int
		move float64
	}
	candidates := make([]peakCandidate, 0, 12)
	for s := 0; s <= lastSlot; s++ {
		if !bMoveValid[s] || math.Abs(bMoves[s]) < threshold {
			continue
		}
		isLocal := true
		for d := -2; d <= 2; d++ {
			ns := s + d
			if ns < 0 || ns > lastSlot || ns == s || !bMoveValid[ns] {
				continue
			}
			if (s <= amEndSlot) != (ns <= amEndSlot) {
				continue
			}
			if math.Abs(bMoves[ns]) > math.Abs(bMoves[s]) {
				isLocal = false
				break
			}
		}
		if isLocal {
			candidates = append(candidates, peakCandidate{slot: s, move: bMoves[s]})
		}
	}
	// Deduplicate within 6 minutes keeping strongest magnitude.
	selected := make([]peakCandidate, 0, 10)
	for _, cand := range candidates {
		if len(selected) > 0 && cand.slot-selected[len(selected)-1].slot < 6 && (cand.slot <= amEndSlot) == (selected[len(selected)-1].slot <= amEndSlot) {
			if math.Abs(cand.move) > math.Abs(selected[len(selected)-1].move) {
				selected[len(selected)-1] = cand
			}
			continue
		}
		selected = append(selected, cand)
	}
	if len(selected) > 10 {
		// Keep the 10 strongest impulses in chronological order.
		sort.Slice(selected, func(i, j int) bool {
			return math.Abs(selected[i].move) > math.Abs(selected[j].move)
		})
		selected = selected[:10]
		sort.Slice(selected, func(i, j int) bool { return selected[i].slot < selected[j].slot })
	}

	events := make([]ImpulseEvent, 0, len(selected))
	bySlot := make(map[int]ImpulseEvent, len(selected))
	followedCnt := 0
	volConfirmedCnt := 0
	lagSum := 0.0

	for _, cand := range selected {
		dir := "up"
		sign := 1.0
		if cand.move < 0 {
			dir = "down"
			sign = -1.0
		}
		segStart := 0
		segEnd := min(amEndSlot, lastSlot)
		if cand.slot >= pmStart {
			segStart = pmStart
			segEnd = lastSlot
		}
		bestLag := 0
		bestTMove := 0.0
		bestVR := 0.0
		sealedDuring := false
		for lag := 0; lag <= 3; lag++ {
			ts := cand.slot + lag
			if ts > segEnd || ts-win < segStart {
				continue
			}
			if !tTrack.present[ts] || !tTrack.present[ts-win] || tTrack.close[ts-win] <= 0 {
				continue
			}
			tMove := (tTrack.close[ts]/tTrack.close[ts-win] - 1) * 100
			if lag == 0 || tMove*sign > bestTMove*sign {
				bestTMove = tMove
				bestLag = lag
			}
			if tTrack.vr5m[ts] > bestVR {
				bestVR = tTrack.vr5m[ts]
			}
			if tTrack.sealed[ts] {
				sealedDuring = true
			}
		}
		expected := math.Abs(cand.move) * volScale
		followed := (bestTMove*sign >= math.Max(0.18, 0.32*expected)) || (dir == "up" && sealedDuring && tTrack.close[cand.slot] > tTrack.preClose)
		volConfirmed := followed && bestVR >= 1.25
		if followed {
			followedCnt++
			lagSum += float64(bestLag)
		}
		if volConfirmed {
			volConfirmedCnt++
		}
		evt := ImpulseEvent{
			Time:            slotClock(cand.slot),
			Direction:       dir,
			BenchmarkChange: round2(cand.move),
			TargetChange:    round2(bestTMove),
			TargetVR5m:      round2(bestVR),
			LagMinutes:      bestLag,
			Followed:        followed,
			VolumeConfirmed: volConfirmed,
		}
		events = append(events, evt)
		bySlot[cand.slot] = evt
	}

	avgLag := 0.0
	if followedCnt > 0 {
		avgLag = lagSum / float64(followedCnt)
	}
	summary := "基准今日暂未出现显著盘中急拉/急杀脉冲"
	if len(events) > 0 {
		summary = fmt.Sprintf("基准今日 %d 次显著脉冲，个股跟进 %d 次（%d 次放量共振，平均滞后 %.1f 分钟）", len(events), followedCnt, volConfirmedCnt, avgLag)
	}
	return ImpulseSummary{
		BenchmarkCount:       len(events),
		FollowedCount:        followedCnt,
		VolumeConfirmedCount: volConfirmedCnt,
		AvgLagMinutes:        round2(avgLag),
		Summary:              summary,
		Events:               events,
	}, bySlot
}

func computeElasticityAsymmetry(
	tRet [MaxSlots]float64, tValid [MaxSlots]bool,
	bRet [MaxSlots]float64, bValid [MaxSlots]bool,
	lastSlot int,
	impulses ImpulseSummary,
	benchType string,
) (AsymmetryDetail, float64) {
	xs := make([]float64, 0, lastSlot+1)
	ys := make([]float64, 0, lastSlot+1)
	ws := make([]float64, 0, lastSlot+1)
	for s := 0; s <= lastSlot; s++ {
		if !tValid[s] || !bValid[s] {
			continue
		}
		xs = append(xs, bRet[s])
		ys = append(ys, tRet[s])
		ws = append(ws, ewmaWeight(lastSlot-s))
	}
	if len(xs) < 5 {
		return AsymmetryDetail{Label: "样本积累中"}, 50
	}

	beta, r2 := weightedOLS(xs, ys, ws)
	bStd := stdDev(xs)
	thresh := math.Max(0.0005, 0.35*bStd)

	upNum, upDen := 0.0, 0.0
	downNum, downDen := 0.0, 0.0
	for i := range xs {
		if xs[i] > thresh {
			upNum += ys[i] * ws[i]
			upDen += xs[i] * ws[i]
		} else if xs[i] < -thresh {
			downNum += ys[i] * ws[i]
			downDen += xs[i] * ws[i]
		}
	}
	upCap := 0.0
	if upDen > 1e-9 {
		upCap = clampFloat(upNum/upDen, -3.0, 5.0)
	}
	downCap := 0.0
	if downDen < -1e-9 {
		downCap = clampFloat(downNum/downDen, -3.0, 5.0)
	}

	// Normalize elasticity reference depending on benchmark asset class.
	refScale := 1.0
	if benchType == "index" {
		refScale = 1.6
	} else if benchType == "etf" {
		refScale = 1.25
	}
	uNorm := upCap / refScale
	dNorm := downCap / refScale

	label := "弹性一般"
	switch {
	case beta < -0.15:
		label = "反向波动"
	case uNorm >= 0.70 && dNorm <= 0.55 && uNorm-dNorm >= 0.25:
		label = "跟涨抗跌"
	case dNorm >= 0.70 && uNorm <= 0.45 && dNorm-uNorm >= 0.25:
		label = "跟跌不跟涨"
	case uNorm >= 0.65 && dNorm >= 0.65:
		label = "同涨同跌"
	case math.Abs(uNorm) < 0.35 && math.Abs(dNorm) < 0.35:
		label = "弹性偏弱"
	case uNorm > dNorm:
		label = "偏强跟随"
	default:
		label = "偏弱跟随"
	}

	// Score combines R^2 fit, impulse follow hit rate, and effective positive elasticity.
	r2Score := clampFloat(math.Sqrt(math.Max(0, r2))*100.0, 0, 100)
	if beta < 0 {
		r2Score *= 0.2
	}
	impulseRate := 0.5
	if impulses.BenchmarkCount > 0 {
		impulseRate = float64(impulses.FollowedCount) / float64(impulses.BenchmarkCount)
	}
	// Effective elasticity peaks around [0.6..1.8] relative to refScale.
	effBeta := beta / refScale
	betaScore := 0.0
	if effBeta > 0 {
		if effBeta <= 1.0 {
			betaScore = effBeta * 100.0
		} else if effBeta <= 2.2 {
			betaScore = 100.0 - (effBeta-1.0)*18.0
		} else {
			betaScore = math.Max(45.0, 78.0-(effBeta-2.2)*15.0)
		}
	}
	score := 0.42*r2Score + 0.38*(impulseRate*100.0) + 0.20*betaScore
	return AsymmetryDetail{
		Beta:            round2(beta),
		R2:              round3(r2),
		UpsideCapture:   round2(upCap),
		DownsideCapture: round2(downCap),
		Label:           label,
	}, clampFloat(score, 0, 100)
}

func computeVolumeRatioSync(
	tTrack, bTrack alignedTrack,
	tRet5 [MaxSlots]float64, tValid5 [MaxSlots]bool,
	bRet5 [MaxSlots]float64, bValid5 [MaxSlots]bool,
	active [MaxSlots]bool,
	startSlot, endSlot, alignLag int,
) (VolumeRatioDetail, float64) {
	// Log-transform VR5m across [startSlot..endSlot] and compute Z-scores for scale invariance.
	tLogVals := make([]float64, 0, endSlot-startSlot+1)
	bLogVals := make([]float64, 0, endSlot-startSlot+1)
	tRetVals := make([]float64, 0, endSlot-startSlot+1)
	bRetVals := make([]float64, 0, endSlot-startSlot+1)
	for s := startSlot; s <= endSlot; s++ {
		if !active[s] {
			continue
		}
		if tTrack.vr5m[s] > 0 {
			tLogVals = append(tLogVals, math.Log(tTrack.vr5m[s]))
		}
		if bTrack.vr5m[s] > 0 {
			bLogVals = append(bLogVals, math.Log(bTrack.vr5m[s]))
		}
		if tValid5[s] {
			tRetVals = append(tRetVals, tRet5[s])
		}
		if bValid5[s] {
			bRetVals = append(bRetVals, bRet5[s])
		}
	}
	tMuV, tSigV := meanStd(tLogVals)
	bMuV, bSigV := meanStd(bLogVals)
	if tSigV < 0.08 {
		tSigV = 0.08
	}
	if bSigV < 0.08 {
		bSigV = 0.08
	}
	tSigR := math.Max(stdDev(tRetVals), 0.0015)
	bSigR := math.Max(stdDev(bRetVals), 0.0010)

	// Directed volume-price impulse vectors: s(t) = tanh(r_5m / sig_r) * softplus(z_v)
	sa := make([]float64, 0, endSlot-startSlot+1)
	sb := make([]float64, 0, endSlot-startSlot+1)
	ws := make([]float64, 0, endSlot-startSlot+1)

	surgeTotal := 0
	surgeConfirmed := 0
	divergenceCount := 0

	for s := startSlot; s <= endSlot; s++ {
		ts := s + alignLag
		if ts > endSlot || (s <= amEndSlot) != (ts <= amEndSlot) {
			continue
		}
		if !active[s] || !active[ts] || !bValid5[s] || !tValid5[ts] {
			continue
		}
		zVB := (math.Log(math.Max(bTrack.vr5m[s], 0.05)) - bMuV) / bSigV
		zVT := (math.Log(math.Max(tTrack.vr5m[ts], 0.05)) - tMuV) / tSigV

		dirB := math.Tanh(bRet5[s] / bSigR)
		dirT := math.Tanh(tRet5[ts] / tSigR)

		impB := dirB * softplus(zVB)
		impT := dirT * softplus(zVT)
		w := ewmaWeight(endSlot - s)

		sa = append(sa, impT)
		sb = append(sb, impB)
		ws = append(ws, w)

		// Benchmark volume surge check: requires target's absolute VR5m to actually expand too.
		if zVB > 0.9 || bTrack.vr5m[s] >= 1.50 {
			surgeTotal++
			sameDir := bRet5[s]*tRet5[ts] > 0
			if sameDir && tTrack.vr5m[ts] >= 1.25 {
				surgeConfirmed++
			}
			// Volume-price divergence / heavy distribution detection:
			// Benchmark rallies on volume while target prints heavy volume with drop or stagnation.
			if bRet5[s] > 0.5*bSigR && tTrack.vr5m[ts] >= 1.80 && (tRet5[ts] < -0.25*tSigR || tRet5[ts] < 0.12*bRet5[s]) {
				divergenceCount++
			}
		}
	}

	directedSync := 0.0
	if len(sa) >= 4 {
		// Combine weighted cosine similarity (preserves direction+amplitude) and Pearson correlation.
		cosSim := weightedCosine(sa, sb, ws)
		pearSim := weightedPearson(sa, sb, ws)
		directedSync = clampFloat(0.6*cosSim+0.4*pearSim, -1, 1)
	}

	surgeRate := 0.5
	if surgeTotal > 0 {
		surgeRate = float64(surgeConfirmed) / float64(surgeTotal)
	}

	// Cumulative volume ratio parity (do both have elevated session activity?).
	last := endSlot
	cumParity := 1.0 - math.Min(1.0, math.Abs(math.Log(math.Max(tTrack.vrCum[last], 0.1))-math.Log(math.Max(bTrack.vrCum[last], 0.1)))/1.4)

	score := 0.52*mapCorrToScore(directedSync) + 0.33*(surgeRate*100.0) + 0.15*(cumParity*100.0)
	if divergenceCount > 0 {
		penalty := math.Min(28.0, float64(divergenceCount)*7.0)
		score = math.Max(0, score-penalty)
	}

	status := "量能平稳"
	switch {
	case directedSync <= -0.20:
		status = "资金反向背离"
	case divergenceCount >= 2:
		status = "放量滞涨预警"
	case score >= 68 && (surgeTotal == 0 || surgeRate >= 0.45):
		status = "量价同步放大"
	case surgeTotal >= 2 && surgeRate < 0.25:
		status = "无量弱跟"
	case score >= 52:
		status = "量能温和跟随"
	default:
		status = "量能联动偏弱"
	}

	return VolumeRatioDetail{
		TargetCumVR:         round2(tTrack.vrCum[last]),
		BenchmarkCumVR:      round2(bTrack.vrCum[last]),
		Recent5mVRTarget:    round2(tTrack.vr5m[last]),
		Recent5mVRBenchmark: round2(bTrack.vr5m[last]),
		DirectedSync:        round3(directedSync),
		SurgeResponseRate:   round2(surgeRate),
		DivergenceCount:     divergenceCount,
		HistoryBaselineDays: min(tTrack.historyDays, bTrack.historyDays),
		Status:              status,
	}, clampFloat(score, 0, 100)
}

func evaluateMarketControl(
	tRet5 [MaxSlots]float64, tValid5 [MaxSlots]bool,
	bRet5 [MaxSlots]float64, bValid5 [MaxSlots]bool,
	mTrack alignedTrack,
	active [MaxSlots]bool,
	lastSlot int,
) *MarketControl {
	mLimit := min(lastSlot, mTrack.lastSlot)
	mRet5, mValid5 := rollingLogReturns(mTrack.close, mTrack.present, active, mLimit, 5)

	xs := make([]float64, 0, mLimit+1)
	ys := make([]float64, 0, mLimit+1)
	ms := make([]float64, 0, mLimit+1)
	ws := make([]float64, 0, mLimit+1)
	for s := 0; s <= mLimit; s++ {
		if !tValid5[s] || !bValid5[s] || !mValid5[s] {
			continue
		}
		xs = append(xs, tRet5[s])
		ys = append(ys, bRet5[s])
		ms = append(ms, mRet5[s])
		ws = append(ws, ewmaWeight(mLimit-s))
	}
	if len(xs) < 8 {
		return nil
	}
	rAB := weightedPearson(xs, ys, ws)
	rAM := weightedPearson(xs, ms, ws)
	rBM := weightedPearson(ys, ms, ws)
	denom := math.Sqrt(math.Max(1e-9, (1-rAM*rAM)*(1-rBM*rBM)))
	partial := clampFloat((rAB-rAM*rBM)/denom, -1, 1)

	marketDriven := rAB >= 0.45 && (partial < 0.25 || (rAB-partial) >= 0.30)
	note := fmt.Sprintf("剔除%s后纯相关性 %.2f，属于标的间直接共振", mTrack.name, partial)
	if marketDriven {
		note = fmt.Sprintf("原始相关 %.2f，但剔除%s后降至 %.2f，主要受大盘共振带动", rAB, mTrack.name, partial)
	} else if partial < 0.15 {
		note = fmt.Sprintf("剔除%s后纯相关性 %.2f，联动偏弱", mTrack.name, partial)
	}
	return &MarketControl{
		IndexSymbol:     mTrack.symbol,
		IndexName:       mTrack.name,
		RawPriceCorr:    round3(rAB),
		ExcessPriceCorr: round3(partial),
		MarketDriven:    marketDriven,
		Note:            note,
	}
}

func compositeFollowScore(priceSync, elasticity, leadLag, volumeSync, signedCorr float64) int {
	base := 0.35*priceSync + 0.20*elasticity + 0.15*leadLag + 0.30*volumeSync
	// Soft price-direction gate prevents negative/seesaw moves from scoring high via volume alone.
	gate := 1.0
	switch {
	case signedCorr <= 0:
		gate = 0.18 * math.Exp(1.8*signedCorr)
	case signedCorr < 0.25:
		gate = 0.38 + 0.62*(signedCorr/0.25)
	}
	return clampInt(int(math.Round(base*gate)), 0, 100)
}

func earlyDirectionScore(tTrack, bTrack alignedTrack, lastSlot int, opening OpeningAlignment) float64 {
	tChg := pctChange(tTrack.close[lastSlot], firstPresentOpen(tTrack))
	bChg := pctChange(bTrack.close[lastSlot], firstPresentOpen(bTrack))
	score := 50.0
	if tChg*bChg > 0 {
		score = 72.0
	} else if tChg*bChg < 0 {
		score = 22.0
	}
	if opening.Aligned {
		score += 10.0
	}
	return clampFloat(score, 0, 100)
}

func earlyVolumeScore(tTrack, bTrack alignedTrack, lastSlot int) float64 {
	diff := math.Abs(math.Log(math.Max(tTrack.vrCum[lastSlot], 0.1)) - math.Log(math.Max(bTrack.vrCum[lastSlot], 0.1)))
	return clampFloat((1.0-math.Min(1.0, diff/1.5))*85.0, 10, 90)
}

func findRecentWindowStart(activeSlots []int, minutes int) int {
	if len(activeSlots) <= minutes {
		if len(activeSlots) == 0 {
			return 0
		}
		return activeSlots[0]
	}
	return activeSlots[len(activeSlots)-minutes]
}

func describeRegimeChange(delta, effectiveMin int) string {
	if effectiveMin <= recentWinM+3 {
		return "同步观察中"
	}
	switch {
	case delta >= 10:
		return fmt.Sprintf("明显升温（近30分钟 +%d）", delta)
	case delta >= 4:
		return fmt.Sprintf("温和增强（近30分钟 +%d）", delta)
	case delta <= -10:
		return fmt.Sprintf("明显脱钩（近30分钟 %d）", delta)
	case delta <= -4:
		return fmt.Sprintf("有所降温（近30分钟 %d）", delta)
	default:
		return "联动稳定"
	}
}

func buildLimitStatus(tTrack, bTrack alignedTrack, effectiveMin int) LimitStatus {
	status := LimitStatus{
		TargetSealed:      tTrack.sealedAt != "",
		TargetSealedAt:    tTrack.sealedAt,
		BenchmarkSealed:   bTrack.sealedAt != "",
		BenchmarkSealedAt: bTrack.sealedAt,
	}
	parts := make([]string, 0, 2)
	if status.TargetSealed {
		parts = append(parts, fmt.Sprintf("%s 于 %s 封板", tTrack.name, status.TargetSealedAt))
	}
	if status.BenchmarkSealed {
		parts = append(parts, fmt.Sprintf("%s 于 %s 封板", bTrack.name, status.BenchmarkSealedAt))
	}
	if len(parts) > 0 {
		status.Note = fmt.Sprintf("%s，跟随度已按封板前 %d 分钟有效交易段计算", strings.Join(parts, "，"), effectiveMin)
	}
	return status
}

func buildResonanceTags(
	sessionScore, recentScore int,
	signedCorr float64,
	leadLag LeadLagDetail,
	asym AsymmetryDetail,
	vol VolumeRatioDetail,
	marketCtrl *MarketControl,
	limit LimitStatus,
) []string {
	tags := make([]string, 0, 6)
	switch {
	case signedCorr <= -0.25:
		tags = append(tags, "反向跷跷板")
	case sessionScore >= 75:
		tags = append(tags, "强共振跟随")
	case sessionScore >= 55:
		tags = append(tags, "中度跟随")
	case sessionScore >= 35:
		tags = append(tags, "弱跟随")
	default:
		tags = append(tags, "独立走势")
	}
	if leadLag.Role != "" && leadLag.Role != "弱关联" && leadLag.Role != "反向跷跷板" {
		tags = append(tags, leadLag.Role)
	}
	if vol.Status != "" && vol.Status != "量能平稳" {
		tags = append(tags, vol.Status)
	}
	if asym.Label != "" && asym.Label != "弹性一般" && asym.Label != "样本积累中" {
		tags = append(tags, asym.Label)
	}
	if marketCtrl != nil && marketCtrl.MarketDriven {
		tags = append(tags, "大盘驱动为主")
	}
	if recentScore-sessionScore >= 10 {
		tags = append(tags, "近30m升温")
	}
	if limit.TargetSealed {
		tags = append(tags, "已封板保护")
	}
	return uniqueStrings(tags)
}

func buildResonanceSummary(
	targetName, benchName string,
	sessionScore, recentScore int,
	leadLag LeadLagDetail,
	asym AsymmetryDetail,
	vol VolumeRatioDetail,
	impulses ImpulseSummary,
	marketCtrl *MarketControl,
) string {
	parts := []string{
		fmt.Sprintf("%s 对 %s 当日全天跟随度 %d 分（近30分钟 %d 分），表现为「%s · %s · %s」",
			targetName, benchName, sessionScore, recentScore, leadLag.Role, asym.Label, vol.Status),
	}
	if impulses.BenchmarkCount > 0 {
		parts = append(parts, impulses.Summary)
	}
	if marketCtrl != nil && marketCtrl.MarketDriven {
		parts = append(parts, marketCtrl.Note)
	}
	return strings.Join(parts, "；") + "。"
}

func buildChartPoints(tTrack, bTrack alignedTrack, lastSlot int, impulses map[int]ImpulseEvent) []ChartPoint {
	points := make([]ChartPoint, 0, lastSlot+1)
	for s := 0; s <= lastSlot; s++ {
		if !tTrack.present[s] || !bTrack.present[s] {
			continue
		}
		pt := ChartPoint{
			Time:                slotClock(s),
			TargetChange:        round2(pctChange(tTrack.close[s], tTrack.preClose)),
			BenchmarkChange:     round2(pctChange(bTrack.close[s], bTrack.preClose)),
			TargetVWAPChange:    round2(pctChange(tTrack.vwap[s], tTrack.preClose)),
			BenchmarkVWAPChange: round2(pctChange(bTrack.vwap[s], bTrack.preClose)),
			TargetVR5m:          round2(tTrack.vr5m[s]),
			BenchmarkVR5m:       round2(bTrack.vr5m[s]),
			TargetAmount:        tTrack.amount[s],
			BenchmarkAmount:     bTrack.amount[s],
		}
		if evt, ok := impulses[s]; ok {
			pt.ImpulseDir = evt.Direction
			pt.ImpulseFollowed = evt.Followed
		}
		points = append(points, pt)
	}
	return points
}

// --- Time & math helpers ---

func clockToSlot(clock string) int {
	clock = strings.TrimSpace(clock)
	if len(clock) < 5 {
		return -1
	}
	h, err1 := strconv.Atoi(clock[:2])
	m, err2 := strconv.Atoi(clock[3:5])
	if err1 != nil || err2 != nil {
		return -1
	}
	total := h*60 + m
	amOpen := 9*60 + 30
	amClose := 11*60 + 30
	pmOpen := 13 * 60
	pmClose := 15 * 60
	if total >= amOpen && total <= amClose {
		return total - amOpen
	}
	if total >= pmOpen && total <= pmClose {
		return pmStart + (total - pmOpen)
	}
	return -1
}

func slotClock(slot int) string {
	if slot < 0 {
		return "09:30"
	}
	if slot <= amEndSlot {
		total := 9*60 + 30 + slot
		return fmt.Sprintf("%02d:%02d", total/60, total%60)
	}
	if slot > pmEndSlot {
		slot = pmEndSlot
	}
	total := 13*60 + (slot - pmStart)
	return fmt.Sprintf("%02d:%02d", total/60, total%60)
}

func ewmaWeight(ageMinutes int) float64 {
	if ageMinutes <= 0 {
		return 1.0
	}
	return math.Exp(-math.Ln2 * float64(ageMinutes) / halfLifeM)
}

func mapCorrToScore(corr float64) float64 {
	if corr <= 0 {
		return 0
	}
	// Smooth convex-to-linear curve: 0.30 -> 38, 0.50 -> 58, 0.75 -> 81, 0.90 -> 94.
	return clampFloat(math.Pow(corr, 0.85)*100.0, 0, 100)
}

func weightedPearson(xs, ys, ws []float64) float64 {
	n := len(xs)
	if n < 2 || len(ys) != n || len(ws) != n {
		return 0
	}
	wSum := 0.0
	mx, my := 0.0, 0.0
	for i := 0; i < n; i++ {
		w := ws[i]
		wSum += w
		mx += w * xs[i]
		my += w * ys[i]
	}
	if wSum <= 0 {
		return 0
	}
	mx /= wSum
	my /= wSum
	cov, vx, vy := 0.0, 0.0, 0.0
	for i := 0; i < n; i++ {
		w := ws[i]
		dx := xs[i] - mx
		dy := ys[i] - my
		cov += w * dx * dy
		vx += w * dx * dx
		vy += w * dy * dy
	}
	if vx <= 1e-15 || vy <= 1e-15 {
		return 0
	}
	return clampFloat(cov/math.Sqrt(vx*vy), -1, 1)
}

func weightedCosine(xs, ys, ws []float64) float64 {
	n := len(xs)
	if n == 0 || len(ys) != n || len(ws) != n {
		return 0
	}
	dot, nx, ny := 0.0, 0.0, 0.0
	for i := 0; i < n; i++ {
		w := ws[i]
		dot += w * xs[i] * ys[i]
		nx += w * xs[i] * xs[i]
		ny += w * ys[i] * ys[i]
	}
	if nx <= 1e-15 || ny <= 1e-15 {
		return 0
	}
	return clampFloat(dot/math.Sqrt(nx*ny), -1, 1)
}

func weightedOLS(xs, ys, ws []float64) (beta, r2 float64) {
	n := len(xs)
	if n < 2 {
		return 0, 0
	}
	wSum := 0.0
	mx, my := 0.0, 0.0
	for i := 0; i < n; i++ {
		wSum += ws[i]
		mx += ws[i] * xs[i]
		my += ws[i] * ys[i]
	}
	if wSum <= 0 {
		return 0, 0
	}
	mx /= wSum
	my /= wSum
	cov, vx, vy := 0.0, 0.0, 0.0
	for i := 0; i < n; i++ {
		dx := xs[i] - mx
		dy := ys[i] - my
		cov += ws[i] * dx * dy
		vx += ws[i] * dx * dx
		vy += ws[i] * dy * dy
	}
	if vx <= 1e-15 {
		return 0, 0
	}
	beta = cov / vx
	if vy <= 1e-15 {
		return beta, 0
	}
	r := clampFloat(cov/math.Sqrt(vx*vy), -1, 1)
	return beta, r * r
}

func rankSlice(values []float64) []float64 {
	n := len(values)
	type pair struct {
		idx int
		val float64
	}
	items := make([]pair, n)
	for i, v := range values {
		items[i] = pair{idx: i, val: v}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].val < items[j].val })
	ranks := make([]float64, n)
	for i := 0; i < n; {
		j := i + 1
		for j < n && items[j].val == items[i].val {
			j++
		}
		avgRank := float64(i+j-1) / 2.0
		for k := i; k < j; k++ {
			ranks[items[k].idx] = avgRank
		}
		i = j
	}
	return ranks
}

func meanStd(values []float64) (mean, std float64) {
	n := len(values)
	if n == 0 {
		return 0, 0
	}
	for _, v := range values {
		mean += v
	}
	mean /= float64(n)
	if n < 2 {
		return mean, 0
	}
	ss := 0.0
	for _, v := range values {
		d := v - mean
		ss += d * d
	}
	return mean, math.Sqrt(ss / float64(n))
}

func stdDev(values []float64) float64 {
	_, s := meanStd(values)
	return s
}

func softplus(x float64) float64 {
	if x > 20 {
		return x
	}
	if x < -20 {
		return 0
	}
	return math.Log1p(math.Exp(x))
}

func pctChange(price, preClose float64) float64 {
	if preClose <= 0 || price <= 0 {
		return 0
	}
	return (price/preClose - 1) * 100
}

func clampFloat(v, lo, hi float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return lo
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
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

func round4(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return math.Round(v*10000) / 10000
}

func uniqueStrings(items []string) []string {
	out := make([]string, 0, len(items))
	seen := make(map[string]struct{}, len(items))
	for _, item := range items {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		if _, ok := seen[item]; ok {
			continue
		}
		seen[item] = struct{}{}
		out = append(out, item)
	}
	return out
}
