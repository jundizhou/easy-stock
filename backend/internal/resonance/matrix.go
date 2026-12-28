package resonance

import (
	"math"
	"sort"
	"strings"
	"sync"
	"time"

	"easy-stock/backend/internal/foundation"
)

const (
	// MinMatrixMinutesForScan is the minimum distinct trading minutes accumulated
	// in memory before full-market vectorized coarse scan activates.
	MinMatrixMinutesForScan = 10
)

type stockMatrixEntry struct {
	symbol       string
	name         string
	board        string
	preClose     float32
	latestPrice  float32
	latestOpen   float32
	latestHigh   float32
	latestLow    float32
	latestChange float32
	latestAmount float64
	latestVR     float32
	isST         bool
	suspended    bool

	price    [MaxSlots]float32
	cumAmt   [MaxSlots]float64
	vr       [MaxSlots]float32
	slotMask [MaxSlots]uint8
}

// IntradayMatrix maintains a compact, thread-safe in-memory snapshot grid of
// all A-shares for the active trading session (~20 MB for 5,300 stocks).
// It is fed passively by monitor.Engine's existing full-market snapshot loop at
// zero additional upstream network cost.
type IntradayMatrix struct {
	mu            sync.RWMutex
	tradeDate     string
	lastClock     string
	lastUpdatedAt time.Time
	slotPopulated [MaxSlots]bool
	minuteCount   int

	entries  []*stockMatrixEntry
	bySymbol map[string]int
}

func NewIntradayMatrix() *IntradayMatrix {
	return &IntradayMatrix{
		entries:  make([]*stockMatrixEntry, 0, 5400),
		bySymbol: make(map[string]int, 5400),
	}
}

// RecordSnapshot ingests one full-market snapshot tick into the current session's
// minute grid. Non-trading minutes still refresh latest headline fields without
// corrupting intraday time slots.
func (m *IntradayMatrix) RecordSnapshot(rows []foundation.MarketSnapshotRow, meta foundation.SourceMeta, now time.Time) {
	if m == nil || len(rows) == 0 {
		return
	}
	if now.IsZero() {
		now = time.Now()
	}
	local := now.In(foundation.AStockLocation)
	tradeDate := strings.TrimSpace(meta.TradeDate)
	if tradeDate == "" {
		for _, row := range rows {
			if row.TradeDate != "" {
				tradeDate = row.TradeDate
				break
			}
		}
	}
	if tradeDate == "" {
		tradeDate = local.Format("2006-01-02")
	}

	slot := timeToMatrixSlot(local)

	m.mu.Lock()
	defer m.mu.Unlock()

	// Roll over cleanly on a new trading date.
	if m.tradeDate != "" && tradeDate != m.tradeDate {
		m.resetLocked()
	}
	m.tradeDate = tradeDate
	m.lastUpdatedAt = local

	if slot >= 0 {
		if !m.slotPopulated[slot] {
			m.slotPopulated[slot] = true
			m.minuteCount++
		}
		m.lastClock = slotClock(slot)
	}

	for _, row := range rows {
		sym := normalizeRowSymbol(row.Symbol)
		if sym == "" {
			continue
		}
		idx, exists := m.bySymbol[sym]
		var entry *stockMatrixEntry
		if !exists {
			idx = len(m.entries)
			entry = &stockMatrixEntry{
				symbol: sym,
				name:   strings.TrimSpace(row.Name),
				board:  row.Board,
			}
			m.entries = append(m.entries, entry)
			m.bySymbol[sym] = idx
		} else {
			entry = m.entries[idx]
		}
		if row.Name != "" {
			entry.name = strings.TrimSpace(row.Name)
		}
		if row.Board != "" {
			entry.board = row.Board
		}
		if row.PreviousClose > 0 {
			entry.preClose = float32(row.PreviousClose)
		}
		if row.Price > 0 {
			entry.latestPrice = float32(row.Price)
		}
		if row.Open > 0 {
			entry.latestOpen = float32(row.Open)
		}
		if row.High > 0 {
			entry.latestHigh = float32(row.High)
		}
		if row.Low > 0 {
			entry.latestLow = float32(row.Low)
		}
		entry.latestChange = float32(row.ChangePercent)
		if row.Amount > 0 {
			entry.latestAmount = row.Amount
		}
		if row.VolumeRatio > 0 {
			entry.latestVR = float32(row.VolumeRatio)
		}
		entry.isST = row.IsST
		entry.suspended = row.Suspended

		if slot >= 0 && row.Price > 0 && !row.Suspended {
			entry.price[slot] = float32(row.Price)
			entry.cumAmt[slot] = row.Amount
			entry.vr[slot] = float32(row.VolumeRatio)
			entry.slotMask[slot] = 1
		}
	}
}

func (m *IntradayMatrix) resetLocked() {
	m.entries = m.entries[:0]
	m.bySymbol = make(map[string]int, 5400)
	m.slotPopulated = [MaxSlots]bool{}
	m.minuteCount = 0
	m.lastClock = ""
}

// Status returns live coverage statistics for the in-memory intraday grid.
func (m *IntradayMatrix) Status() MatrixStatus {
	if m == nil {
		return MatrixStatus{}
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	updated := ""
	if !m.lastUpdatedAt.IsZero() {
		updated = m.lastUpdatedAt.Format(time.RFC3339)
	}
	return MatrixStatus{
		TradeDate:     m.tradeDate,
		StockCount:    len(m.entries),
		MinuteCount:   m.minuteCount,
		LastClock:     m.lastClock,
		ReadyForScan:  m.minuteCount >= MinMatrixMinutesForScan && len(m.entries) > 0,
		LastUpdatedAt: updated,
	}
}

// LatestSnapshot returns the latest cached snapshot metadata for a single symbol.
func (m *IntradayMatrix) LatestSnapshot(symbol string) (foundation.MarketSnapshotRow, bool) {
	if m == nil {
		return foundation.MarketSnapshotRow{}, false
	}
	sym := normalizeRowSymbol(symbol)
	m.mu.RLock()
	defer m.mu.RUnlock()
	idx, ok := m.bySymbol[sym]
	if !ok {
		return foundation.MarketSnapshotRow{}, false
	}
	return entryToSnapshotRow(m.entries[idx], m.tradeDate), true
}

// CoarseScanOptions configures fast vectorized full-market screening.
type CoarseScanOptions struct {
	AllowedSymbols   map[string]bool            // nil = full market; non-nil = restrict to subset (e.g. same sector/theme)
	TargetSeries     *foundation.IntradaySeries // optional fallback curve when target is an ETF/index not in A-share snapshot
	OrthogonalMarket bool                       // project out cross-sectional market return vector
	PositiveLimit    int
	SeesawLimit      int
	MinAmount        float64
}

// CoarseCandidate is one fast-screened stock from Stage 1.
type CoarseCandidate struct {
	Symbol        string
	Name          string
	LatestPrice   float64
	ChangePercent float64
	Amount        float64
	VolumeRatio   float64
	CoarseScore   float64 // -1..1
	PriceCorr     float64
	RecentCorr    float64
	VolumeCorr    float64
	LagMinutes    int
}

// CoarseScanResult bundles Stage 1 screening hits and metrics.
type CoarseScanResult struct {
	Ready         bool
	TradeDate     string
	AsOf          string
	MatrixMinutes int
	UniverseCount int
	Positive      []CoarseCandidate
	Seesaw        []CoarseCandidate
	ComputeMS     int64
}

// CoarseScan performs a single-pass vectorized scan over all stocks in the
// in-memory intraday grid. On 5,000 stocks × 240 minutes this executes in < 5ms.
func (m *IntradayMatrix) CoarseScan(targetSymbol string, opts CoarseScanOptions) CoarseScanResult {
	started := time.Now()
	if m == nil {
		return CoarseScanResult{}
	}
	targetKey := normalizeRowSymbol(targetSymbol)
	if opts.PositiveLimit <= 0 {
		opts.PositiveLimit = 26
	}
	if opts.SeesawLimit <= 0 {
		opts.SeesawLimit = 3
	}

	m.mu.RLock()
	defer m.mu.RUnlock()

	if m.minuteCount < MinMatrixMinutesForScan || len(m.entries) < 2 {
		return CoarseScanResult{
			Ready:         false,
			TradeDate:     m.tradeDate,
			AsOf:          m.lastClock,
			MatrixMinutes: m.minuteCount,
			UniverseCount: len(m.entries),
			ComputeMS:     time.Since(started).Milliseconds(),
		}
	}

	targetIdx, ok := m.bySymbol[targetKey]
	var syntheticTarget *stockMatrixEntry
	if !ok {
		if opts.TargetSeries != nil {
			syntheticTarget = matrixEntryFromSeries(*opts.TargetSeries)
		}
		if syntheticTarget == nil {
			return CoarseScanResult{
				Ready:         false,
				TradeDate:     m.tradeDate,
				AsOf:          m.lastClock,
				MatrixMinutes: m.minuteCount,
				UniverseCount: len(m.entries),
				ComputeMS:     time.Since(started).Milliseconds(),
			}
		}
		targetIdx = -1
	}

	// Collect ordered populated trading slots.
	slots := make([]int, 0, m.minuteCount)
	for s := 0; s < MaxSlots; s++ {
		if m.slotPopulated[s] {
			slots = append(slots, s)
		}
	}
	numSlots := len(slots)
	if numSlots < MinMatrixMinutesForScan {
		return CoarseScanResult{Ready: false, MatrixMinutes: numSlots, UniverseCount: len(m.entries)}
	}

	// Build step pairs (prevPos -> pos) roughly 3 minutes apart within the same half-session.
	type stepPair struct {
		prevSlot int
		currSlot int
		ageMin   int
		sameHalf bool
	}
	lastSlot := slots[numSlots-1]
	steps := make([]stepPair, 0, numSlots)
	for i := 1; i < numSlots; i++ {
		curr := slots[i]
		// Walk backward to find a slot 2..5 minutes earlier in the same half-session.
		prevIdx := i - 1
		for j := i - 1; j >= 0; j-- {
			cand := slots[j]
			if (cand <= amEndSlot) != (curr <= amEndSlot) {
				break
			}
			diff := curr - cand
			if diff >= 3 {
				prevIdx = j
				break
			}
			prevIdx = j
		}
		prev := slots[prevIdx]
		if (prev <= amEndSlot) != (curr <= amEndSlot) || curr-prev == 0 || curr-prev > 10 {
			continue
		}
		steps = append(steps, stepPair{
			prevSlot: prev,
			currSlot: curr,
			ageMin:   lastSlot - curr,
			sameHalf: true,
		})
	}
	M := len(steps)
	if M < 6 {
		return CoarseScanResult{Ready: false, MatrixMinutes: numSlots, UniverseCount: len(m.entries)}
	}

	// Precompute EWMA weights, inverse U-curve weights, & recent-30m start step.
	ewmaW := make([]float64, M)
	invUWeights := make([]float64, M)
	recentStart := 0
	for k, st := range steps {
		ewmaW[k] = math.Sqrt(ewmaWeight(st.ageMin))
		invUWeights[k] = 1.0 / intradayUWeight(st.currSlot)
		if st.ageMin <= recentWinM && recentStart == 0 && k > 0 {
			recentStart = k
		}
	}
	if M-recentStart < 5 {
		recentStart = max(0, M-5)
	}

	// Dynamic liquidity threshold scaled by elapsed session fraction.
	minAmt := opts.MinAmount
	if minAmt <= 0 {
		elapsedFrac := clampFloat(float64(numSlots)/240.0, 0.08, 1.0)
		minAmt = 2.0e7 * elapsedFrac // 2000万 full-day equivalent
	}

	// Step A: Cross-sectional market return vector r_M (mean across active liquid stocks).
	marketRet := make([]float64, M)
	marketCnt := make([]int, M)
	if opts.OrthogonalMarket {
		for _, entry := range m.entries {
			if entry.suspended || entry.latestAmount < minAmt {
				continue
			}
			for k, st := range steps {
				if entry.slotMask[st.prevSlot] == 0 || entry.slotMask[st.currSlot] == 0 {
					continue
				}
				p0 := float64(entry.price[st.prevSlot])
				p1 := float64(entry.price[st.currSlot])
				if p0 <= 0 || p1 <= 0 {
					continue
				}
				r := (p1 - p0) / p0
				if r > -0.08 && r < 0.08 { // trim extreme outliers from market mean
					marketRet[k] += r
					marketCnt[k]++
				}
			}
		}
		for k := 0; k < M; k++ {
			if marketCnt[k] > 0 {
				marketRet[k] = (marketRet[k] / float64(marketCnt[k])) * ewmaW[k]
			}
		}
	}
	marketNormSq := dotSlice(marketRet, marketRet)

	// Helper to extract weighted price return vector (optionally orthogonalized against market)
	// and directed volume-impulse vector into reusable scratch buffers.
	extractFeatures := func(entry *stockMatrixEntry, retBuf, recentBuf, volBuf []float64) (retNorm, recentNorm, volNorm float64, validSteps int) {
		var amtSum float64
		var amtCnt int
		for k, st := range steps {
			retBuf[k] = 0
			volBuf[k] = 0
			if entry.slotMask[st.prevSlot] == 0 || entry.slotMask[st.currSlot] == 0 {
				continue
			}
			p0 := float64(entry.price[st.prevSlot])
			p1 := float64(entry.price[st.currSlot])
			if p0 <= 0 || p1 <= 0 {
				continue
			}
			r := (p1 - p0) / p0
			retBuf[k] = r * ewmaW[k]
			validSteps++

			dAmt := entry.cumAmt[st.currSlot] - entry.cumAmt[st.prevSlot]
			if dAmt > 0 {
				perMin := dAmt / float64(st.currSlot-st.prevSlot)
				uAdj := perMin * invUWeights[k]
				volBuf[k] = uAdj
				amtSum += uAdj
				amtCnt++
			}
		}
		if validSteps < 6 {
			return 0, 0, 0, validSteps
		}
		// Demean retBuf before orthogonalization.
		demeanInPlace(retBuf)
		if opts.OrthogonalMarket && marketNormSq > 1e-12 {
			proj := dotSlice(retBuf, marketRet) / marketNormSq
			for k := 0; k < M; k++ {
				retBuf[k] -= proj * marketRet[k]
			}
		}
		// Build directed volume impulse: sign(ret) * excessRelAmt * ewmaW (fast monotonic proxy for log1p).
		meanAmt := 0.0
		if amtCnt > 0 {
			meanAmt = amtSum / float64(amtCnt)
		}
		if meanAmt > 0 {
			invMean := 1.0 / meanAmt
			for k := 0; k < M; k++ {
				if volBuf[k] <= 0 || retBuf[k] == 0 {
					volBuf[k] = 0
					continue
				}
				excess := volBuf[k]*invMean - 0.6
				if excess <= 0 {
					volBuf[k] = 0
					continue
				}
				// Fast smooth saturation x / (1 + 0.35*x) matches log1p(x) shape with zero transcendental ops.
				mag := excess / (1.0 + 0.35*excess)
				if retBuf[k] < 0 {
					mag = -mag
				}
				volBuf[k] = mag * ewmaW[k]
			}
		} else {
			for k := 0; k < M; k++ {
				volBuf[k] = 0
			}
		}
		// Recent 30m slice.
		recLen := M - recentStart
		for i := 0; i < recLen; i++ {
			recentBuf[i] = retBuf[recentStart+i]
		}
		demeanInPlace(recentBuf[:recLen])

		retNorm = math.Sqrt(dotSlice(retBuf, retBuf))
		recentNorm = math.Sqrt(dotSlice(recentBuf[:recLen], recentBuf[:recLen]))
		volNorm = math.Sqrt(dotSlice(volBuf, volBuf))
		return retNorm, recentNorm, volNorm, validSteps
	}

	// Extract target vectors.
	targetEntry := syntheticTarget
	if targetIdx >= 0 {
		targetEntry = m.entries[targetIdx]
	}
	tRet := make([]float64, M)
	tRec := make([]float64, M-recentStart)
	tVol := make([]float64, M)
	tRetNorm, tRecNorm, tVolNorm, tValid := extractFeatures(targetEntry, tRet, tRec, tVol)
	if tValid < 6 || tRetNorm <= 1e-9 {
		return CoarseScanResult{
			Ready:         false,
			TradeDate:     m.tradeDate,
			AsOf:          m.lastClock,
			MatrixMinutes: numSlots,
			UniverseCount: len(m.entries),
			ComputeMS:     time.Since(started).Milliseconds(),
		}
	}
	scaleInPlace(tRet, 1.0/tRetNorm)
	if tRecNorm > 1e-9 {
		scaleInPlace(tRec, 1.0/tRecNorm)
	}
	if tVolNorm > 1e-9 {
		scaleInPlace(tVol, 1.0/tVolNorm)
	}

	// Single-pass scan over the full market using reusable zero-alloc buffers.
	cRet := make([]float64, M)
	cRec := make([]float64, M-recentStart)
	cVol := make([]float64, M)
	recLen := M - recentStart

	positives := make([]CoarseCandidate, 0, opts.PositiveLimit*2)
	seesaws := make([]CoarseCandidate, 0, opts.SeesawLimit*2)
	universeScanned := 0

	for idx, entry := range m.entries {
		if idx == targetIdx || entry.suspended {
			continue
		}
		if opts.AllowedSymbols != nil && !opts.AllowedSymbols[entry.symbol] {
			continue
		}
		if entry.latestAmount < minAmt && opts.AllowedSymbols == nil {
			continue
		}
		universeScanned++

		cRetNorm, cRecNorm, cVolNorm, cValid := extractFeatures(entry, cRet, cRec, cVol)
		if cValid < 6 || cRetNorm <= 1e-9 {
			continue
		}
		invRet := 1.0 / cRetNorm

		// Synchronous price dot product + small lag shifts (-2..+2 steps).
		zeroCorr := dotSlice(tRet, cRet) * invRet
		bestLag := 0
		bestLagCorr := zeroCorr
		for _, shift := range [4]int{-2, -1, 1, 2} {
			c := shiftedDot(tRet, cRet, shift) * invRet
			if c > bestLagCorr+0.03 {
				bestLagCorr = c
				bestLag = shift
			}
		}

		recCorr := zeroCorr
		if tRecNorm > 1e-9 && cRecNorm > 1e-9 {
			recCorr = dotSlice(tRec, cRec[:recLen]) / cRecNorm
		}
		volCorr := 0.0
		if tVolNorm > 1e-9 && cVolNorm > 1e-9 {
			volCorr = dotSlice(tVol, cVol) / cVolNorm
		}

		// Blended coarse resonance score.
		coarse := 0.50*math.Max(zeroCorr, bestLagCorr) + 0.25*recCorr + 0.25*volCorr
		if zeroCorr <= 0 && bestLagCorr <= 0 {
			coarse = 0.65*zeroCorr + 0.35*recCorr
		}

		cand := CoarseCandidate{
			Symbol:        entry.symbol,
			Name:          entry.name,
			LatestPrice:   float64(entry.latestPrice),
			ChangePercent: float64(entry.latestChange),
			Amount:        entry.latestAmount,
			VolumeRatio:   float64(entry.latestVR),
			CoarseScore:   coarse,
			PriceCorr:     zeroCorr,
			RecentCorr:    recCorr,
			VolumeCorr:    volCorr,
			LagMinutes:    bestLag,
		}

		if coarse > 0.12 {
			positives = append(positives, cand)
		} else if zeroCorr < -0.22 {
			seesaws = append(seesaws, cand)
		}
	}

	sort.Slice(positives, func(i, j int) bool { return positives[i].CoarseScore > positives[j].CoarseScore })
	if len(positives) > opts.PositiveLimit {
		positives = positives[:opts.PositiveLimit]
	}
	sort.Slice(seesaws, func(i, j int) bool { return seesaws[i].PriceCorr < seesaws[j].PriceCorr })
	if len(seesaws) > opts.SeesawLimit {
		seesaws = seesaws[:opts.SeesawLimit]
	}

	return CoarseScanResult{
		Ready:         true,
		TradeDate:     m.tradeDate,
		AsOf:          m.lastClock,
		MatrixMinutes: numSlots,
		UniverseCount: universeScanned,
		Positive:      positives,
		Seesaw:        seesaws,
		ComputeMS:     time.Since(started).Milliseconds(),
	}
}

// SnapshotRecall provides a cold-start multi-channel candidate recall using
// a single full-market snapshot + industry/theme membership when the in-memory
// matrix has not yet accumulated enough intraday minutes.
func SnapshotRecall(
	targetSymbol string,
	rows []foundation.MarketSnapshotRow,
	sectorSymbols map[string]bool,
	sectorOnly bool,
	limit int,
) (positives []CoarseCandidate, seesaws []CoarseCandidate, universe int) {
	if limit <= 0 {
		limit = 28
	}
	targetKey := normalizeRowSymbol(targetSymbol)
	var targetRow foundation.MarketSnapshotRow
	foundTarget := false
	for _, r := range rows {
		if normalizeRowSymbol(r.Symbol) == targetKey {
			targetRow = r
			foundTarget = true
			break
		}
	}
	targetChg := targetRow.ChangePercent
	targetVR := math.Max(targetRow.VolumeRatio, 0.5)
	targetPos := intradayRangePosition(targetRow)

	sectorHits := make([]CoarseCandidate, 0, 64)
	marketHits := make([]CoarseCandidate, 0, 64)
	seesawHits := make([]CoarseCandidate, 0, 32)

	for _, row := range rows {
		sym := normalizeRowSymbol(row.Symbol)
		if sym == "" || sym == targetKey || row.Suspended || row.Price <= 0 {
			continue
		}
		inSector := sectorSymbols != nil && sectorSymbols[sym]
		if sectorOnly && !inSector {
			continue
		}
		if !inSector && row.Amount < 3e7 { // keep cross-sector recall liquid
			continue
		}
		universe++

		chg := row.ChangePercent
		vr := math.Max(row.VolumeRatio, 0.2)
		pos := intradayRangePosition(row)

		// Similarity score based on same-direction move, change closeness, intraday bar position, and VR activity.
		sameDir := 0.0
		if foundTarget {
			if targetChg*chg > 0 {
				sameDir = 1.0
			} else if math.Abs(targetChg) < 0.3 && math.Abs(chg) < 0.8 {
				sameDir = 0.5
			} else {
				sameDir = -0.8
			}
		}
		chgSim := math.Exp(-math.Abs(chg-targetChg) / 3.5)
		vrSim := math.Exp(-math.Abs(math.Log(vr)-math.Log(targetVR)) / 1.2)
		posSim := 1.0 - math.Abs(pos-targetPos)
		liqBonus := clampFloat(math.Log10(math.Max(row.Amount, 1e6))/10.0, 0, 1)

		score := 0.35*sameDir + 0.28*chgSim + 0.17*vrSim + 0.12*posSim + 0.08*liqBonus
		if inSector {
			score += 0.18
		}

		cand := CoarseCandidate{
			Symbol:        sym,
			Name:          strings.TrimSpace(row.Name),
			LatestPrice:   row.Price,
			ChangePercent: row.ChangePercent,
			Amount:        row.Amount,
			VolumeRatio:   row.VolumeRatio,
			CoarseScore:   score,
			PriceCorr:     sameDir * chgSim,
		}
		if inSector {
			sectorHits = append(sectorHits, cand)
		} else if score > 0.35 {
			marketHits = append(marketHits, cand)
		}
		if foundTarget && math.Abs(targetChg) >= 1.2 && targetChg*chg < -1.5 && vr >= 1.2 {
			seesawHits = append(seesawHits, cand)
		}
	}

	sort.Slice(sectorHits, func(i, j int) bool { return sectorHits[i].CoarseScore > sectorHits[j].CoarseScore })
	sort.Slice(marketHits, func(i, j int) bool { return marketHits[i].CoarseScore > marketHits[j].CoarseScore })
	sort.Slice(seesawHits, func(i, j int) bool { return seesawHits[i].PriceCorr < seesawHits[j].PriceCorr })

	seen := make(map[string]bool, limit)
	sectorQuota := limit
	if !sectorOnly && len(marketHits) > 0 {
		sectorQuota = min(len(sectorHits), max(14, limit*2/3))
	}
	for i := 0; i < len(sectorHits) && len(positives) < sectorQuota; i++ {
		if !seen[sectorHits[i].Symbol] {
			seen[sectorHits[i].Symbol] = true
			positives = append(positives, sectorHits[i])
		}
	}
	if !sectorOnly {
		for i := 0; i < len(marketHits) && len(positives) < limit; i++ {
			if !seen[marketHits[i].Symbol] {
				seen[marketHits[i].Symbol] = true
				positives = append(positives, marketHits[i])
			}
		}
		// Fill remaining slots from sector pool if cross-sector had fewer hits.
		for i := sectorQuota; i < len(sectorHits) && len(positives) < limit; i++ {
			if !seen[sectorHits[i].Symbol] {
				seen[sectorHits[i].Symbol] = true
				positives = append(positives, sectorHits[i])
			}
		}
	}
	if len(seesawHits) > 3 {
		seesawHits = seesawHits[:3]
	}
	return positives, seesawHits, universe
}

func intradayRangePosition(row foundation.MarketSnapshotRow) float64 {
	if row.High <= row.Low || row.Price <= 0 {
		return 0.5
	}
	return clampFloat((row.Price-row.Low)/(row.High-row.Low), 0, 1)
}

func timeToMatrixSlot(local time.Time) int {
	total := local.Hour()*60 + local.Minute()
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
	// Map 15:01..15:05 closing auction flush into final slot 15:00.
	if total > pmClose && total <= pmClose+5 {
		return pmEndSlot
	}
	return -1
}

func normalizeRowSymbol(symbol string) string {
	norm, err := foundation.NormalizeSymbol(symbol)
	if err != nil {
		return strings.ToUpper(strings.TrimSpace(symbol))
	}
	return norm.Canonical
}

func entryToSnapshotRow(e *stockMatrixEntry, tradeDate string) foundation.MarketSnapshotRow {
	return foundation.MarketSnapshotRow{
		Symbol:        e.symbol,
		Name:          e.name,
		Board:         e.board,
		Price:         float64(e.latestPrice),
		ChangePercent: float64(e.latestChange),
		Open:          float64(e.latestOpen),
		High:          float64(e.latestHigh),
		Low:           float64(e.latestLow),
		PreviousClose: float64(e.preClose),
		Amount:        e.latestAmount,
		VolumeRatio:   float64(e.latestVR),
		IsST:          e.isST,
		Suspended:     e.suspended,
		TradeDate:     tradeDate,
	}
}

func dotSlice(a, b []float64) float64 {
	n := min(len(a), len(b))
	sum := 0.0
	for i := 0; i < n; i++ {
		sum += a[i] * b[i]
	}
	return sum
}

func shiftedDot(a, b []float64, shift int) float64 {
	n := min(len(a), len(b))
	sum := 0.0
	if shift >= 0 {
		for i := 0; i+shift < n; i++ {
			sum += a[i+shift] * b[i]
		}
	} else {
		off := -shift
		for i := 0; i+off < n; i++ {
			sum += a[i] * b[i+off]
		}
	}
	return sum
}

func demeanInPlace(v []float64) {
	if len(v) == 0 {
		return
	}
	sum := 0.0
	for _, x := range v {
		sum += x
	}
	mean := sum / float64(len(v))
	for i := range v {
		v[i] -= mean
	}
}

func scaleInPlace(v []float64, factor float64) {
	for i := range v {
		v[i] *= factor
	}
}

func matrixEntryFromSeries(series foundation.IntradaySeries) *stockMatrixEntry {
	track, err := buildAlignedTrack(series, 0)
	if err != nil || track.lastSlot < 0 {
		return nil
	}
	entry := &stockMatrixEntry{
		symbol:       track.symbol,
		name:         track.name,
		preClose:     float32(track.preClose),
		latestPrice:  float32(track.close[track.lastSlot]),
		latestChange: float32(pctChange(track.close[track.lastSlot], track.preClose)),
		latestAmount: track.cumAmt[track.lastSlot],
		latestVR:     float32(track.vrCum[track.lastSlot]),
	}
	for s := 0; s <= track.lastSlot; s++ {
		if !track.present[s] || track.close[s] <= 0 {
			continue
		}
		entry.price[s] = float32(track.close[s])
		entry.cumAmt[s] = track.cumAmt[s]
		entry.vr[s] = float32(track.vrCum[s])
		entry.slotMask[s] = 1
	}
	return entry
}
